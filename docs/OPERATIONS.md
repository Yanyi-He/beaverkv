# Operations and recovery

## Configuration

`beaverkv-server -config <file>` loads strict JSON. Unknown fields, trailing data,
missing self membership, duplicate IDs/origins, invalid timing, and insecure origins
in TLS mode are rejected. Paths are relative to the configuration file.

| Field | Meaning / default |
| --- | --- |
| `id`, `cluster_id` | Positive fixed member ID; explicit cluster identity |
| `listen`, `peer_listen` | Distinct client and peer bind addresses |
| `members` | Complete list of `{id,address,client_address}`; self included |
| `data_dir` | Exclusive durable directory; never shared between processes |
| `ca_file`, `cert_file`, `key_file` | TLS CA and this member's node certificate/key |
| `client_token_file`, `peer_token_file` | Distinct owner-only secrets, minimum 32 characters |
| `insecure_dev` | Default false; explicit plaintext development override |
| `heartbeat` | `100ms` |
| `election_min`, `election_max` | `800ms`, `1500ms`; min ≥ 3×heartbeat |
| `rpc_timeout`, `request_timeout` | `500ms`, `5s` |
| `snapshot_threshold` | 256 committed indexes since checkpoint |
| `max_pending`, `max_uncommitted` | 256 waiting proposals, 512 uncommitted entries |
| `max_state_bytes`, `max_sessions` | 16 MiB logical state budget, 10,000 sessions |

`beaverkv-operator init` produces a complete example. Use current patched Go
releases. The data identity includes member IDs and deterministic state limits;
an in-place change to those values is rejected. Size budgets and session capacity
must be planned before the cluster is initialized. Request concurrency and entry
count limits also bound admission; the logical byte budget is not an exact heap cap.

Keep a bounded set of long-lived client IDs. Each client must durably manage its
own request sequence/retry lifecycle or start a deliberately new identity after a
restart. Do not reuse an old client ID with its sequence reset to 1. CLI invocations
generate a fresh ID by default and therefore consume a session; repeated automation
should pass stable `-client-id` and monotonically increasing `-request-id`.

## Health, readiness, and metrics

- `/healthz` is public process health/capability; a poisoned/stopped node is unhealthy.
- `/readyz` is authenticated and returns 200 only for a ready leader. Followers
  remain healthy but return 503 readiness; use the cluster-aware SDK rather than
  treating every healthy member as a writable backend.
- `/v1/status` is an authenticated local observation of term, role, indexes,
  replication progress, proposal count, and errors.
- `/v1/cluster` is an authenticated collection of separately sampled member reports.
- `/metrics` exposes authenticated Prometheus text counters, duration sum/count,
  and Raft leader/term/commit/applied/snapshot/pending/election/RPC-error measurements.

Alert on absent leadership/readiness, rising term/election frequency, sustained
commit/applied divergence, pending saturation, RPC errors, disk free space, WAL
growth, certificate expiry, process restarts, and client 429/5xx rates. Readiness
is advisory: it never replaces a quorum-backed KV operation.

## Backup

Run against a live majority. The operator routes to a leader and establishes a
new majority barrier before capturing applied state.

```sh
./bin/beaverkv-operator backup \
  -endpoints=https://127.0.0.1:7071,https://127.0.0.1:7072,https://127.0.0.1:7073 \
  -ca=data/secure/ca.crt -token-file=data/secure/client.token \
  -out=beaverkv-backup.json
```

The file includes format, source cluster ID, index/term, complete machine state,
and SHA-256 checksum. Creation is atomic, fsynced, owner-only, and refuses to
overwrite an existing path. Its parent directory must exist. Store backups in
encrypted, access-controlled storage and rehearse restore; this command does not
upload backups or establish a retention policy. Copying a running `wal` file is
not the supported consistent backup protocol.

## Inspect an offline member

Stop that process first. Directory locking rejects live inspection.

```sh
./bin/beaverkv-operator verify -config data/secure/node-1.json
```

The command validates the existing directory identity, frame checksums, durable
term/vote/commit bounds, snapshot, and committed replay. An incomplete trailing
frame can be truncated, just as on startup. Complete checksum corruption fails;
do not delete data and restart under the same member ID to hide the error.

## Disaster restore

Stop and isolate the old cluster. Prepare a new cluster ID, fresh configurations,
and separate empty member directories. Do not run both generations against the
same clients or downstream coordination decisions.

```sh
./bin/beaverkv-operator init -out data/restored -cluster-id beaverkv-restored
./bin/beaverkv-operator restore -config data/restored/node-1.json -backup beaverkv-backup.json
./bin/beaverkv-operator restore -config data/restored/node-2.json -backup beaverkv-backup.json
./bin/beaverkv-operator restore -config data/restored/node-3.json -backup beaverkv-backup.json
```

Start those three configurations in separate terminals, verify readiness, read
known configuration keys, and retry a known latest request to confirm sessions.
Update client endpoints/CA/token deliberately. Restore preserves versions and
deduplication; it is not an in-place log rewind or membership-edit shortcut.

## Rolling restart and certificates

Restart one member at a time and wait for it to catch up before touching another.
Maintain a majority of the fixed configured members. TLS certificates must match
the member ID and the addresses clients/peers use. Renew them before expiry.
Certificates and tokens are loaded at process start; there is no hot reload or
overlapping token rotation. Coordinate token rotation with clients and a planned
maintenance window. Keep the CA private key offline and use a dedicated peer CA
where operational policy requires stronger isolation.

## Failure triage

For an unavailable cluster, first distinguish loss of majority from a client
routing/authentication problem. Inspect all members' term and commit/applied
indexes. For a stalled follower, check peer certificate SAN/CN, matching cluster
identity/policy, network reachability, and disk errors. Do not force it to count
itself as a new quorum. Storage errors fail closed and require inspection of the
underlying device/filesystem before restart or controlled backup restore.
