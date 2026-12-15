import os
import sqlite3
import sys


def main():
    row_count = os.environ.get("ROWS", "150000")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")

    total = int(row_count)
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    directory = os.path.dirname(os.path.abspath(__file__))
    for filename in ("native.db", "container.db"):
        path = os.path.join(directory, filename)
        if os.path.islink(path) or not os.path.isfile(path):
            sys.exit(f"SQLite file is missing or is a symbolic link: {path}")
        try:
            with sqlite3.connect(path) as connection:
                for index in range(1, 6):
                    table = f"filler_data_{index}"
                    count = per_table + (index <= remainder)
                    connection.execute(f"CREATE TABLE IF NOT EXISTS {table} (id INTEGER PRIMARY KEY, payload TEXT NOT NULL)")
                    connection.execute(f"DELETE FROM {table}")
                    connection.executemany(
                        f"INSERT INTO {table} (id, payload) VALUES (?, ?)",
                        ((item, payload) for item in range(1, count + 1)),
                    )
        except sqlite3.Error as error:
            sys.exit(f"SQLite seeding failed for {filename}: {error}")
        print(f"SQLite filler_data_1 through filler_data_5 populated with {total} rows total in {filename}")


if __name__ == "__main__":
    main()
