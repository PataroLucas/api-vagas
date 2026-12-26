#!/usr/bin/env bash
# A single disposable database with a random loopback port. No host mounts.
set -euo pipefail
cd "$(dirname "$0")/.."
export POSTGRES_PASSWORD="$(openssl rand -hex 24)"
container=$(docker run --rm -d --tmpfs /var/lib/postgresql/data -p 127.0.0.1::5432 \
  -e POSTGRES_USER=app -e POSTGRES_DB=vagas_test -e POSTGRES_PASSWORD postgres:17-alpine)
trap 'docker stop -t 3 "$container" >/dev/null' EXIT
for _ in {1..40}; do
  if docker exec "$container" pg_isready -h 127.0.0.1 -U app -d vagas_test >/dev/null; then break; fi
  sleep 1
done
docker exec "$container" pg_isready -h 127.0.0.1 -U app -d vagas_test
binding=$(docker port "$container" 5432/tcp)
[[ "$binding" =~ ^127\.0\.0\.1:([0-9]+)$ ]] || exit 1
PGPASSWORD="$POSTGRES_PASSWORD" VAGAS_TEST_PG_PORT="${BASH_REMATCH[1]}" \
  go test -count=1 -v -run '^TestPostgresSnapshot$' ./syncer
