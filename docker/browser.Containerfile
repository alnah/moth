# Browser image for Moth profile containers.
#
# Runtime invariants are applied by internal/browser/ContainerLauncher:
#   --read-only --pids-limit 512 --cap-drop ALL
#   --security-opt no-new-privileges --security-opt seccomp=<embedded profile>
#   --tmpfs /tmp:rw,size=64m --tmpfs /dev/shm:rw,size=1g
#   --network <moth-internal>
#   CDP is reached by the egress sidecar over the internal network
#
# Do not add --privileged, --network host, runtime socket mounts, or --no-sandbox.
FROM debian:bookworm-slim

RUN apt-get update \
    && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        ca-certificates \
        chromium \
        fonts-liberation \
        libasound2 \
        libatk-bridge2.0-0 \
        libatk1.0-0 \
        libcups2 \
        libdrm2 \
        libgbm1 \
        libgtk-3-0 \
        libnss3 \
        libx11-xcb1 \
        libxcomposite1 \
        libxdamage1 \
        libxrandr2 \
        socat \
        xdg-utils \
    && rm -rf /var/lib/apt/lists/*

RUN groupadd --gid 1000 moth \
    && useradd --uid 1000 --gid 1000 --create-home --home-dir /home/moth moth \
    && mkdir -p /home/moth/chrome-data /home/moth/downloads \
    && chown -R 1000:1000 /home/moth

COPY docker/browser-entrypoint.sh /usr/local/bin/moth-browser
RUN chmod 0755 /usr/local/bin/moth-browser

USER 1000:1000
WORKDIR /home/moth

ENTRYPOINT ["/usr/local/bin/moth-browser"]
CMD ["--headless=new", "--remote-debugging-address=0.0.0.0", "--remote-debugging-port=9222", "--user-data-dir=/home/moth/chrome-data", "--no-first-run"]
