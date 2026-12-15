import os
import re
import subprocess
import sys


def main():
    database = os.environ.get("DB_NAME", "")
    row_count = os.environ.get("ROWS", "150000")
    if not re.fullmatch(r"[A-Z][A-Z0-9_]{0,7}", database):
        sys.exit("DB_NAME must be an uppercase Db2 database name of at most 8 characters")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")
    total = int(row_count)
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    values = "(VALUES " + ", ".join(f"({digit})" for digit in range(10)) + ")"
    statements = [f"CONNECT TO {database}@"]
    for index in range(1, 6):
        table = f"FILLER_DATA_{index}"
        count = per_table + (index <= remainder)
        positions = range(len(str(count - 1)))
        expression = " + ".join(f"d{position}.n * {10 ** position}" for position in positions)
        sources = " CROSS JOIN ".join(f"{values} AS d{position}(n)" for position in positions)
        statements.extend([
            "BEGIN ATOMIC IF NOT EXISTS (SELECT 1 FROM SYSCAT.TABLES "
            f"WHERE TABSCHEMA = CURRENT SCHEMA AND TABNAME = '{table}') THEN "
            f"EXECUTE IMMEDIATE 'CREATE TABLE {table} (ID INTEGER NOT NULL PRIMARY KEY, PAYLOAD VARCHAR(2048) NOT NULL)'; "
            "END IF; END@",
            f"DELETE FROM {table}@",
            f"INSERT INTO {table} (ID, PAYLOAD) SELECT n + 1, '{payload}' "
            f"FROM (SELECT {expression} AS n FROM {sources}) AS numbers WHERE n < {count}@",
        ])
    statements.extend(("COMMIT@", "CONNECT RESET@", "TERMINATE@"))
    sql = "\n".join(statements)
    directory = os.path.dirname(os.path.abspath(__file__))
    for target in ("native", "container"):
        command = ["bash", os.path.join(directory, f"db2-{target}.sh"), "-s", "-td@", "-vf", "/dev/stdin"]
        try:
            subprocess.run(command, input=sql, text=True, check=True)
        except FileNotFoundError:
            sys.exit("bash command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"Db2 seeding failed for {target} with exit code {error.returncode}")
        print(f"Db2 populated with {total} rows total on {target}")


if __name__ == "__main__":
    main()
