# A Proxmox Backup Server for the acceptance tests. The daemons run without systemd. The
# client makes the backup that the tests check stays (run.sh).
FROM debian:trixie-slim@sha256:8aa5a7bf5a1955bddbe7d74fcdd0b91ab30e74362a8b73af672b0481b35b44a0

# The exact PBS version the tests run against.
ARG PBS_VERSION=4.2.15-1
# SHA-256 of proxmox-archive-keyring-trixie.gpg, as published by Proxmox.
ARG KEYRING_SHA256=136673be77aba35dcce385b28737689ad64fd785a797e57897589aed08db6e45

# The slim image leaves out /usr/share/doc. Keep PBS's API schema, which the conformance
# test compares with internal/conformance/testdata/apidoc.js.
RUN echo 'path-include /usr/share/doc/proxmox-backup/html/api-viewer/apidoc.js' \
    > /etc/dpkg/dpkg.cfg.d/pbs-apidoc

RUN set -eux; \
    apt-get update; \
    apt-get install -y --no-install-recommends ca-certificates curl; \
    curl -fsSL -o /usr/share/keyrings/proxmox-archive-keyring.gpg \
        https://enterprise.proxmox.com/debian/proxmox-archive-keyring-trixie.gpg; \
    echo "$KEYRING_SHA256  /usr/share/keyrings/proxmox-archive-keyring.gpg" | sha256sum -c -; \
    printf '%s\n' 'Types: deb' 'URIs: http://download.proxmox.com/debian/pbs' 'Suites: trixie' \
        'Components: pbs-no-subscription' 'Signed-By: /usr/share/keyrings/proxmox-archive-keyring.gpg' \
        > /etc/apt/sources.list.d/pbs.sources; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        "proxmox-backup-server=$PBS_VERSION" "proxmox-backup-client=$PBS_VERSION"; \
    rm -rf /var/lib/apt/lists/*

# Datastores in the tests go under /datastore.
RUN install -d -o backup -g backup /datastore

COPY entrypoint.sh /usr/local/bin/pbs-entrypoint
EXPOSE 8007
ENTRYPOINT ["/usr/local/bin/pbs-entrypoint"]
