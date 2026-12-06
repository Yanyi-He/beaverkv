// Package storage implements an fsynced, checksummed WAL and atomic checkpoint.
// A directory lock prevents accidental double ownership. IO errors poison the
// writer; the Raft node must stop serving instead of guessing durability.
package storage

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sync"

	"github.com/Yanyi-He/beaverkv/internal/raft"
)

const magic = "BKVWAL02"
const maxFrame = 192 << 20

var checksumTable = crc32.MakeTable(crc32.Castagnoli)
var ErrCorrupt = errors.New("corrupt WAL")
var ErrPoisoned = errors.New("WAL closed or poisoned by an IO error")

type RecoveryState = raft.RecoveryState
type WAL interface {
	raft.Storage
	Bind(string) error
	Close() error
}
type diskWAL struct {
	mu         sync.Mutex
	dir        string
	file, lock *os.File
	state      RecoveryState
	poisoned   bool
	closed     bool
}
type batch struct {
	HardState raft.HardState `json:"hard_state"`
	Entries   []raft.Entry   `json:"entries,omitempty"`
	Snapshot  *raft.Snapshot `json:"snapshot,omitempty"`
}

func OpenWAL(dir string) (WAL, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	lock, err := lockDirectory(dir)
	if err != nil {
		return nil, err
	}
	w := &diskWAL{dir: dir, lock: lock}
	success := false
	defer func() {
		if !success {
			_ = w.Close()
		}
	}()
	w.file, err = os.OpenFile(filepath.Join(dir, "wal"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	info, err := w.file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		if err = writeAll(w.file, []byte(magic)); err == nil {
			err = w.file.Sync()
		}
		if err == nil {
			err = syncDir(dir)
		}
		if err != nil {
			return nil, err
		}
	}
	if err = w.recover(); err != nil {
		return nil, err
	}
	success = true
	return w, nil
}
func (w *diskWAL) Bind(identity string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.poisoned {
		return ErrPoisoned
	}
	path := filepath.Join(w.dir, "identity.json")
	expected := []byte(identity + "\n")
	current, err := os.ReadFile(path)
	if err == nil {
		if !bytes.Equal(current, expected) {
			return errors.New("data directory belongs to a different node, cluster, membership, or state policy")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if w.state.HardState.CurrentTerm != 0 || len(w.state.Entries) > 0 || w.state.Snapshot != nil {
		return errors.New("nonempty WAL has no identity; refusing implicit adoption")
	}
	return atomicFile(w.dir, "identity.json", expected)
}
func (w *diskWAL) Load() (RecoveryState, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.poisoned {
		return RecoveryState{}, ErrPoisoned
	}
	return clone(w.state), nil
}
func (w *diskWAL) Save(hard raft.HardState, entries []raft.Entry) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.poisoned {
		return ErrPoisoned
	}
	next, err := applyBatch(w.state, batch{HardState: hard, Entries: entries}, false)
	if err != nil {
		return err
	}
	if err = writeBatch(w.file, batch{HardState: hard, Entries: entries}); err == nil {
		err = w.file.Sync()
	}
	if err != nil {
		w.poisoned = true
		return err
	}
	w.state = next
	return nil
}
func (w *diskWAL) Compact(snapshot raft.Snapshot, hard raft.HardState, entries []raft.Entry) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.poisoned {
		return ErrPoisoned
	}
	next := RecoveryState{HardState: hard, Entries: append([]raft.Entry(nil), entries...), Snapshot: &snapshot}
	if err := validate(next); err != nil {
		return err
	}
	if err := validateHard(w.state.HardState, hard); err != nil {
		return err
	}
	if w.state.Snapshot != nil && snapshot.LastIncludedIndex < w.state.Snapshot.LastIncludedIndex {
		return errors.New("snapshot regression")
	}
	oldBase := uint64(0)
	if w.state.Snapshot != nil {
		oldBase = w.state.Snapshot.LastIncludedIndex
	}
	if snapshot.LastIncludedIndex <= w.state.HardState.CommitIndex && snapshot.LastIncludedIndex > oldBase {
		if w.state.Entries[snapshot.LastIncludedIndex-oldBase-1].Term != snapshot.LastIncludedTerm {
			return errors.New("checkpoint boundary conflicts with committed log")
		}
	}
	for index := snapshot.LastIncludedIndex + 1; index <= w.state.HardState.CommitIndex; index++ {
		offset := index - snapshot.LastIncludedIndex - 1
		if offset >= uint64(len(entries)) || entries[offset] != w.state.Entries[index-oldBase-1] {
			return errors.New("checkpoint overwrites committed suffix")
		}
	}
	temp, err := os.CreateTemp(w.dir, ".checkpoint-")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name)
	written := false
	defer func() {
		if !written {
			_ = temp.Close()
		}
	}()
	checkpointHard := hard
	checkpointHard.CommitIndex = snapshot.LastIncludedIndex
	if err = writeAll(temp, []byte(magic)); err == nil {
		err = writeBatch(temp, batch{HardState: checkpointHard, Snapshot: &snapshot})
	}
	// Retained uncommitted entries are separate frames, bounding peak record size.
	for _, entry := range entries {
		if err != nil {
			break
		}
		checkpointHard.CommitIndex = min(hard.CommitIndex, entry.Index)
		err = writeBatch(temp, batch{HardState: checkpointHard, Entries: []raft.Entry{entry}})
	}
	if err == nil {
		err = temp.Sync()
	}
	if err == nil {
		err = os.Rename(name, filepath.Join(w.dir, "wal"))
	}
	if err == nil {
		err = syncDir(w.dir)
	}
	if err != nil {
		w.poisoned = true
		return err
	}
	old := w.file
	w.file = temp
	written = true
	w.state = clone(next)
	if err = old.Close(); err != nil {
		w.poisoned = true
		return err
	}
	return nil
}
func (w *diskWAL) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	var errs []error
	if w.file != nil {
		errs = append(errs, w.file.Close())
	}
	if w.lock != nil {
		errs = append(errs, unlockDirectory(w.lock))
	}
	return errors.Join(errs...)
}
func writeAll(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return err
}
func writeBatch(w io.Writer, record batch) error {
	payload, err := json.Marshal(record)
	if err != nil {
		return err
	}
	if len(payload) > maxFrame {
		return errors.New("WAL frame exceeds maximum size")
	}
	var header [12]byte
	binary.BigEndian.PutUint32(header[:4], uint32(len(payload)))
	binary.BigEndian.PutUint32(header[4:8], crc32.Checksum(payload, checksumTable))
	binary.BigEndian.PutUint32(header[8:], crc32.Checksum(header[:8], checksumTable))
	if err = writeAll(w, header[:]); err != nil {
		return err
	}
	return writeAll(w, payload)
}
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func atomicFile(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".atomic-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err = writeAll(f, data); err == nil {
		err = f.Sync()
	}
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, name))
	}
	if err == nil {
		err = syncDir(dir)
	}
	return err
}
func (w *diskWAL) recover() error {
	info, err := w.file.Stat()
	if err != nil {
		return err
	}
	fileSize := info.Size()
	if _, err := w.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	header := make([]byte, len(magic))
	if _, err := io.ReadFull(w.file, header); err != nil || string(header) != magic {
		return fmt.Errorf("%w: bad file header", ErrCorrupt)
	}
	offset := int64(len(magic))
	first := true
	for {
		var frame [12]byte
		n, err := io.ReadFull(w.file, frame[:])
		if err == io.EOF && n == 0 {
			break
		}
		if err == io.ErrUnexpectedEOF {
			return w.truncateTail(offset)
		}
		if err != nil {
			return err
		}
		if crc32.Checksum(frame[:8], checksumTable) != binary.BigEndian.Uint32(frame[8:]) {
			return fmt.Errorf("%w: frame header at %d", ErrCorrupt, offset)
		}
		length := binary.BigEndian.Uint32(frame[:4])
		if length == 0 || length > maxFrame {
			return fmt.Errorf("%w: invalid length at %d", ErrCorrupt, offset)
		}
		if int64(length) > fileSize-offset-12 {
			return w.truncateTail(offset)
		}
		payload := make([]byte, length)
		if _, err = io.ReadFull(w.file, payload); err == io.EOF || err == io.ErrUnexpectedEOF {
			return w.truncateTail(offset)
		} else if err != nil {
			return err
		}
		if crc32.Checksum(payload, checksumTable) != binary.BigEndian.Uint32(frame[4:8]) {
			return fmt.Errorf("%w: checksum at %d", ErrCorrupt, offset)
		}
		var record batch
		decoder := json.NewDecoder(bytes.NewReader(payload))
		decoder.DisallowUnknownFields()
		if err = decoder.Decode(&record); err != nil {
			return fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			return ErrCorrupt
		}
		state, err := applyBatch(w.state, record, first)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrCorrupt, err)
		}
		w.state = state
		first = false
		offset += 12 + int64(length)
	}
	_, err = w.file.Seek(0, io.SeekEnd)
	return err
}
func (w *diskWAL) truncateTail(offset int64) error {
	if err := w.file.Truncate(offset); err != nil {
		return err
	}
	if err := w.file.Sync(); err != nil {
		return err
	}
	_, err := w.file.Seek(offset, io.SeekStart)
	return err
}
