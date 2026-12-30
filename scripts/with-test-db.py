#!/usr/bin/env python3
"""Run a local test command with reusable PostgreSQL databases."""
import argparse
import fcntl
import os
from pathlib import Path
import secrets
import subprocess
import sys
from urllib.parse import parse_qsl, unquote, urlsplit

ERP = Path(__file__).resolve().parents[1]
HOST = ERP.parent / "linear-bits"
PG_HELPER = HOST / "scripts/db/test-postgres.sh"


def native_db(state):
    setup = """
set -euo pipefail
source "$1"
password=$LOCAL_TEST_PASSWORD
unset LOCAL_TEST_PASSWORD
test_postgres_select
[[ -n "$test_postgres_bin" ]] || { echo 'Use PostgreSQL 18 or supply local test database URLs.' >&2; exit 1; }
if [[ ! -d "$2/postgres-data" ]]; then
  test_postgres_start_native "$2" postgres "$password" linear_learn_audit_test
elif ! "$test_postgres_bin/pg_ctl" -D "$2/postgres-data" status >/dev/null; then
  "$test_postgres_bin/pg_ctl" -D "$2/postgres-data" -l "$2/postgres-start.log" -w start
fi
"""
    password_file = state / "db-password"
    if not password_file.exists():
        if (state / "postgres-data").exists():
            raise ValueError("The existing cluster needs its original db-password file.")
        with password_file.open("x") as stream:
            stream.write(secrets.token_hex(32) + "\n")
    password = password_file.read_text().strip()
    setup_env = {key: os.environ[key] for key in
                 ("PATH", "HOME", "TMPDIR", "LANG", "LC_ALL", "LINEAR_TEST_POSTGRES_BIN")
                 if key in os.environ}
    subprocess.run(["bash", "-c", setup, "with-test-db", PG_HELPER, state],
                   env={**setup_env, "LOCAL_TEST_PASSWORD": password}, check=True)
    port = int((state / "postgres-data/postmaster.pid").read_text().splitlines()[3])
    env = {"PATH": os.environ["PATH"], "PGHOST": "127.0.0.1", "PGPORT": str(port),
           "PGUSER": "postgres", "PGPASSWORD": password, "PGCONNECT_TIMEOUT": "5"}
    def query(sql):
        return subprocess.check_output(["psql", "-XAtw", "-d", "postgres", "-c", sql],
                                       text=True, env=env).strip()
    if Path(query("SHOW data_directory")).resolve() != (state / "postgres-data").resolve():
        raise ValueError("The listener belongs to a different PostgreSQL instance.")
    contract = "erp_openapi_integration_test"
    for database in ("linear_learn_audit_test", contract):
        if not query(f"SELECT 1 FROM pg_database WHERE datname = '{database}'"):
            subprocess.run(["createdb", "-w", database], env=env, check=True)
    base = f"postgres://postgres:{password}@127.0.0.1:{port}/"
    return (base + "linear_learn_audit_test?sslmode=disable", base + contract + "?sslmode=disable")


def verify_url(raw):
    url = urlsplit(raw)
    name = unquote(url.path.removeprefix("/"))
    if (url.scheme not in ("postgres", "postgresql") or url.hostname not in ("127.0.0.1", "::1")
            or not url.username or url.fragment or not name.isascii() or not name.replace("_", "").isalnum()
            or not any(word in name.lower() for word in ("test", "integration"))
            or any(word in name.lower() for word in ("dev", "staging", "prod"))
            or any(key != "sslmode" for key, _ in parse_qsl(url.query, keep_blank_values=True))):
        raise ValueError("Expected a disposable, literal-loopback test database URL.")
    env = {"PATH": os.environ["PATH"], "PGUSER": unquote(url.username), "PGHOST": url.hostname,
           "PGPORT": str(url.port or 5432), "PGDATABASE": name, "PGCONNECT_TIMEOUT": "5",
           "PGSSLMODE": dict(parse_qsl(url.query)).get("sslmode", "prefer")}
    for key in ("PGPASSWORD", "PGPASSFILE"):
        if key in os.environ:
            env[key] = os.environ[key]
    if url.password is not None:
        env["PGPASSWORD"] = unquote(url.password)
    result = subprocess.check_output(["psql", "-XAtw", "-c", "SELECT current_database()"],
                                     env=env, text=True).strip()
    if result != name:
        raise ValueError("The server returned a different database name.")
    return (url.port or 5432, name)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("command", nargs=argparse.REMAINDER, help="-- command and arguments")
    command = parser.parse_args().command
    if command[:1] == ["--"]:
        command = command[1:]
    if not command:
        parser.error("supply a test command after --")
    previous_umask = os.umask(0o077)
    state = Path(os.environ.get("LINEAR_TEST_DB_STATE", HOST / ".local/agent-test-db")).resolve()
    state.mkdir(mode=0o700, parents=True, exist_ok=True)
    with (state / "use.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        primary = os.environ.get("INTEGRATION_DATABASE_URL")
        contract = os.environ.get("OPENAPI_CONTRACT_DATABASE_URL")
        if not primary and not contract:
            primary, contract = native_db(state)
        if not primary or not contract:
            raise ValueError("Supply both database URLs or leave both unset for the managed pair.")
        if verify_url(primary) == verify_url(contract):
            raise ValueError("The integration and OpenAPI databases must be separate database targets.")
        env = {**os.environ, "DATABASE_URL": primary, "OWNER_DATABASE_URL": primary,
               "TEST_DATABASE_URL": primary, "INTEGRATION_DATABASE_URL": primary,
               "OPENAPI_CONTRACT_DATABASE_URL": contract, "GOWORK": "off"}
        os.umask(previous_umask)
        subprocess.run(["make", "-C", str(ERP), "backend-database"], env=env, check=True,
                       pass_fds=(lock.fileno(),))
        os.set_inheritable(lock.fileno(), True)
        os.execvpe(command[0], command, env)


if __name__ == "__main__":
    try:
        main()
    except (OSError, ValueError) as error:
        sys.exit(str(error))
    except subprocess.CalledProcessError as error:
        sys.exit(error.returncode or 1)
