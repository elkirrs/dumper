import os
import re
import subprocess
import sys


def main():
    native_port = os.environ.get("DB_PORT", "")
    docker_port = os.environ.get("DB_DOCKER_PORT", "")
    database = os.environ.get("DB_NAME", "")
    rows = os.environ.get("ROWS", "150000")
    if not re.fullmatch(r"[a-z][a-z0-9_]{0,191}", database):
        sys.exit("DB_NAME must start with a lowercase letter and contain only lowercase letters, digits or underscores")
    for name, port in (("DB_PORT", native_port), ("DB_DOCKER_PORT", docker_port)):
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port between 1 and 65535")
        if int(port) in (10000, 17000, 19042):
            sys.exit(f"{name} is reserved for native ScyllaDB")
    if int(native_port) == int(docker_port):
        sys.exit("DB_PORT and DB_DOCKER_PORT must be different")
    native_port = str(int(native_port))
    if not rows.isascii() or not rows.isdecimal() or not 5 <= int(rows) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")
    if not os.path.isfile("/etc/scylla.d/dumper-fixture-ready"):
        sys.exit("Native ScyllaDB fixture marker is missing")

    directory = os.path.dirname(os.path.abspath(__file__))
    docker = ["docker"] if os.geteuid() == 0 else ["sudo", "-A", "docker"]
    native = ["cqlsh", "127.0.0.1", native_port]
    container = docker + [
        "compose", "--env-file", os.path.join(directory, ".env"),
        "-f", os.path.join(directory, "compose.yaml"), "exec", "-T", "scylladb", "cqlsh",
    ]
    try:
        identity = subprocess.run(
            native + ["-e", "SELECT cluster_name FROM system.local"],
            check=True, capture_output=True, text=True,
        )
        if "dumper-test-native" not in (line.strip() for line in identity.stdout.splitlines()):
            sys.exit("Native ScyllaDB is not the dumper test cluster")
        subprocess.run(
            container + ["-e", "SELECT release_version FROM system.local"],
            check=True, stdout=subprocess.DEVNULL,
        )
    except (OSError, subprocess.CalledProcessError) as error:
        sys.exit(f"ScyllaDB connection check failed: {error}")

    total = int(rows)
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    for name, command in (("native", native), ("Docker", container)):
        try:
            subprocess.run(
                command + [
                    "-e",
                    f'CREATE KEYSPACE IF NOT EXISTS "{database}" WITH replication = '
                    "{'class':'NetworkTopologyStrategy','replication_factor':1};",
                ],
                check=True,
            )
            for index in range(1, 6):
                table = f'"{database}".filler_data_{index}'
                subprocess.run(
                    command + ["-e", f"CREATE TABLE IF NOT EXISTS {table} (id int PRIMARY KEY, payload text);"],
                    check=True,
                )
                subprocess.run(command + ["-e", f"TRUNCATE {table};"], check=True)
                count = per_table + (index <= remainder)
                with subprocess.Popen(command, stdin=subprocess.PIPE, text=True) as process:
                    assert process.stdin is not None
                    for item in range(1, count + 1):
                        process.stdin.write(f"INSERT INTO {table} (id, payload) VALUES ({item}, '{payload}');\n")
                    process.stdin.close()
                    if process.wait() != 0:
                        raise RuntimeError(f"cqlsh exited with status {process.returncode}")
        except (OSError, RuntimeError, subprocess.CalledProcessError) as error:
            sys.exit(f"ScyllaDB seeding failed for {name}: {error}")
        print(f"ScyllaDB {name}: populated {total} rows", flush=True)


if __name__ == "__main__":
    main()
