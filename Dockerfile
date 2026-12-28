# Go cross-compiles, so every platform is built natively without emulation.
FROM --platform=$BUILDPLATFORM golang:1.26.12-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS source
ARG GO_BUILD_PARALLELISM=2
ENV GOMAXPROCS=${GO_BUILD_PARALLELISM}
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
FROM source AS build
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out/installers && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/rorid ./cmd/rorid && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/restorecheck ./cmd/restorecheck && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/rori-device ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-linux-amd64 ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-linux-arm64 ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-darwin-amd64 ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-darwin-arm64 ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-windows-amd64.exe ./cmd/rori-device && \
    CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/installers/rori-device-windows-arm64.exe ./cmd/rori-device
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS runtime-base

# Mock provider is available only through the explicit integration-test target.
FROM source AS mock-build
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -p=${GO_BUILD_PARALLELISM} -trimpath -o /out/mockopenai ./cmd/mockopenai
FROM runtime-base AS integration-test
COPY --from=mock-build /out/mockopenai /app/mockopenai
ENTRYPOINT ["/app/mockopenai"]

# Last/default target is the production runtime and has no mock executable.
FROM runtime-base AS production
COPY --from=build /out/rorid /app/rorid
COPY --from=build /out/restorecheck /app/restorecheck
COPY --from=build /out/rori-device /app/rori-device
COPY --from=build /out/installers /app/installers
COPY LICENSE NOTICE THIRD_PARTY_LICENSES.txt /licenses/
ENTRYPOINT ["/app/rorid"]
