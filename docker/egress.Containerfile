# Egress proxy sidecar for Skixx browser containers.
#
# Runtime invariants are applied by internal/browser/ContainerLauncher:
#   --read-only --pids-limit 128 --cap-drop ALL
#   --security-opt no-new-privileges --security-opt seccomp=<embedded profile>
#   --network <skixx-internal> --network <skixx-external>
#   --publish 127.0.0.1::8080
#   --publish 127.0.0.1::9223 (CDP relay)
#
# No runtime socket, no privileged mode, no host network.
FROM golang:1.27 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/skixx ./cmd/skixx

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/skixx /usr/local/bin/skixx
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/skixx", "egress-proxy"]
