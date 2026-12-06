# Read-only operations page

Served from every node at `/ui/`, embedded in the Go binary. The page calls its
same-origin authenticated `/v1/cluster` endpoint, whose server samples configured
peers using the authenticated Raft transport. It shows actual term/role/index
observations, unreachable peers, and state changes observed in the current tab.
It does not infer majority commit from the number of responding processes.

Credentials are memory-only and cleared on disconnect/authentication loss. No
local/session storage, remote assets, JavaScript build, kill endpoint, or simulator
is required. Metrics/readiness/status retain their documented observational scope.

Optional browser tests require built Go binaries, Node 22+, and Playwright:

```sh
make build
cd visualizer
npm ci
npx playwright install chromium
npm test
```

The test creates three real local TLS processes, exercises auth failure and live
auth loss/recovery, keyboard input/table scrolling, a killed peer, stale samples,
refresh controls, export, and disconnect. Desktop/mobile/failure screenshots are
written to ignored `test-output/`. The test browser accepts its disposable local
CA; peer and Go-client TLS verification remain enabled in the underlying tests.
