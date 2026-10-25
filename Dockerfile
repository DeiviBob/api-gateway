# syntax=docker/dockerfile:1
FROM golang:1.27.3@sha256:f20d83a83e18dbd2a4714b8ffd4b30b287b6243962dd75608e86abcc63ba4efc AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# The compose builds examples/echo from this same file.
ARG CMD=./cmd/gateway
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/gateway ${CMD}

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/gateway /gateway
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/gateway"]
