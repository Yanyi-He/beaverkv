// Package pki creates a local, short-lived development CA and a secure three-node
// configuration. Production operators may replace these files with their PKI.
package pki

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/Yanyi-He/beaverkv/internal/config"
	"github.com/Yanyi-He/beaverkv/internal/raft"
)

func write(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(data); err != nil {
		return err
	}
	return f.Sync()
}
func serial() (*big.Int, error) { return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128)) }
func keyPEM(key *ecdsa.PrivateKey) ([]byte, error) {
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil
}
func Init(out string, nodes int, clusterID string, clientBase, peerBase int) ([]string, error) {
	if nodes < 1 || nodes > 9 || clusterID == "" || clientBase < 1024 || peerBase < 1024 || clientBase+nodes > 65535 || peerBase+nodes > 65535 {
		return nil, errors.New("invalid init options")
	}
	if entries, err := os.ReadDir(out); err == nil && len(entries) > 0 {
		return nil, errors.New("init destination must be empty")
	}
	if err := os.MkdirAll(out, 0700); err != nil {
		return nil, err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	caSerial, err := serial()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	ca := &x509.Certificate{SerialNumber: caSerial, Subject: pkix.Name{CommonName: "BeaverKV local development CA"}, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(0, 3, 0), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	if err = write(filepath.Join(out, "ca.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})); err != nil {
		return nil, err
	}
	caPrivate, err := keyPEM(caKey)
	if err != nil {
		return nil, err
	}
	if err = write(filepath.Join(out, "ca.key"), caPrivate); err != nil {
		return nil, err
	}
	for _, name := range []string{"client.token", "peer.token"} {
		token := make([]byte, 32)
		if _, err = rand.Read(token); err != nil {
			return nil, err
		}
		if err = write(filepath.Join(out, name), []byte(base64.RawURLEncoding.EncodeToString(token)+"\n")); err != nil {
			return nil, err
		}
	}
	members := []raft.Peer{}
	for id := 1; id <= nodes; id++ {
		members = append(members, raft.Peer{ID: uint64(id), Address: fmt.Sprintf("https://127.0.0.1:%d", peerBase+id), ClientAddress: fmt.Sprintf("https://127.0.0.1:%d", clientBase+id)})
	}
	var paths []string
	for id := 1; id <= nodes; id++ {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		sn, err := serial()
		if err != nil {
			return nil, err
		}
		cert := &x509.Certificate{SerialNumber: sn, Subject: pkix.Name{CommonName: fmt.Sprintf("beaverkv-node-%d", id)}, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(0, 3, 0), DNSNames: []string{"localhost", fmt.Sprintf("node%d", id)}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth}}
		der, err := x509.CreateCertificate(rand.Reader, cert, ca, &key.PublicKey, caKey)
		if err != nil {
			return nil, err
		}
		stem := fmt.Sprintf("node-%d", id)
		if err = write(filepath.Join(out, stem+".crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
			return nil, err
		}
		private, err := keyPEM(key)
		if err != nil {
			return nil, err
		}
		if err = write(filepath.Join(out, stem+".key"), private); err != nil {
			return nil, err
		}
		cfg := config.File{ID: uint64(id), ClusterID: clusterID, Listen: fmt.Sprintf("127.0.0.1:%d", clientBase+id), PeerListen: fmt.Sprintf("127.0.0.1:%d", peerBase+id), DataDir: stem, Members: members, CAFile: "ca.crt", CertFile: stem + ".crt", KeyFile: stem + ".key", ClientTokenFile: "client.token", PeerTokenFile: "peer.token"}
		data, err := json.MarshalIndent(cfg, "", "  ")
		if err != nil {
			return nil, err
		}
		path := filepath.Join(out, stem+".json")
		if err = write(path, append(data, '\n')); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	return paths, nil
}
