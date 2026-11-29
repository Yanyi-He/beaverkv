# Operator boundary — planned

This directory reserves operational tooling for a real fixed-membership cluster:
member/status inspection, leader discovery, safe process restart, and later
snapshot administration. No Kubernetes operator or membership-changing command
is implemented in v0.1. Do not create an endpoint that changes quorum by counting
only currently online processes.

Implement this after the M4 three-process failover acceptance tests pass. See
[the roadmap](../docs/ROADMAP.md) for the prerequisites.
