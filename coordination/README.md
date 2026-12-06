# Application configuration adapter

`ConfigClient` accepts the Go SDK through a small interface. Caller-owned request
identities and deadlines remain visible. `Read` preserves quorum semantics;
`CompareAndSwap` preserves conflicts; `ReadOrDefault` explicitly allows a fallback
for a noncritical setting and labels its source as `default_missing` or
`default_unavailable` with the original cause. Authentication, validation, resource
errors, and explicit cancellation are not silently hidden.

```go
adapter, err := coordination.New(kv, 500*time.Millisecond)
if err != nil { return err }
value, err := adapter.ReadOrDefault(ctx, request, "flags/experimental", "off")
if err != nil { return err }
if value.Source != "quorum" { /* record explicit degraded operation */ }
```

The caller must supply a stable, increasing request identity and decide whether
the fallback is appropriate. It is not a distributed task lock, lease, fencing
protocol, or an existing COAN deployment. See [COAN boundaries](../docs/COAN.md).
