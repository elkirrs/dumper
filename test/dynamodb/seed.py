import datetime
from concurrent.futures import FIRST_COMPLETED, ThreadPoolExecutor, wait
import hashlib
import hmac
import json
import os
import sys
import time
import urllib.error
import urllib.request


class DynamoError(Exception):
    def __init__(self, code, message):
        super().__init__(message)
        self.code = code


def request(port, action, body):
    payload = json.dumps(body, separators=(",", ":")).encode()
    now = datetime.datetime.now(datetime.timezone.utc)
    date = now.strftime("%Y%m%d")
    timestamp = now.strftime("%Y%m%dT%H%M%SZ")
    target = f"DynamoDB_20120810.{action}"
    host = f"127.0.0.1:{port}"
    content_type = "application/x-amz-json-1.0"
    headers = (
        f"content-type:{content_type}\nhost:{host}\n"
        f"x-amz-date:{timestamp}\nx-amz-target:{target}\n"
    )
    signed_headers = "content-type;host;x-amz-date;x-amz-target"
    canonical = "\n".join(("POST", "/", "", headers, signed_headers, hashlib.sha256(payload).hexdigest()))
    scope = f"{date}/us-east-1/dynamodb/aws4_request"
    to_sign = "\n".join(("AWS4-HMAC-SHA256", timestamp, scope, hashlib.sha256(canonical.encode()).hexdigest()))
    key = b"AWS4local"
    for part in (date, "us-east-1", "dynamodb", "aws4_request"):
        key = hmac.new(key, part.encode(), hashlib.sha256).digest()
    signature = hmac.new(key, to_sign.encode(), hashlib.sha256).hexdigest()
    authorization = (
        f"AWS4-HMAC-SHA256 Credential=local/{scope}, "
        f"SignedHeaders={signed_headers}, Signature={signature}"
    )
    req = urllib.request.Request(
        f"http://{host}/", data=payload, method="POST",
        headers={"Content-Type": content_type, "X-Amz-Date": timestamp,
                 "X-Amz-Target": target, "Authorization": authorization},
    )
    try:
        with urllib.request.urlopen(req, timeout=60) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        result = json.load(error)
        code = result.get("__type", "").split("#")[-1]
        raise DynamoError(code, result.get("message", str(error))) from error


def batch_write(port, table, items):
    pending = {table: items}
    for attempt in range(10):
        pending = request(port, "BatchWriteItem", {"RequestItems": pending}).get("UnprocessedItems", {})
        if not pending:
            return
        time.sleep(min(2 ** attempt / 10, 5))
    raise RuntimeError(f"Unprocessed items remain in {table}")


def seed_table(port, table, count, payload):
    print(f"[{port}] {table}: recreating table", flush=True)
    delete_requested = False
    for _ in range(60):
        try:
            status = request(port, "DescribeTable", {"TableName": table})["Table"]["TableStatus"]
        except DynamoError as error:
            if error.code != "ResourceNotFoundException":
                raise
            break
        if status == "ACTIVE" and not delete_requested:
            request(port, "DeleteTable", {"TableName": table})
            delete_requested = True
        elif status not in ("ACTIVE", "CREATING", "UPDATING", "DELETING"):
            raise RuntimeError(f"Table {table} has unexpected status: {status}")
        time.sleep(1)
    else:
        raise RuntimeError(f"Table {table} was not deleted within 60 attempts")

    request(port, "CreateTable", {
        "TableName": table,
        "KeySchema": [{"AttributeName": "id", "KeyType": "HASH"}],
        "AttributeDefinitions": [{"AttributeName": "id", "AttributeType": "N"}],
        "BillingMode": "PAY_PER_REQUEST",
    })
    for _ in range(60):
        if request(port, "DescribeTable", {"TableName": table})["Table"]["TableStatus"] == "ACTIVE":
            break
        time.sleep(1)
    else:
        raise RuntimeError(f"Table {table} did not become active")

    print(f"[{port}] {table}: writing {count} items", flush=True)
    last_progress = time.monotonic()
    written = 0
    first = 1
    with ThreadPoolExecutor(max_workers=4) as executor:
        pending = {}
        try:
            while first <= count or pending:
                while first <= count and len(pending) < 4:
                    items = [
                        {"PutRequest": {"Item": {"id": {"N": str(item)}, "payload": {"S": payload}}}}
                        for item in range(first, min(first + 25, count + 1))
                    ]
                    pending[executor.submit(batch_write, port, table, items)] = len(items)
                    first += len(items)
                completed, _ = wait(pending, return_when=FIRST_COMPLETED)
                for future in completed:
                    future.result()
                    written += pending.pop(future)
                if time.monotonic() - last_progress >= 5:
                    print(f"[{port}] {table}: written {written}/{count}", flush=True)
                    last_progress = time.monotonic()
        finally:
            for future in pending:
                future.cancel()
    print(f"[{port}] {table}: written {count}/{count}", flush=True)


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
    per_table, remainder = divmod(total, 5)
    payload = "0123456789abcdef" * 128
    for name, port in ports:
        try:
            for index in range(1, 6):
                seed_table(port, f"filler_data_{index}", per_table + (index <= remainder), payload)
        except (DynamoError, OSError, RuntimeError) as error:
            sys.exit(f"DynamoDB Local seeding failed for {name}: {error}")
        print(f"DynamoDB Local populated with {total} items total on {name}", flush=True)


if __name__ == "__main__":
    main()
