"""Verify a disposable Compose cluster and remove only its own resources."""
import json
import os
from pathlib import Path
import socket
import subprocess
import uuid

ROOT = Path(__file__).resolve().parent.parent
ENV = os.environ.copy()
reserved = []
for i in range(1, 4):
    handle = socket.socket()
    handle.bind(("127.0.0.1", 0))
    reserved.append(handle)
    ENV[f"BEAVERKV_PORT{i}"] = str(handle.getsockname()[1])
COMPOSE = ["docker", "compose", "-f", str(ROOT / "deploy/compose.yml"), "-p", "beaverkv-test-" + uuid.uuid4().hex[:10]]


def compose(*args, capture=False):
    return subprocess.run(COMPOSE + list(args), check=True, env=ENV, text=True,
                          capture_output=capture, timeout=90)


def command(node, *args):
    result = compose("exec", "-T", f"node{node}", "/usr/local/bin/beaverkv-client",
                     "-endpoints", "http://node1:7070,http://node2:7070,http://node3:7070",
                     "-timeout", "20s", *args, capture=True)
    return json.loads(result.stdout)


try:
    for handle in reserved:
        handle.close()
    compose("up", "-d", "--no-build", "--wait", "--wait-timeout", "40")
    put = command(1, "put", "docker/persistent", "1080p")
    assert command(1, "get", "docker/persistent")["version"] == put["version"]
    cas = command(1, "cas", "docker/persistent", str(put["version"]), "720p")
    statuses = []
    for i in range(1, 4):
        result = compose("exec", "-T", f"node{i}", "/usr/local/bin/beaverkv-client", "status", capture=True)
        statuses.append(json.loads(result.stdout))
    leader = next(s["id"] for s in statuses if s["role"] == "leader")
    compose("stop", "-t", "0", f"node{leader}")
    observer = 2 if leader == 1 else 1
    assert command(observer, "get", "docker/persistent")["value"] == "720p"
    compose("down")  # Preserve this test's named volumes for recovery.
    compose("up", "-d", "--no-build", "--wait", "--wait-timeout", "40")
    assert command(1, "get", "docker/persistent")["version"] == cas["version"]
    assert command(1, "delete", "docker/persistent")["modified"]
    print("Compose verified: nonroot three-member cluster, CAS, leader kill, durable volume recovery.")
finally:
    subprocess.run(COMPOSE + ["down", "--volumes", "--remove-orphans"], env=ENV, timeout=60)
