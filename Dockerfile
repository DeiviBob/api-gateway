# syntax=docker/dockerfile:1
FROM golang:1.27.3@sha256:f24164268fc1e741bbdc0066dbadcf1c8426c5a8489f0729c02c3905a53032fd AS build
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
