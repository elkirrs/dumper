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
    statements = [
        f"SET SESSION cte_max_recursion_depth = {rows_per_table + (remainder > 0)};"
    ]
    for index in range(1, 6):
        statements.append(
            f"CREATE TABLE IF NOT EXISTS filler_data_{index} "
            "(id integer PRIMARY KEY, payload text NOT NULL) ENGINE=InnoDB;"
        )
    statements.append("START TRANSACTION;")
    for index in range(1, 6):
        table = f"filler_data_{index}"
        count = rows_per_table + (index <= remainder)
        statements.extend([
            f"DELETE FROM {table};",
            f"INSERT INTO {table} (id, payload) "
            f"WITH RECURSIVE seq AS (SELECT 1 AS i UNION ALL SELECT i + 1 FROM seq WHERE i < {count}) "
            "SELECT i, REPEAT(MD5(CAST(i AS CHAR)), 64) FROM seq;",
        ])
    statements.append("COMMIT;")
    sql = "".join(statements)

    env = os.environ.copy()
    env["MYSQL_PWD"] = env["DB_PASS"]
    for name, port in ports:
        command = [
            "mysql",
            "--protocol=TCP",
            "-h", env.get("DB_HOST", "127.0.0.1"),
            "-P", port,
            "-u", env["DB_USER"],
            env["DB_NAME"],
        ]
        try:
            subprocess.run(command, input=sql, text=True, env=env, check=True)
        except FileNotFoundError:
            sys.exit("mysql command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"MySQL seeding failed for {name} with exit code {error.returncode}")

        print(f"MySQL filler_data_1 through filler_data_5 populated with {total_rows} rows total on {name}")


if __name__ == "__main__":
    main()
