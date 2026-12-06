#!/bin/bash
# Runs the acceptance tests against a new PBS in Docker, removed afterwards.
#
#   testacc/run.sh [go test arguments]     e.g. testacc/run.sh -run TestAccPruneJob ./internal/...
#
# Without arguments it runs all tests. The server has a datastore "fixture" with a backup in
# the namespace "backups". To run the tests against another PBS instead, give it the same,
# set PBS_ENDPOINT, PBS_API_TOKEN and PBS_FINGERPRINT and run TF_ACC=1 go test yourself.
set -euo pipefail

cd "$(dirname "$0")/.."
image=terraform-provider-pbs-testacc

docker build -q -t "$image" testacc >/dev/null
# PBS names its first certificate after the hostname plus the DNS search domain, and fails
# to start when that is longer than 64 characters, as on some CI runners: use no search domain.
container=$(docker run -d --init --tmpfs /run --dns-search=. -p 127.0.0.1::8007 "$image")
# On failure, show the server's log before removing the container.
cleanup() {
    status=$?
    if [ "$status" -ne 0 ]; then
        echo "--- log of the PBS container" >&2
        docker logs "$container" >&2 || true
    fi
    docker rm -f "$container" >/dev/null
}
trap cleanup EXIT

port=$(docker port "$container" 8007/tcp | head -n1 | sed 's/.*://')
endpoint="https://127.0.0.1:$port"
for _ in $(seq 100); do
    curl -sko /dev/null "$endpoint/" && break
    sleep 0.2
done
if ! curl -sko /dev/null "$endpoint/"; then
    echo "PBS didn't answer at $endpoint (container: $(docker inspect -f '{{.State.Status}}' "$container"))" >&2
    exit 1
fi

# The conformance test reads the API schema of the PBS version that the tests run against.
apidoc=/usr/share/doc/proxmox-backup/html/api-viewer/apidoc.js
if ! docker exec "$container" cat "$apidoc" | cmp -s - internal/conformance/testdata/apidoc.js; then
    echo "internal/conformance/testdata/apidoc.js isn't the test server's API schema: run make apidoc" >&2
    exit 1
fi

# A token with full rights, created on the fresh server. generate-token prints
# "Result: {...}".
token=$(docker exec "$container" proxmox-backup-manager user generate-token root@pam testacc |
    sed 's/^Result: //' | jq -r '.tokenid + ":" + .value')
docker exec "$container" proxmox-backup-manager acl update / Admin --auth-id root@pam!testacc
fingerprint=$(docker exec "$container" proxmox-backup-manager cert info |
    sed -n 's/^Fingerprint (sha256): //p')

# The datastore "fixture" with a backup in the namespace "backups", for the tests that check
# that backups stay.
docker exec "$container" proxmox-backup-manager datastore create fixture /datastore/fixture >/dev/null
if ! out=$(docker exec -e PBS_REPOSITORY='root@pam!testacc@localhost:fixture' -e PBS_PASSWORD="${token#*:}" \
    -e PBS_FINGERPRINT="$fingerprint" "$container" sh -ec '
        proxmox-backup-client namespace create backups
        proxmox-backup-client backup default.pxar:/etc/default --ns backups' 2>&1); then
    echo "$out" >&2
    exit 1
fi

# The packages share the server, so they run one at a time (-p 1): PBS holds the
# datastores' lock while it creates a datastore, and other writes wait only 10 seconds.
[ $# -gt 0 ] || set -- ./...
PBS_ENDPOINT=$endpoint PBS_API_TOKEN=$token PBS_FINGERPRINT=$fingerprint TF_ACC=1 \
    go test -count=1 -p 1 "$@"
