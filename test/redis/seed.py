import os
import socket
import sys


def command(connection, stream, *parts):
    encoded = [str(part).encode() if not isinstance(part, bytes) else part for part in parts]
    request = [f"*{len(encoded)}\r\n".encode()]
    for part in encoded:
        request.extend((f"${len(part)}\r\n".encode(), part, b"\r\n"))
    connection.sendall(b"".join(request))
    response = stream.readline()
    if not response.endswith(b"\r\n"):
        raise RuntimeError("Redis returned an incomplete response")
    if response.startswith(b"-"):
        raise RuntimeError(response[1:-2].decode(errors="replace"))
    if not response.startswith((b"+", b":")):
        raise RuntimeError("Redis returned an unexpected response")
    return response[1:-2]


def main():
    required = ("DB_PASS", "DB_PORT", "DB_DOCKER_PORT")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing Redis settings: {', '.join(missing)}")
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
    rows_per_hash, remainder = divmod(total_rows, 5)
    payload = b"0123456789abcdef" * 128
    for name, port in ports:
        try:
            with socket.create_connection((os.environ.get("DB_HOST", "127.0.0.1"), int(port)), timeout=60) as connection:
                with connection.makefile("rb") as stream:
                    if command(connection, stream, "AUTH", os.environ["DB_PASS"]) != b"OK":
                        raise RuntimeError("Redis authentication failed")
                    for index in range(1, 6):
                        key = f"filler_data_{index}"
                        count = rows_per_hash + (index <= remainder)
                        command(connection, stream, "DEL", key)
                        for first in range(1, count + 1, 1000):
                            fields = []
                            for item in range(first, min(first + 1000, count + 1)):
                                fields.extend((item, payload))
                            command(connection, stream, "HSET", key, *fields)
        except (OSError, RuntimeError) as error:
            sys.exit(f"Redis seeding failed for {name}: {error}")
        print(f"Redis filler_data_1 through filler_data_5 populated with {total_rows} fields total on {name}")


if __name__ == "__main__":
    main()
