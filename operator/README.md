# Operator

The binary is built at `bin/beaverkv-operator`.

- `init -out <empty-directory> -cluster-id <id>` creates local TLS material and
  three fixed-member node configurations. Optional `-nodes`, `-client-base`, and
  `-peer-base` configure a local topology.
- `backup -endpoints <origins> -ca <CA> -token-file <file> -out <new-file>` creates
  a majority-barrier snapshot with a checksum. It does not overwrite existing files.
- `verify -config <node.json>` exclusively locks an existing offline directory,
  validates WAL/checkpoints, and replays only committed state. Like startup, it
  may remove an incomplete trailing frame; checksum corruption remains an error.
- `restore -config <new-node.json> -backup <file>` initializes an empty directory
  from a valid backup. The new cluster ID must differ from the source cluster.

See [operations](../docs/OPERATIONS.md) for complete backup/recovery examples.
There is no membership-edit command or destructive HTTP fault endpoint.
