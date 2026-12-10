# Egress proxy sidecar for Moth browser containers.
#
# Runtime invariants are applied by internal/browser/ContainerLauncher:
#   --read-only --pids-limit 128 --cap-drop ALL
#   --security-opt no-new-privileges --security-opt seccomp=<embedded profile>
#   --network <moth-internal> --network <moth-external>
#   --publish 127.0.0.1::8080
#   --publish 127.0.0.1::9223 (CDP relay)
#
# No runtime socket, no privileged mode, no host network.
FROM golang:1.27 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/moth ./cmd/moth

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/moth /usr/local/bin/moth
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/moth", "egress-proxy"]
