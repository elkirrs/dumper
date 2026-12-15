import os
import subprocess
import sys


def main():
    ports = (("DB_PORT", os.environ.get("DB_PORT", "")), ("DB_DOCKER_PORT", os.environ.get("DB_DOCKER_PORT", "")))
    row_count = os.environ.get("ROWS", "150000")
    for name, port in ports:
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port number between 1 and 65535")
    if int(ports[0][1]) == int(ports[1][1]):
        sys.exit("DB_PORT and DB_DOCKER_PORT must be different")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")
    total = int(row_count)
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    cqlsh = os.path.join(os.path.dirname(os.path.abspath(__file__)), "cqlsh.sh")
    for name, port in ports:
        try:
            with subprocess.Popen(
                ["bash", cqlsh, "127.0.0.1", port],
                stdin=subprocess.PIPE, text=True,
            ) as process:
                process.stdin.write(
                    "CREATE KEYSPACE IF NOT EXISTS dumper_test WITH replication = "
                    "{'class':'SimpleStrategy','replication_factor':1};\n"
                )
                for index in range(1, 6):
                    table = f"dumper_test.filler_data_{index}"
                    count = per_table + (index <= remainder)
                    process.stdin.write(f"CREATE TABLE IF NOT EXISTS {table} (id int PRIMARY KEY, payload text);\n")
                    process.stdin.write(f"TRUNCATE {table};\n")
                    for item in range(1, count + 1):
                        process.stdin.write(f"INSERT INTO {table} (id, payload) VALUES ({item}, '{payload}');\n")
                process.stdin.close()
                if process.wait() != 0:
                    raise RuntimeError(f"cqlsh exited with status {process.returncode}")
        except (OSError, RuntimeError) as error:
            sys.exit(f"Cassandra seeding failed for {name}: {error}")
        print(f"Cassandra populated with {total} rows total on {name}")


if __name__ == "__main__":
    main()
