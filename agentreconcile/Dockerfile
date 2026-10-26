# syntax=docker/dockerfile:1
# Pin tags here; pin digests as well when publishing release images.
ARG GO_IMAGE=golang:1.27.3-bookworm
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12:nonroot

FROM ${GO_IMAGE} AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -buildid=" -o /out/agentreconcile ./cmd/agentreconcile

FROM ${RUNTIME_IMAGE}
COPY --from=build /out/agentreconcile /agentreconcile
USER nonroot:nonroot
ENTRYPOINT ["/agentreconcile"]
CMD ["help"]
