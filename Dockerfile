# syntax=docker/dockerfile:1
FROM golang:1.27.5@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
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
