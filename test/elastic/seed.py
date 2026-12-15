import json
import os
import sys
import urllib.error
import urllib.request


def request(port, method, path, body=None, allow_missing=False):
    headers = {"Content-Type": "application/x-ndjson" if path == "/_bulk" else "application/json"}
    req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", data=body, headers=headers, method=method)
    try:
        with urllib.request.urlopen(req, timeout=120) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        if allow_missing and error.code == 404:
            return None
        raise RuntimeError(f"Elasticsearch HTTP {error.code}: {error.read().decode(errors='replace')}") from error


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
    per_index, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    for name, port in ports:
        try:
            for index in range(1, 6):
                index_name = f"filler_data_{index}"
                request(port, "DELETE", f"/{index_name}", allow_missing=True)
                request(port, "PUT", f"/{index_name}", b"{}")
                count = per_index + (index <= remainder)
                for first in range(1, count + 1, 1000):
                    lines = []
                    for item in range(first, min(first + 1000, count + 1)):
                        lines.append(json.dumps({"index": {"_index": index_name, "_id": str(item)}}))
                        lines.append(json.dumps({"payload": payload}))
                    result = request(port, "POST", "/_bulk", ("\n".join(lines) + "\n").encode())
                    if result.get("errors"):
                        failures = [item["index"]["error"] for item in result.get("items", []) if "error" in item["index"]]
                        raise RuntimeError(f"Bulk indexing failed for {index_name}: {failures[:1]}")
                request(port, "POST", f"/{index_name}/_refresh")
        except (OSError, RuntimeError) as error:
            sys.exit(f"Elasticsearch seeding failed for {name}: {error}")
        print(f"Elasticsearch populated with {total} documents total on {name}")


if __name__ == "__main__":
    main()
