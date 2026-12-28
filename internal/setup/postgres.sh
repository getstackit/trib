# Starts a throwaway Postgres for the rest of a check in trib.yaml:
#   . scripts/postgres.sh
# It has the user and the database in POSTGRES_USER and POSTGRES_DB, takes any password, and is on
# the port in PGPORT, so that several checks can have one each. It ends with the check.

if [ "$(id -u)" = 0 ]; then
  for bin in /usr/lib/postgresql/*/bin; do # Debian's, which every user can run
    if [ -x "$bin/initdb" ]; then PATH="$bin:$PATH"; fi
  done
fi
if ! command -v initdb >/dev/null; then
  echo 'there is no Postgres here: add "conda:postgresql" to the tools in mise.toml' >&2
  exit 1
fi

export PGHOST=127.0.0.1 PGUSER="${POSTGRES_USER:-postgres}"
export PGDATABASE="${POSTGRES_DB:-$PGUSER}"
postgres_dir="$(mktemp -d "${TMPDIR:-/tmp}/postgres.XXXXXX")"
postgres_as=
if [ "$(id -u)" = 0 ]; then
  # Postgres refuses to run as root.
  chown postgres "$postgres_dir"
  postgres_as="runuser -u postgres --"
fi
postgres_pid=
trap 'if [ -n "$postgres_pid" ]; then kill "$postgres_pid" 2>/dev/null || :; wait "$postgres_pid" 2>/dev/null || :; fi; rm -rf "$postgres_dir"' EXIT

if ! $postgres_as "$(command -v initdb)" -D "$postgres_dir/data" -U "$PGUSER" -A trust --no-sync >"$postgres_dir.log" 2>&1; then
  cat "$postgres_dir.log" >&2
  rm -f "$postgres_dir.log"
  exit 1
fi

# If a port is taken, Postgres ends, and the next one gets a try.
PGPORT=$((20000 + $$ % 10000))
for postgres_try in 1 2 3 4 5 6 7 8 9 10; do
  $postgres_as "$(command -v postgres)" -D "$postgres_dir/data" -p "$PGPORT" -F \
    -c listen_addresses=127.0.0.1 -c unix_socket_directories= >"$postgres_dir.log" 2>&1 &
  postgres_pid=$!
  while kill -0 "$postgres_pid" 2>/dev/null; do
    if grep -q '^ready' "$postgres_dir/data/postmaster.pid" 2>/dev/null; then break 2; fi
    sleep 0.1
  done
  wait "$postgres_pid" || true
  postgres_pid=
  PGPORT=$((PGPORT + 1))
done
if [ -z "$postgres_pid" ]; then
  cat "$postgres_dir.log" >&2
  rm -f "$postgres_dir.log"
  exit 1
fi
rm -f "$postgres_dir.log"
export PGPORT
if [ "$PGDATABASE" != postgres ]; then
  createdb --maintenance-db=postgres "$PGDATABASE"
fi
