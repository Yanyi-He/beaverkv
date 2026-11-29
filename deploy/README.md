# Local deployment

```sh
make docker-up
curl http://127.0.0.1:7070/healthz
docker compose -f deploy/compose.yml exec standalone /usr/local/bin/beaverkv-client put quality 1080p
make docker-down
```

This launches one ephemeral development server. It uses an unprivileged runtime
user and publishes the unauthenticated HTTP port on loopback only. Stopping or
recreating the container loses all values and client sessions. There is no WAL,
volume, peer network, leader election, or persistence flag in this version.

A three-node deployment belongs after M4, with one process and one independently
owned data directory per member. Scaling this standalone service does not create
a distributed database. TLS, authentication, and production deployment are
outside this initial scaffold.
