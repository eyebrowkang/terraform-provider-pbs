#!/bin/bash
# Runs the acceptance tests against a new PBS in Docker, removed afterwards.
#
#   testacc/run.sh [go test arguments]     e.g. testacc/run.sh -run TestAccPruneJob ./internal/...
#
# Without arguments it runs all tests. To run them against another PBS instead, set
# PBS_ENDPOINT, PBS_API_TOKEN and PBS_FINGERPRINT and run TF_ACC=1 go test yourself.
set -euo pipefail

cd "$(dirname "$0")/.."
image=terraform-provider-pbs-testacc

docker build -q -t "$image" testacc >/dev/null
# PBS names its first certificate after the hostname plus the DNS search domain, and fails
# to start when that is longer than 64 characters, as on some CI runners: use no search domain.
container=$(docker run -d --rm --init --tmpfs /run --dns-search=. -p 127.0.0.1::8007 "$image")
trap 'docker stop -t 3 "$container" >/dev/null' EXIT

# The conformance test reads the API schema of the PBS version that the tests run against.
apidoc=/usr/share/doc/proxmox-backup/html/api-viewer/apidoc.js
if ! docker exec "$container" cat "$apidoc" | cmp -s - internal/conformance/testdata/apidoc.js; then
    echo "internal/conformance/testdata/apidoc.js isn't the test server's API schema: run make apidoc" >&2
    exit 1
fi

port=$(docker port "$container" 8007/tcp | head -n1 | sed 's/.*://')
endpoint="https://127.0.0.1:$port"
for _ in $(seq 100); do
    curl -sko /dev/null "$endpoint/" && break
    sleep 0.2
done

# A token with full rights, created on the fresh server. generate-token prints
# "Result: {...}".
token=$(docker exec "$container" proxmox-backup-manager user generate-token root@pam testacc |
    sed 's/^Result: //' | jq -r '.tokenid + ":" + .value')
docker exec "$container" proxmox-backup-manager acl update / Admin --auth-id root@pam!testacc
fingerprint=$(docker exec "$container" proxmox-backup-manager cert info |
    sed -n 's/^Fingerprint (sha256): //p')

[ $# -gt 0 ] || set -- ./...
PBS_ENDPOINT=$endpoint PBS_API_TOKEN=$token PBS_FINGERPRINT=$fingerprint TF_ACC=1 \
    go test -count=1 "$@"
