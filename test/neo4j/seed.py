import base64
import json
import os
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request


def query(port, auth, statement, parameters):
    body = json.dumps({"statements": [{"statement": statement, "parameters": parameters}]}).encode()
    request = urllib.request.Request(
        f"http://127.0.0.1:{port}/db/neo4j/tx/commit", data=body, method="POST",
        headers={"Authorization": f"Basic {auth}", "Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=120) as response:
            result = json.load(response)
    except urllib.error.HTTPError as error:
        raise RuntimeError(f"Neo4j HTTP {error.code}: {error.read().decode(errors='replace')}") from error
    if result.get("errors"):
        raise RuntimeError(f"Neo4j query failed: {result['errors']}")


def listening(port):
    try:
        with socket.create_connection(("127.0.0.1", int(port)), timeout=3):
            return True
    except OSError:
        return False


def main():
    required = ("DB_USER", "DB_PASS", "DB_PORT", "DB_DOCKER_PORT")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing Neo4j settings: {', '.join(missing)}")
    ports = (("DB_PORT", os.environ["DB_PORT"]), ("DB_DOCKER_PORT", os.environ["DB_DOCKER_PORT"]))
    row_count = os.environ.get("ROWS", "150000")
    for name, port in ports:
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port number between 1 and 65535")
    if int(ports[0][1]) == int(ports[1][1]):
        sys.exit("DB_PORT and DB_DOCKER_PORT must be different")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")
    total = int(row_count)
    per_label, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    auth = base64.b64encode(f"{os.environ['DB_USER']}:{os.environ['DB_PASS']}".encode()).decode()
    for name, port in ports:
        try:
            for index in range(1, 6):
                label = f"filler_data_{index}"
                query(port, auth, f"MATCH (n:{label}) DELETE n", {})
                count = per_label + (index <= remainder)
                for first in range(1, count + 1, 1000):
                    query(port, auth, f"UNWIND range($first, $last) AS id CREATE (:{label} {{id: id, payload: $payload}})",
                          {"first": first, "last": min(first + 999, count), "payload": payload})
        except (OSError, RuntimeError) as error:
            sys.exit(f"Neo4j seeding failed for {name}: {error}")
        print(f"Neo4j populated with {total} nodes total on {name}", flush=True)

    script_dir = os.path.dirname(os.path.abspath(__file__))
    sudo = [] if os.geteuid() == 0 else ["sudo", "-A"]
    commands = (
        ("native Neo4j", [*sudo, "systemctl", "stop", "neo4j"]),
        ("Neo4j container", [
            *sudo, "docker", "compose", "--env-file", os.path.join(script_dir, ".env"),
            "-f", os.path.join(script_dir, "compose.yaml"), "stop", "--timeout", "120", "neo4j",
        ]),
    )
    for name, command in commands:
        print(f"Stopping {name} for the offline dump.", flush=True)
        try:
            subprocess.run(command, check=True, timeout=150)
        except (OSError, subprocess.CalledProcessError, subprocess.TimeoutExpired) as error:
            sys.exit(f"Failed to stop {name}: {error}")

    print("Waiting for both Neo4j HTTP ports to close.", flush=True)
    deadline = time.monotonic() + 120
    offline_checks = 0
    while offline_checks < 3:
        if time.monotonic() >= deadline:
            sys.exit("Neo4j shutdown timed out: both HTTP ports must be closed before the offline dump")
        offline_checks = offline_checks + 1 if all(not listening(port) for _, port in ports) else 0
        time.sleep(2)
    print("Both Neo4j instances are stopped; ready for the offline dump.", flush=True)


if __name__ == "__main__":
    main()
