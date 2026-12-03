#!/usr/bin/env bash
set -euo pipefail

# Own disposable PostgreSQL server; never use DATABASE_URL or an existing volume.
qa_container="mascake-integration-${RANDOM}-$$"
qa_image="${TEST_POSTGRES_IMAGE:-postgres:16-alpine}"
cleanup() { docker rm -f "$qa_container" >/dev/null 2>&1 || true; }
trap cleanup EXIT

docker run --rm -d --name "$qa_container" \
  -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=mascake_qa \
  -p 127.0.0.1::5432 "$qa_image" >/dev/null

qa_ready=false
for qa_attempt in {1..30}; do
  if docker exec "$qa_container" pg_isready -U postgres -d mascake_qa >/dev/null 2>&1; then
    qa_ready=true
    break
  fi
  sleep 1
done
if [[ "$qa_ready" != true ]]; then
  docker logs "$qa_container"
  exit 1
fi

qa_address="$(docker port "$qa_container" 5432/tcp)"
qa_port="${qa_address##*:}"
export TEST_DATABASE_URL="postgres://postgres@127.0.0.1:${qa_port}/mascake_qa?sslmode=disable"
go test -race -tags=integration ./... "$@"
