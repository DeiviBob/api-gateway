# api-gateway

API gateway en Go: enruta por prefijo hacia los servicios registrados, que publican su OpenAPI y se dan de alta solos. En el camino aplica auth (JWT o API key), rate limit, reintentos, circuit breaker, CORS y métricas. Versión actual: 1.0.0 (`CHANGELOG.md`). Diseño y alcance en `docs/` (ver [Documentación](#documentación)).

## Requisitos

| Para | Necesitás |
|---|---|
| Levantarlo en local | Docker con Compose v2 |
| Desarrollar y correr los tests | Go 1.27.4, Docker (los tests de integración usan contenedores), `golangci-lint` v2 y `make` |
| Producción | Kubernetes ≥ 1.30, PostgreSQL 18 y Redis 8 administrados (ver [Desplegar en Kubernetes](#desplegar-en-kubernetes)) |

## Levantar en local

Requisitos: Docker con Compose v2.

```sh
cp .env.example .env
# Completá en .env: POSTGRES_PASSWORD, ADMIN_TOKEN, ADMIN_READONLY_TOKEN, REGISTER_TOKEN y JWT_SECRET
#   openssl rand -hex 16   # POSTGRES_PASSWORD
#   openssl rand -hex 32   # cada token y el secreto (tienen que ser distintos)
docker compose up --build
```

Levanta PostgreSQL, Redis, el gateway, Prometheus y `echo`, un servicio de ejemplo que se registra solo con `REGISTER_TOKEN`:

| Puerto | Qué |
|---|---|
| `8080` | Tráfico público |
| `127.0.0.1:9090` | Administración (solo desde esta máquina) |
| `127.0.0.1:9091` | Prometheus: raspa `/metrics` con `ADMIN_READONLY_TOKEN` cada 15 s y muestra las alertas |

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

`REGISTER_TOKEN` es uno solo para todos los servicios, así que con él un re-registro no puede cambiar el `upstream_url`, `public_prefix`, `health_path`, `health_fail_threshold`, `cb_max_failures` ni `cb_cooldown_seconds` de un servicio (mandarlos con el mismo valor u omitirlos está bien), no reactiva uno desactivado por un admin y no comparte con otro servicio un prefijo que antes no compartía: cada caso da 403. Con `ADMIN_TOKEN` no hay límites. Si cambiás esos campos en un servicio, registralo una vez con `ADMIN_TOKEN`. `cb_cooldown_seconds` admite hasta 3600.

Por eso, un canary entre dos servicios lo abre un admin: registrá la v2 la primera vez con `ADMIN_TOKEN` (con `"initial_weight":0` no recibe tráfico hasta que le subas el peso con `PATCH /gateway/routes/<id>/weight`). Desde ahí, la v2 se re-registra sola con `REGISTER_TOKEN` en cada arranque.

## Autenticación

Cada ruta declara su `auth_type` (`x-gateway-auth` en el OpenAPI; si falta, `jwt`):

| `auth_type` | Credencial |
|---|---|
| `jwt` | `Authorization: Bearer <token>` firmado con `JWT_SECRET` (HS256) o con las claves de `JWT_JWKS_URL` (RS256/ES256) |
| `apikey` | `X-API-Key: <clave>` o `?api_key=<clave>` (el parámetro no llega al servicio) |
| `none` | Ninguna |

Las API keys se emiten por la administración; la clave en claro se muestra una sola vez:

```sh
curl -X POST localhost:9090/gateway/apikeys -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"name":"partner-acme","scopes":["read:orders"]}'          # 201 {id, key, warning}
curl -X POST localhost:9090/gateway/apikeys/<id>/rotate -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"grace_seconds":3600}'                                    # clave nueva; la vieja vence en 1 h
curl -X DELETE localhost:9090/gateway/apikeys/<id> -H "Authorization: Bearer $ADMIN_TOKEN"
```

### Rutas ambiguas (409)

Dos rutas con distinta auth (`auth_type` o `auth_scopes`) y algún método en común no pueden coincidir con el mismo path salvo que una esté contenida en la otra (`/users/me` en `/users/{id}`, `/r/{id}.pdf` en `/r/{id}`, `/x/{id}/orders` en `/x/{id}`): ahí gana la contenida. Si no, el alta, la edición o el `register` responden 409 `route is ambiguous with "<patrón>" of service "<nombre>"` y no cambia nada. Ejemplos: `/r/{id}` (`jwt`) y `/r/{a}.{b}` (`none`), que toman los mismos paths, o `/users/me` (`none`) y `/users/{id}/orders` (`jwt`), que se cruzan en `/users/me/orders`. Para corregirlo, igualá la auth de las dos rutas, separá sus métodos o cambiá un patrón para que contenga al otro. El texto entre dos `{…}` acepta cualquier cosa: `/r/{a}.{b}` no exige el punto.

`HEAD` cuenta como `GET`: los servicios corren el handler de GET para un HEAD, así que `/r/{id}` `jwt` `[GET]` y `/r/{id}` `none` `[HEAD]` dan 409.

### Override de método o de URL (400)

El puerto público responde 400 `method override not allowed` ante `X-HTTP-Method-Override`, `X-HTTP-Method` o `X-Method-Override` (con cualquier valor) y ante `_method` en la query de un POST: la auth y la ruta se deciden por el método enviado, y un override cambiaría el que corre el servicio. El `_method` del body de un formulario no se inspecciona: **los servicios detrás del gateway tienen que tener el override de método desactivado** (`Rack::MethodOverride`, el `_method` de Laravel, `http_method_override` de Symfony).

También responde 400 `url override not allowed` ante `X-Original-URL` o `X-Rewrite-URL` (con cualquier valor, también con `_` o en minúsculas): algunos frameworks enrutan por esos headers en vez de por el path, y la auth se decidió por el path enviado. Un balanceador delante del gateway que los agregue (IIS/ARR) tiene que dejar de mandarlos.

`CORS_ORIGINS` define los orígenes permitidos (`*` = cualquiera, sin credenciales) y `MAX_BODY_BYTES` el tamaño máximo del body.

## Headers de reenvío y `TRUSTED_PROXIES`

El upstream recibe del gateway `X-Forwarded-For`, `X-Forwarded-Host`, `X-Forwarded-Proto`, `X-Real-IP` (la IP del cliente, la misma que cuenta el rate limit) y, si la ruta quita el `public_prefix`, `X-Forwarded-Prefix`. Lo que el cliente mande de eso se descarta, en cualquier grafía (también con `_`), junto con `X-Forwarded-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP`.

La excepción son los proxies de `TRUSTED_PROXIES` (CIDR separados por coma): de ellos se conserva la cadena de `X-Forwarded-For` (con su IP agregada), `X-Forwarded-Proto` si vale `http` o `https`, y `X-Forwarded-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP` con su nombre canónico. `X-Real-IP` y `X-Forwarded-Prefix` los fija siempre el gateway.

**En Kubernetes, poné en `TRUSTED_PROXIES` el CIDR del Ingress o del balanceador** que está delante del gateway. Si no, la IP de la conexión es la del Ingress para todos los clientes: el rate limit por IP los cuenta como uno solo y los upstreams ven a todos con la misma IP. Lo mismo vale para cualquier proxy delante del gateway.

## Resiliencia y métricas

| Mecanismo | Se configura en | Comportamiento |
|---|---|---|
| Rate limit | `rate_limit_rpm` de la ruta y de la API key (0 = sin límite) | Ventana deslizante de 1 min en Redis, compartida entre instancias; 429 con `Retry-After` y headers `X-RateLimit-*`. Con Redis caído, deja pasar |
| Reintentos | `retry_count`, `timeout_ms` de la ruta; `REQUEST_DEADLINE_MS` | Ante red, timeout o 502/503/504, con 50/100/200 ms de espera y otra instancia; bodies > 1 MB o chunked tienen un solo intento, igual que los probes del breaker. `timeout_ms` es lo que tiene el servicio para aceptar la conexión y para mandar los headers de respuesta, contado desde que terminó de recibir el body (como `ResponseHeaderTimeout`): no cubre un cliente lento ni la lectura de la respuesta. `REQUEST_DEADLINE_MS` cuenta desde que llega la request, con la lectura del body: 504 si vence esperando al servicio, 408 si vence esperando el body del cliente |
| Circuit breaker | `cb_max_failures`, `cb_cooldown_seconds` del servicio | Abierto → 503 `service unavailable` al instante, sin leer el body ni llamar al servicio. Pasado el cooldown, una sola request a la vez (cualquiera, con o sin body) prueba el servicio: < 500 cierra, 5xx, error de conexión o timeout de headers reabre. Solo cuenta como falla lo que es culpa del servicio: un plazo que vence mientras el cliente manda el body o antes de llamar al servicio no cuenta, y uno que vence esperando los headers cuenta solo si un intento anterior de esa request ya falló (C-12). Un cliente que manda el body muy lento puede ocupar la prueba hasta `REQUEST_DEADLINE_MS` (S-40): bajalo o poné rate limit en esas rutas si hace falta. Tabla completa en `docs/02-spec.md` (HU-14) |
| Balanceo y salud | `upstream_urls` de la ruta; `health_path`, `health_fail_threshold` del servicio | Round-robin entre instancias sanas; el poller chequea cada 30 s, saca instancias y desactiva (y reactiva) servicios caídos |
| WebSocket | — | `Upgrade: websocket` pasa por todo el pipeline; `curl` no lo habla, probalo con `websocat ws://localhost:8080/echo/ws` |

Las métricas están en `GET localhost:9090/metrics` con el token de admin o de lectura. Las 10 alertas (`deploy/prometheus/alerts.yml`) se ven en `localhost:9091/alerts`; `make rules` las valida y las prueba con `promtool`.

Trazas: con `OTEL_EXPORTER_OTLP_ENDPOINT` (por ejemplo `http://otel-collector:4318`) el gateway manda spans por OTLP/HTTP a `<endpoint>/v1/traces`, con la tasa de `OTEL_TRACES_SAMPLER_ARG`; si la request trae `traceparent`, se respeta su decisión. Vacío = sin trazas. El `trace_id` aparece en la línea `request` del log y el servicio recibe `traceparent`.

## Auditoría

Toda escritura de administración queda en `audit_log`, también las que no se aplican: las rechazadas o fallidas con 4xx quedan como `denied` (401 como `anonymous`; 403, 400, 404, 409 y 413 con el rol del token) y las de 5xx como `error`. Un `target` de más de 128 caracteres se guarda recortado, con `…` al final, y los caracteres de control o bytes que no son UTF-8 válido, como `�`. Se consulta con el token de admin o de lectura, de la más reciente a la más vieja:

```sh
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  'localhost:9090/gateway/audit?target=orders&from=2026-10-18T00:00:00Z&limit=50'   # {items, next_cursor}
```

Filtros: `actor`, `action`, `target`, `from` y `to` (RFC 3339, inclusivos). `limit` vale 100 por defecto y como máximo 1000; para la página siguiente se pasa `cursor=<next_cursor>` hasta que llegue `null`.

## Desarrollo

| Qué | Comando |
|---|---|
| Tests | `go test -race ./...` |
| Integración (Docker) | `go test -race -tags integration ./...` |
| Punta a punta (levanta el compose con las dos instancias; usa los puertos 8080, 8081, 9090 y 9092) | `go test -tags e2e ./test/e2e/...` |
| Lint y formato | `golangci-lint run ./...` |
| Imagen (< 20 MB) | `make build` |
| Reglas de alerta (`promtool` en Docker) | `make rules` |

## Desplegar en Kubernetes

`deploy/k8s/` trae una base de Kustomize: Namespace, ConfigMap, Deployment (2 réplicas, `RollingUpdate`, probes en `/healthz` y `/readyz`, `preStop` de 5 s), Services (público y de administración, los dos `ClusterIP`), PodDisruptionBudget, NetworkPolicy e Ingress de ejemplo. El Secret se crea a mano: `deploy/k8s/secret.example.yaml` lista sus claves y el comando. Las migraciones corren solas al arrancar, una instancia a la vez.

```sh
docker build -t ghcr.io/<owner>/api-gateway:1.0.0 . && docker push ghcr.io/<owner>/api-gateway:1.0.0
kubectl apply -k deploy/k8s            # después de crear el Secret y ajustar el ConfigMap
kubectl -n api-gateway rollout status deploy/api-gateway
kubectl -n api-gateway rollout undo deploy/api-gateway   # volver a la versión anterior
```

Antes de publicar, revisá la lista de `docs/06-entrega.md` (§3 y §4). En particular:
- `TRUSTED_PROXIES` con el CIDR del Ingress;
- sin `HTTP_PROXY`/`HTTPS_PROXY` en el pod, o con los upstreams en `NO_PROXY`;
- el 9090 solo para administración y monitoreo;
- las alertas de operación.

## Estructura

| Carpeta | Qué hay |
|---|---|
| `cmd/gateway` | `main`: arranca la app; con `-healthcheck`, el chequeo de salud del contenedor |
| `internal/app` | Arranque y apagado: orden de dependencias, servidores, señales |
| `internal/gateway` | Camino caliente: pipeline, proxy, reintentos, breaker, WebSocket (no importa la base ni `catalog`: depguard, arquitectura §3) |
| `internal/routing` | Tabla de rutas inmutable y recarga entre instancias |
| `internal/auth`, `internal/apikeys` | JWT, JWKS, API keys y el registro de proveedores |
| `internal/ratelimit`, `internal/resilience`, `internal/health` | Rate limit en Redis, breaker, expulsión pasiva, presupuesto de reintentos, health poller |
| `internal/admin`, `internal/catalog`, `internal/audit` | API de administración (9090), servicios y rutas en Postgres, auditoría |
| `internal/config`, `internal/obs` | Variables de entorno y constantes; logs, métricas y trazas |
| `internal/platform` | Postgres (pgx y goose), Redis y helpers HTTP |
| `examples/echo` | Servicio de ejemplo que se registra solo |
| `test/e2e` | Tests de punta a punta contra el compose |
| `deploy/prometheus`, `deploy/k8s` | Prometheus con las 10 alertas; manifiestos de Kubernetes |

## Documentación

| Documento | Qué tiene |
|---|---|
| `docs/02-spec.md` | Historias, criterios de aceptación y reglas de negocio |
| `docs/03-arquitectura.md` | Stack, componentes, datos, decisiones y despliegue |
| `docs/04-tareas.md` | Plan de tareas y correcciones |
| `docs/05-verificacion.md` | Última verificación (APTO para la 1.0.0) |
| `docs/06-entrega.md` | Entrega 1.0.0: despliegue, operación, problemas conocidos y próximos pasos |
| `docs/cambios.md` | Registro de cambios de requisitos |
| `CHANGELOG.md` | Qué trae cada versión |
