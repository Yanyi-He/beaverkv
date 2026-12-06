# API v1

Raft mode implements durable fixed-membership replication. All fresh KV commands,
including GET, pass through majority commit and ordered state-machine application.
The explicit standalone mode remains ephemeral. Requests and responses are JSON;
keys and values are UTF-8 strings, not arbitrary binary data.

## Health

`GET /healthz` returns public process health, version, mode, and capabilities.
Raft mode reports `raft=true`, `durable=true`; a stopped/poisoned node is unhealthy.
It is not a quorum check. Authenticated `/readyz` returns 200 only for a leader
with a current-term committed prefix and recent majority contact. Followers
return 503 readiness while remaining healthy.

Secure mode uses HTTPS and `Authorization: Bearer <client-token>`. `/v1/status`,
`/v1/cluster`, `/metrics`, commands, readiness, and backups require authentication.
The static `/ui/` shell is public and carries no credentials or cluster data.

## Submit a command

`POST /v1/command` with `Content-Type: application/json`:

```json
{
  "client_id": "scheduler-03",
  "request_id": 1,
  "operation": "cas",
  "key": "jobs/video-001/owner",
  "expected_version": 0,
  "value": "worker-03"
}
```

| Field | Contract |
| --- | --- |
| `client_id` | 1–128 UTF-8 bytes; stable for a sequential client session |
| `request_id` | Positive uint64; increase for each new logical request |
| `operation` | `put`, `get`, `delete`, or `cas` |
| `key` | 1–4096 UTF-8 bytes |
| `value` | Up to 1 MiB of UTF-8; empty string is valid for `put` / `cas` |
| `expected_version` | CAS only; 0 matches absence, positive values match an existing version |

The body limit is 8 MiB, allowing JSON escaping overhead. Unknown fields,
malformed JSON, trailing JSON values, invalid commands, and unsupported media
types are rejected before proposing. API clients must send uint64 values exactly;
JavaScript clients need care above `Number.MAX_SAFE_INTEGER`.

All four commands share the proposal path; there is no follower/local-read
shortcut. A nonleader returns 503 `not_leader` with `leader_id` and, when known,
`leader_address`. Hints are advisory and must be checked against configured origins.

## Results and versions

A successful create-if-absent in a fresh process returns:

```json
{"code":"ok","key":"jobs/video-001/owner","value":"worker-03","version":1,"found":true,"modified":true}
```

- `put` creates or overwrites. `cas` writes only if the version matches.
- A successful write gets its apply index as its version. GETs, rejected commands,
  and retries can consume indexes too, so versions need not be consecutive.
- `get` returns the value/version and `modified=false`. Absence is HTTP 404 with
  `code=not_found`, `found=false`, and `version=0`.
- `delete` returns `found=false`, `modified=true`, and the deletion index. It
  returns 404 when absent. Subsequent missing GETs return version 0.
- CAS mismatch returns HTTP 409 and the current value/version, with
  `modified=false`. A missing key has current version 0.
- A deleted/recreated key gets a newer positive version; stale positive CAS
  versions cannot match it. CAS with version 0 intentionally matches any absence.
- A deduplicated request returns the original result verbatim; `modified=true`
  then describes the original mutation, not an additional mutation on the retry.

| HTTP | `code` | Meaning |
| --- | --- | --- |
| 200 | `ok` | Original logical request succeeded |
| 404 | `not_found` | GET / DELETE key absent |
| 409 | `version_mismatch` | CAS expectation failed |
| 409 | `request_conflict` | Latest request identity reused with different payload |
| 409 | `stale_request` | Request ID older than this client's latest result |
| 400 / 413 / 415 | `invalid_request` | Invalid command, oversized body, or wrong media type |
| 401 | `unauthorized` | Missing/invalid API bearer token |
| 429 | `resource_exhausted` | HTTP/proposal admission or deterministic state/session budget |
| 503 | `not_leader` | Route the identical logical request to a configured leader origin |
| 503 / 504 | `unavailable` | Stopped/failed proposer or deadline; outcome may be unknown |

Routing errors such as 404/405 from the HTTP multiplexer are not command results.

## Retry protocol

Keep one in-flight request per client ID. Reuse the exact client ID, request ID,
operation, key, value, and expected version when retrying an ambiguous outcome.
Request ID gaps are allowed; IDs must increase across new requests.

The machine caches only the latest command/result for each client, including
missing GETs and failed CAS. Lower IDs are rejected rather than executed again.
A retry of a GET returns the original observation. To observe current state,
issue a new logical GET with a new ID. Sessions survive WAL replay, snapshots,
failover, backup, and restore in Raft mode. Standalone restart discards them.

Session count and logical state bytes are bounded (defaults 10,000 and 16 MiB).
There is no silent session eviction. Use a bounded pool of long-lived IDs, one
logical request in flight each, and manage sequences across client restarts.
An unknown identity rejected at admission is not registered and causes no KV side
effect; retries may be admitted later. Once admitted, a state-budget failure is
cached after rolling back the mutation. An admission rejection does not resolve
an earlier ambiguous attempt. The SDK marks that history on
`ResponseError.MayHaveCommitted`; keep the same identity until a definitive result.

## Go SDK

```go
ctx := context.Background()
kv, err := client.New("http://127.0.0.1:7070")
if err != nil {
    return err
}
request := api.Request{ClientID: "scheduler-03", RequestID: 1}
result, err := kv.CompareAndSwap(ctx, request, "jobs/video-001/owner", 0, "worker-03")
if err != nil {
    var responseErr *client.ResponseError
    if errors.As(err, &responseErr) && responseErr.Result.Code == api.VersionMismatch {
        // Another owner already won; this logical request will not be re-evaluated.
    }
    return err
}
_ = result.Version
```

Imports: standard `context`, `errors`, plus `github.com/Yanyi-He/beaverkv/api` and
`github.com/Yanyi-He/beaverkv/client`. SDK methods are `Put`, `Get`, `Delete`,
`CompareAndSwap`, and `Do` (explicit command). `New` is single-attempt;
`NewCluster([]string{...}, options...)` retries transient failures across configured
origins with the identical command identity/payload. Options include `WithTLSConfig`
and `WithBearerToken`. Arbitrary hints and HTTP redirects are never followed.
Call `Close` to release idle connections.

Use a context deadline for the entire operation; otherwise the SDK supplies five
seconds. Cluster command attempts are capped at one second. 401/404/409/429 return
immediately. `Status` is observational; `Backup` establishes a majority barrier
and validates its checksummed envelope. See [operations](OPERATIONS.md).
