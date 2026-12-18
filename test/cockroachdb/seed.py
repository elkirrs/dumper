import os
import subprocess
import sys


def main():
    if os.environ.get("DB_NAME") != "cockroachdb_test":
        sys.exit("DB_NAME must be cockroachdb_test")
    ports = (("DB_PORT", os.environ.get("DB_PORT", "")),
             ("DB_DOCKER_PORT", os.environ.get("DB_DOCKER_PORT", "")))
    rows = os.environ.get("ROWS", "150000")
    for name, port in ports:
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port number between 1 and 65535")
    if int(ports[0][1]) == int(ports[1][1]):
        sys.exit("DB_PORT and DB_DOCKER_PORT must be different")
    if not rows.isascii() or not rows.isdecimal() or not 5 <= int(rows) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")

    total = int(rows)
    each, remainder = divmod(total, 5)
    statements = ["CREATE DATABASE IF NOT EXISTS cockroachdb_test;"]
    for index in range(1, 6):
        table = f"cockroachdb_test.public.filler_data_{index}"
        count = each + (index <= remainder)
        statements.extend([
            f"CREATE TABLE IF NOT EXISTS {table} (id INT PRIMARY KEY, payload STRING NOT NULL);",
            f"TRUNCATE TABLE {table};",
            f"INSERT INTO {table} SELECT i, repeat(md5(i::STRING), 64) FROM generate_series(1, {count}) AS g(i);",
        ])
    binary = "/opt/dumper-test-cockroachdb-v25.4.23/cockroach"
    for name, port in ports:
        for sql in statements:
            command = [binary, "sql", "--insecure", f"--host=127.0.0.1:{port}", "--execute", sql]
            try:
                subprocess.run(command, check=True)
            except FileNotFoundError:
                sys.exit(f"CockroachDB executable not found: {binary}")
            except subprocess.CalledProcessError as error:
                sys.exit(f"CockroachDB seeding failed for {name} with exit code {error.returncode}")
        print(f"CockroachDB seeded {total} rows across five tables on {name}", flush=True)


if __name__ == "__main__":
    main()
