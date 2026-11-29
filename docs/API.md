# API v1

The current server implements a single-process, memory-only command interface.
The command/result contract is shared by the future Raft adapter. Requests and
responses are JSON. Keys and values are UTF-8 strings, not arbitrary binary data.

## Health

`GET /healthz` returns process health, version, mode, and capabilities. HTTP 200
means this standalone process can serve its development API. It is not a Raft
readiness/quorum check. `raft` and `durable` are both `false` in v0.1.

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

All four commands, including GET, share the proposal path. There is deliberately
no `GET /v1/kv` local-read shortcut. In this version proposals serialize within
one process; the future adapter must wait for a Raft log commit and ordered apply.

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
| 503 | `unavailable` | Proposer could not complete; outcome may be unknown |

Routing errors such as 404/405 from the HTTP multiplexer are not command results.

## Retry protocol

Keep one in-flight request per client ID. Reuse the exact client ID, request ID,
operation, key, value, and expected version when retrying an ambiguous outcome.
Request ID gaps are allowed; IDs must increase across new requests.

The machine caches only the latest command/result for each client, including
missing GETs and failed CAS. Lower IDs are rejected rather than executed again.
A retry of a GET returns the original observation. To observe current state,
issue a new logical GET with a new ID. Session eviction is not implemented;
new client IDs grow the session map. Both data and sessions disappear on restart.
Durable deduplication requires the M2/M5 persistence and snapshot work.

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
`CompareAndSwap`, and `Do` (explicit command). Use a context deadline; the HTTP
client additionally caps a call at five seconds. There is no automatic retry or
leader redirect following in this version.
