#!/bin/bash
# Runs the two PBS daemons as their systemd units do, without systemd. The container stops
# when either of them exits.
set -euo pipefail

daemons=/usr/lib/x86_64-linux-gnu/proxmox-backup

# PBS keeps shared memory here and requires it to be on tmpfs: run the container with
# --tmpfs /run.
install -d -o backup -g backup -m 0755 /run/proxmox-backup

"$daemons/proxmox-backup-api" &

# The proxy forwards to the API daemon, which listens on 127.0.0.1:82.
for _ in $(seq 100); do
    curl -so /dev/null http://127.0.0.1:82/ && break
    sleep 0.1
done

setpriv --reuid=backup --regid=backup --init-groups "$daemons/proxmox-backup-proxy" &

wait -n
