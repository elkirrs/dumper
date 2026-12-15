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

    script = """
try {
    const result = db.getSiblingDB("admin").auth(process.env.DB_USER, process.env.DB_PASS);
    if (!result.ok) throw new Error("MongoDB authentication failed");
    const target = db.getSiblingDB(process.env.DB_NAME);
    const total = Number(process.env.ROWS);
    const perCollection = Math.floor(total / 5);
    const remainder = total % 5;
    const payload = "0123456789abcdef".repeat(128);
    for (let index = 1; index <= 5; index++) {
        const collection = target.getCollection("filler_data_" + index);
        const count = perCollection + (index <= remainder ? 1 : 0);
        collection.deleteMany({});
        for (let first = 1; first <= count; first += 1000) {
            const documents = [];
            for (let id = first; id <= Math.min(first + 999, count); id++) {
                documents.push({_id: id, payload: payload});
            }
            collection.insertMany(documents);
        }
    }
} catch (error) {
    console.error(error.message);
    quit(1);
}
"""
    env = os.environ.copy()
    env["ROWS"] = row_count
    for name, port in ports:
        command = [
            "mongosh",
            "--quiet",
            "--host", env.get("DB_HOST", "127.0.0.1"),
            "--port", port,
            "--file", "/dev/stdin",
        ]
        try:
            subprocess.run(command, input=script, text=True, env=env, check=True)
        except FileNotFoundError:
            sys.exit("mongosh command not found")
        except subprocess.CalledProcessError as error:
            sys.exit(f"MongoDB seeding failed for {name} with exit code {error.returncode}")

        print(f"MongoDB filler_data_1 through filler_data_5 populated with {row_count} documents total on {name}")


if __name__ == "__main__":
    main()
