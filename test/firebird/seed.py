import os
import subprocess
import sys


def main():
    required = ("DB_USER", "DB_PASS", "DB_PORT", "DB_DOCKER_PORT")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing Firebird settings: {', '.join(missing)}")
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
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    statements = ["SET TERM ^ ;"]
    for index in range(1, 6):
        table = f"FILLER_DATA_{index}"
        statements.append(
            "EXECUTE BLOCK AS BEGIN "
            f"IF (NOT EXISTS(SELECT 1 FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = '{table}')) "
            f"THEN EXECUTE STATEMENT 'CREATE TABLE {table} "
            "(ID INTEGER NOT NULL PRIMARY KEY, PAYLOAD VARCHAR(2048) CHARACTER SET ASCII NOT NULL)'; "
            "END^"
        )
    statements.append("COMMIT^")
    for index in range(1, 6):
        table = f"FILLER_DATA_{index}"
        count = per_table + (index <= remainder)
        statements.append(
            f"EXECUTE BLOCK AS DECLARE VARIABLE I INTEGER; BEGIN DELETE FROM {table}; I = 1; "
            f"WHILE (I <= {count}) DO BEGIN INSERT INTO {table} (ID, PAYLOAD) "
            f"VALUES (:I, '{payload}'); I = I + 1; END END^"
        )
    statements.extend(("COMMIT^", "SET TERM ; ^", "QUIT;"))
    sql = "\n".join(statements)
    env = os.environ.copy()
    env["ISC_USER"] = env["DB_USER"]
    env["ISC_PASSWORD"] = env["DB_PASS"]
    for name, port in ports:
        command = ["isql-fb", "-q", "-bail", f"localhost/{port}:/var/lib/firebird/data/dumper.fdb"]
        try:
            subprocess.run(command, input=sql, text=True, env=env, check=True)
        except FileNotFoundError:
            sys.exit("isql-fb command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"Firebird seeding failed for {name} with exit code {error.returncode}")
        print(f"Firebird populated with {total} rows total on {name}")


if __name__ == "__main__":
    main()
