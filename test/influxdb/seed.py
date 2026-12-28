import json
import os
from pathlib import Path
import stat
import sys
import urllib.error
import urllib.parse
import urllib.request


def v3_token(name, port, filename):
    configured = os.environ.get(name, "")
    if configured and configured != "example-local-token":
        return configured

    directory = Path.home() / ".local" / "state" / "dumper" / "influxdb3"
    directory.mkdir(mode=0o700, parents=True, exist_ok=True)
    info = directory.lstat()
    if not stat.S_ISDIR(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise RuntimeError(f"InfluxDB 3 token directory must be private and owned by the current user: {directory}")
    path = directory / filename

    try:
        fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    except FileExistsError:
        pass
    else:
        if name == "DB3_TOKEN" and not Path(
            "/etc/systemd/system/influxdb3-core.service.d/dumper-test.conf"
        ).is_file():
            os.close(fd)
            path.unlink()
            raise RuntimeError(f"Existing native InfluxDB 3 is not managed by this test; set {name} in .env")
        try:
            request = urllib.request.Request(
                f"http://127.0.0.1:{port}/api/v3/configure/token/admin",
                data=b"",
                method="POST",
            )
            with os.fdopen(fd, "wb") as saved:
                try:
                    with urllib.request.urlopen(request, timeout=60) as response:
                        if response.status != 201:
                            raise RuntimeError(f"Unexpected token creation status: HTTP {response.status}")
                        saved.write(response.read())
                        saved.flush()
                        os.fsync(saved.fileno())
                except urllib.error.HTTPError as error:
                    path.unlink()
                    raise RuntimeError(
                        f"Cannot create the first InfluxDB 3 admin token on {name} "
                        f"(HTTP {error.code}); set an existing admin token in .env"
                    ) from error
        except OSError as error:
            raise RuntimeError(
                f"Could not create or save the InfluxDB 3 token for {name}; "
                f"check {path} and provide an existing token in .env if needed"
            ) from error

    info = path.lstat()
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid() or info.st_mode & 0o077:
        raise RuntimeError(f"InfluxDB 3 token file must be private and owned by the current user: {path}")
    try:
        with path.open(encoding="utf-8") as saved:
            token = json.load(saved)["token"]
        if not isinstance(token, str) or not token:
            raise ValueError("empty token")
    except (OSError, ValueError, KeyError, TypeError) as error:
        raise RuntimeError(f"Cannot read the saved InfluxDB 3 token at {path}; set {name} in .env") from error
    return token


def send(port, path, body, token, content_type, method="POST", auth="Token", allow_not_found=False):
    request = urllib.request.Request(
        f"http://127.0.0.1:{port}{path}",
        data=body,
        method=method,
        headers={"Authorization": f"{auth} {token}", "Content-Type": content_type},
    )
    try:
        with urllib.request.urlopen(request, timeout=60) as response:
            response.read()
            return response.status
    except urllib.error.HTTPError as error:
        if allow_not_found and error.code == 404:
            return error.code
        detail = error.read().decode(errors="replace").replace(token, "[redacted]")
        raise RuntimeError(f"InfluxDB HTTP {error.code}: {detail}") from error


def write_measurement(port, path, token, auth, measurement, count, payload):
    for first in range(1, count + 1, 1000):
        lines = [
            f'{measurement} value={item}i,payload="{payload}" {1700000000000000000 + item}'
            for item in range(first, min(first + 1000, count + 1))
        ]
        send(port, path, "\n".join(lines).encode(), token, "text/plain", auth=auth)


def main():
    required = ("DB_PORT", "DB_DOCKER_PORT", "DB_TOKEN", "DB_ORG", "DB_BUCKET")
    missing = [key for key in required if not os.environ.get(key)]
    if missing:
        sys.exit(f"Missing InfluxDB settings: {', '.join(missing)}")
    ports = (("DB_PORT", os.environ["DB_PORT"]), ("DB_DOCKER_PORT", os.environ["DB_DOCKER_PORT"]))
    v3_ports = (("DB3_PORT", os.environ.get("DB3_PORT") or "8181"),
                ("DB3_DOCKER_PORT", os.environ.get("DB3_DOCKER_PORT") or "8182"))
    row_count = os.environ.get("ROWS", "150000")
    for name, port in ports + v3_ports:
        if not port.isascii() or not port.isdecimal() or not 1 <= int(port) <= 65535:
            sys.exit(f"{name} must be a port number between 1 and 65535")
    if len({int(port) for _, port in ports + v3_ports}) != 4:
        sys.exit("InfluxDB 2.x and 3.x ports must all be different")
    if not row_count.isascii() or not row_count.isdecimal() or not 5 <= int(row_count) <= 2147483647:
        sys.exit("ROWS must be an integer between 5 and 2147483647")
    try:
        v3_tokens = (
            v3_token("DB3_TOKEN", v3_ports[0][1], "native.json"),
            v3_token("DB3_DOCKER_TOKEN", v3_ports[1][1], "docker.json"),
        )
    except (OSError, RuntimeError) as error:
        sys.exit(f"InfluxDB 3 token setup failed: {error}")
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
                write_measurement(port, f"/api/v2/write?{params}&precision=ns", token,
                                  "Token", measurement, count, payload)
        except (OSError, RuntimeError) as error:
            sys.exit(f"InfluxDB seeding failed for {name}: {error}")
        print(f"InfluxDB populated with {total} points total on {name}")

    database = "dumper-test-v3"
    database_path = "/api/v3/configure/database"
    database_body = json.dumps({"db": database}).encode()
    delete_params = urllib.parse.urlencode({"db": database, "hard_delete_at": "now"})
    write_params = urllib.parse.urlencode({
        "db": database, "precision": "nanosecond", "accept_partial": "false",
    })
    for (name, port), token in zip(v3_ports, v3_tokens):
        try:
            status = send(port, f"{database_path}?{delete_params}", None, token, "application/json",
                          method="DELETE", auth="Bearer", allow_not_found=True)
            if status != 404:
                print(f"Recreating InfluxDB 3 test database {database} on {name}")
            send(port, database_path, database_body, token, "application/json", auth="Bearer")
            for index in range(1, 6):
                count = per_measurement + (index <= remainder)
                write_measurement(port, f"/api/v3/write_lp?{write_params}", token, "Bearer",
                                  f"filler_data_{index}", count, payload)
        except (OSError, RuntimeError) as error:
            sys.exit(f"InfluxDB 3 seeding failed for {name}: {error}")
        print(f"InfluxDB 3 database {database} populated with {total} points total on {name}")


if __name__ == "__main__":
    main()
