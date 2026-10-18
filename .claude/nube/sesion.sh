#!/bin/bash
# Hook SessionStart: solo hace algo en las sesiones de la nube.
[ "$CLAUDE_CODE_REMOTE" = "true" ] || exit 0
cd "$CLAUDE_PROJECT_DIR" || exit 0

if ! docker info >/dev/null 2>&1; then
  (nohup dockerd >/tmp/dockerd.log 2>&1 &)
  for _ in $(seq 1 30); do docker info >/dev/null 2>&1 && break; sleep 1; done
fi
go mod download >/dev/null 2>&1 || true

docker_estado=$(docker info >/dev/null 2>&1 && echo "Docker corriendo" || echo "Docker NO arrancó (ver /tmp/dockerd.log)")
lint_estado=$(command -v golangci-lint >/dev/null && echo "golangci-lint instalado" || echo "golangci-lint NO instalado (falta el setup script del entorno)")
echo "Sesión en la nube: $docker_estado; $lint_estado; Go $(go env GOVERSION 2>/dev/null). Ver la sección \"Claude Code en la nube\" de CLAUDE.md."
exit 0
