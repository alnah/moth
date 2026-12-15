#!/bin/sh
set -eu

# Chromium binds the DevTools endpoint to loopback. The egress sidecar reaches
# the browser through the internal network, so expose a second listener bound
# to the container interface and forward it to Chromium's loopback endpoint.
chromium "$@" &
chrome_pid=$!

container_ip="$(hostname -i 2>/dev/null | awk '{print $1}')"
if [ -z "$container_ip" ]; then
  container_ip="$(hostname -I 2>/dev/null | awk '{print $1}')"
fi
if [ -z "$container_ip" ]; then
  echo "skixx-browser: container IP is unavailable" >&2
  kill "$chrome_pid" 2>/dev/null || true
  wait "$chrome_pid" 2>/dev/null || true
  exit 1
fi

socat "TCP-LISTEN:9222,bind=${container_ip},fork,reuseaddr" TCP:127.0.0.1:9222 &
socat_pid=$!

cleanup() {
  kill "$socat_pid" "$chrome_pid" 2>/dev/null || true
  wait "$socat_pid" "$chrome_pid" 2>/dev/null || true
}
trap cleanup INT TERM EXIT

wait "$chrome_pid"
