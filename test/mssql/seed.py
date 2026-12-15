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
    statements = ["SET XACT_ABORT ON; BEGIN TRY BEGIN TRANSACTION;"]
    digits = "(VALUES " + ", ".join(f"({digit})" for digit in range(10)) + ")"
    for index in range(1, 6):
        table = f"filler_data_{index}"
        count = rows_per_table + (index <= remainder)
        positions = range(len(str(count - 1)))
        expression = " + ".join(f"d{position}.n * {10 ** position}" for position in positions)
        sources = " CROSS JOIN ".join(f"{digits} AS d{position}(n)" for position in positions)
        statements.extend([
            f"IF OBJECT_ID(N'dbo.{table}', N'U') IS NULL "
            f"CREATE TABLE dbo.{table} (id int PRIMARY KEY, payload varchar(max) NOT NULL);",
            f"DELETE FROM dbo.{table};",
            f"INSERT INTO dbo.{table} (id, payload) SELECT n + 1, "
            "REPLICATE(CONVERT(varchar(32), HASHBYTES('MD5', CONVERT(varchar(10), n + 1)), 2), 64) "
            f"FROM (SELECT {expression} AS n FROM {sources}) AS numbers WHERE n < {count};",
        ])
    statements.append(
        "COMMIT TRANSACTION; END TRY BEGIN CATCH "
        "IF @@TRANCOUNT > 0 ROLLBACK TRANSACTION; THROW; END CATCH;"
    )
    sql = "".join(statements)
    env = os.environ.copy()
    env["SQLCMDPASSWORD"] = env["DB_PASS"]
    for name, port in ports:
        command = [
            "/opt/mssql-tools18/bin/sqlcmd",
            "-S", f"{env.get('DB_HOST', '127.0.0.1')},{port}",
            "-C",
            "-U", env["DB_USER"],
            "-d", env["DB_NAME"],
            "-b",
        ]
        try:
            subprocess.run(command, input=sql, text=True, env=env, check=True)
        except FileNotFoundError:
            sys.exit("sqlcmd command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"SQL Server seeding failed for {name} with exit code {error.returncode}")

        print(f"SQL Server filler_data_1 through filler_data_5 populated with {total_rows} rows total on {name}")


if __name__ == "__main__":
    main()
