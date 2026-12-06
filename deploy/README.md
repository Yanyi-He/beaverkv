# Deployment

## Disposable local Docker cluster

```sh
make docker-up
./bin/beaverkv-client -endpoints=http://127.0.0.1:7071,http://127.0.0.1:7072,http://127.0.0.1:7073 put config/quality 1080p
```

The example selects `insecure_dev=true`. Client ports publish only on loopback;
peer ports stay within an internal bridge network. The image runs as UID 65532
with a read-only root, no Linux capabilities, and independently owned named data
volumes. Each member has its own fixed ID and `/data` directory. This is a real
Raft cluster; scaling an individual service does not add a new voting member.

Open [the operations page](http://127.0.0.1:7071/ui/) and connect with an empty
token in this development configuration. Override host ports with
`BEAVERKV_PORT1`, `BEAVERKV_PORT2`, and `BEAVERKV_PORT3` if necessary.

```sh
docker compose -f deploy/compose.yml stop -t 0 node1  # abrupt process termination
docker compose -f deploy/compose.yml start node1
make docker-down                                   # preserves named volumes
```

`down --volumes` deliberately deletes this deployment's data. Do not use it as a
normal restart. The smoke script creates a unique disposable project and removes
only its own volumes:

```sh
docker compose -f deploy/compose.yml build
python3 scripts/docker_smoke.py
```

## Secure hosts or containers

Use `beaverkv-operator init` for a local TLS example as described in the root
README. For remote hosts, issue each node a distinct certificate with server and
client authentication EKUs, its peer/client hostnames or IPs in SAN, and subject
CN `beaverkv-node-<id>`. Use a dedicated trusted CA. Never distribute the CA private
key to running members. Local generated certificates are not a managed production PKI.

Configure every member's complete fixed membership list. Peer and client origins
must use HTTPS in secure mode. Mount config/CA/certificate/key/token files read-only,
set secret-file permissions to 0600, and make the data mount writable by the runtime
UID. Example startup:

```sh
./bin/beaverkv-server -config /etc/beaverkv/node.json
```

The JSON fields and generated example are documented in [operations](../docs/OPERATIONS.md).
File paths are relative to the config file. A remote deployment needs separate
failure domains, local durable disks, client network restrictions, peer-only
firewall rules, resource limits, a restart supervisor, and certificate monitoring.
Put each member's data on its own disk; do not share a network filesystem or clone
an active member under the same ID.

Changing addresses with the same member IDs is supported through controlled config
rollout. Changing IDs, cluster identity, membership, or deterministic limits in an
existing data directory is rejected. Do not try to resize membership by editing
the files. Use a coordinated new-cluster backup/restore if such a migration is needed.

## Build and release

```sh
docker build -f deploy/Dockerfile -t beaverkv:local .
```

The image contains all three Go binaries and no shell. Its default command expects
`/etc/beaverkv/node.json`; it does not silently enable insecure mode. Pin the tested
image digest for an actual rollout and refresh the Go base image for security fixes.
No image registry, Kubernetes cluster, or cloud account is provisioned by this repository.
