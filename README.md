# api-gateway

API gateway en Go: enruta por prefijo hacia los servicios registrados, que publican su OpenAPI y se dan de alta solos. Diseño y alcance en `docs/` (`02-spec.md`, `03-arquitectura.md`).

## Levantar en local

Requisitos: Docker con Compose v2.

```sh
cp .env.example .env
# Completá en .env: POSTGRES_PASSWORD, ADMIN_TOKEN, REGISTER_TOKEN y JWT_SECRET
#   openssl rand -hex 16   # POSTGRES_PASSWORD
#   openssl rand -hex 32   # cada token y el secreto (tienen que ser distintos)
docker compose up --build
```

Levanta PostgreSQL, Redis, el gateway y `echo`, un servicio de ejemplo que se registra solo con `REGISTER_TOKEN`:

| Puerto | Qué |
|---|---|
| `8080` | Tráfico público |
| `127.0.0.1:9090` | Administración (solo desde esta máquina) |

```sh
curl localhost:8080/echo/hello                 # responde echo
curl localhost:9090/readyz                     # 200 cuando la tabla de rutas está cargada
```

Con `docker compose --profile multi up --build` se suma una segunda instancia, `gateway-2`, en `8081` y `127.0.0.1:9092`, sobre la misma base: un cambio hecho en una llega a la otra en menos de 5 s.

Si falta o es inválida una variable, el gateway no arranca y el log nombra cuál.

## Registrar un servicio que corre en tu máquina

Dentro del contenedor, `localhost` es el propio gateway. Para un servicio que corre fuera de Docker, usá `host.docker.internal` en `upstream_url` (el compose lo resuelve también en Linux):

```sh
curl -X POST localhost:9090/gateway/register \
  -H "Authorization: Bearer $REGISTER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"name":"orders","upstream_url":"http://host.docker.internal:3000","public_prefix":"/orders"}'
```

El gateway descarga `http://host.docker.internal:3000/openapi.json` y crea una ruta por operación.

## Desarrollo

| Qué | Comando |
|---|---|
| Tests | `go test -race ./...` |
| Integración (Docker) | `go test -race -tags integration ./...` |
| Punta a punta (levanta el compose con las dos instancias; usa los puertos 8080, 8081, 9090 y 9092) | `go test -tags e2e ./test/e2e/...` |
| Lint y formato | `golangci-lint run ./...` |
| Imagen (< 20 MB) | `make build` |
