# Benchmarks

Run `make bench` for state machine microbenchmarks. They exclude HTTP, fsync,
network latency, and replication, so they must not be reported as database or
Raft throughput. Record toolchain, CPU, command, and commit when publishing data.

After M4, add three-process latency/throughput measurements with durable writes,
payload sizes, quorum size, concurrency, and failure conditions disclosed.
