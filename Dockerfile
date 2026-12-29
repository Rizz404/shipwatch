# Keep the Go version equal to go-version in .github/workflows/ci.yaml, which compiles the released binary.
FROM docker.io/library/golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/shipwatch .

# CI replaces this stage with the binary compiled on the runner.
FROM scratch AS binaries
COPY --from=build /out/shipwatch /

FROM docker.io/library/alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
COPY --from=binaries /shipwatch /usr/local/bin/shipwatch
# After the application file, so a new build also refreshes a stale cached upgrade (ADR-008).
RUN apk upgrade --no-cache \
    && apk add --no-cache ca-certificates tzdata \
    && addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir /data && chown app:app /data
ENV SHIPWATCH_ADDR=:8080 SHIPWATCH_DATA_DIR=/data SHIPWATCH_STATUS_FILE=/status/status.json GOMEMLIMIT=100MiB
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 CMD wget -q -T 3 -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["shipwatch"]
CMD ["serve"]
