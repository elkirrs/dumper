import os
import sys
import urllib.error
import urllib.parse
import urllib.request


def send(port, path, body, token, content_type):
    request = urllib.request.Request(
        f"http://127.0.0.1:{port}{path}",
        data=body,
        method="POST",
        headers={"Authorization": f"Token {token}", "Content-Type": content_type},
    )
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            response.read()
    except urllib.error.HTTPError as error:
        detail = error.read().decode(errors="replace")
        raise RuntimeError(f"InfluxDB HTTP {error.code}: {detail}") from error


def main():
    required = ("DB_PORT", "DB_DOCKER_PORT", "DB_TOKEN", "DB_ORG", "DB_BUCKET")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing InfluxDB settings: {', '.join(missing)}")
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
    per_measurement, remainder = divmod(total, 5)
    params = urllib.parse.urlencode({"org": os.environ["DB_ORG"], "bucket": os.environ["DB_BUCKET"]})
    token = os.environ["DB_TOKEN"]
    payload = "0123456789abcdef" * 128
    for name, port in ports:
        try:
            for index in range(1, 6):
                measurement = f"filler_data_{index}"
                body = (
                    '{"start":"1970-01-01T00:00:00Z","stop":"2100-01-01T00:00:00Z",'
                    f'"predicate":"_measurement=\\"{measurement}\\""' + "}"
                ).encode()
                send(port, f"/api/v2/delete?{params}", body, token, "application/json")
                count = per_measurement + (index <= remainder)
                for first in range(1, count + 1, 1000):
                    lines = [
                        f'{measurement} value={item}i,payload="{payload}" {1700000000000000000 + item}'
                        for item in range(first, min(first + 1000, count + 1))
                    ]
                    send(port, f"/api/v2/write?{params}&precision=ns", "\n".join(lines).encode(), token, "text/plain")
        except (OSError, RuntimeError) as error:
            sys.exit(f"InfluxDB seeding failed for {name}: {error}")
        print(f"InfluxDB populated with {total} points total on {name}")


if __name__ == "__main__":
    main()
