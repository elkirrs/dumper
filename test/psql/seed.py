import os
import subprocess
import sys


def main():
    required = ("DB_NAME", "DB_USER", "DB_PASS", "DB_PORT", "DB_DOCKER_PORT")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing database settings: {', '.join(missing)}")

    ports = (("DB_PORT", os.environ["DB_PORT"]), ("DB_DOCKER_PORT", os.environ["DB_DOCKER_PORT"]))
    row_count = os.environ.get("ROWS", "150000")
    for name, port in ports:
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port number between 1 and 65535")
    if int(ports[0][1]) == int(ports[1][1]):
        sys.exit("DB_PORT and DB_DOCKER_PORT must be different")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")

    total_rows = int(row_count)
    rows_per_table, remainder = divmod(total_rows, 5)
    statements = ["BEGIN;"]
    for index in range(1, 6):
        table = f"filler_data_{index}"
        count = rows_per_table + (index <= remainder)
        statements.extend([
            f"CREATE TABLE IF NOT EXISTS {table} (id integer PRIMARY KEY, payload text NOT NULL);",
            f"TRUNCATE {table};",
            f"INSERT INTO {table} SELECT i, repeat(md5(i::text), 64) FROM generate_series(1, {count}) AS i;",
        ])
    statements.append("COMMIT;")
    sql = "".join(statements)

    env = os.environ.copy()
    env["PGPASSWORD"] = env["DB_PASS"]
    for name, port in ports:
        command = [
            "psql",
            "-h", env.get("DB_HOST", "127.0.0.1"),
            "-p", port,
            "-U", env["DB_USER"],
            "-d", env["DB_NAME"],
            "-v", "ON_ERROR_STOP=1",
            "-c",
            sql,
        ]
        try:
            subprocess.run(command, env=env, check=True)
        except FileNotFoundError:
            sys.exit("psql command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"PostgreSQL seeding failed for {name} with exit code {error.returncode}")

        print(f"PostgreSQL filler_data_1 through filler_data_5 populated with {total_rows} rows total on {name}")


if __name__ == "__main__":
    main()
