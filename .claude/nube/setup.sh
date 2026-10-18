#!/bin/bash
# Setup script del entorno de Claude Code en la nube para api-gateway.
# Se pega en claude.ai/code → selector de entorno → editar → "Setup script".
# Corre como root antes de cada sesión nueva; el resultado queda en caché
# unos 7 días si termina en menos de ~5 minutos. Nada acá puede cortar la sesión.

export GOTOOLCHAIN=go1.27.2   # la versión de go.mod; la imagen trae otra
export GOBIN=/usr/local/bin

go version || true

# Herramientas de lint y seguridad, en las versiones del CI
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 || true &
go install golang.org/x/vuln/cmd/govulncheck@v1.9.0 || true &

# Imágenes que usan compose.yaml, testcontainers y el Dockerfile
(
  docker info >/dev/null 2>&1 || (dockerd >/var/log/dockerd.log 2>&1 &)
  for _ in $(seq 1 30); do docker info >/dev/null 2>&1 && break; sleep 1; done
  for img in postgres:18-alpine redis:8-alpine postgres:18 golang:1.27.2; do
    docker pull -q "$img" || true
  done
) &

wait
exit 0
