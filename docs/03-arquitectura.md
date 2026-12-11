# Arquitectura — API Gateway

> Estado: APROBADO | Versión: 2.3 | Fecha: 2026-10-20
> Basada en: 02-spec.md v2.3 · Fuente: `docs/fuente/especificacion-api-gateway.md`

## 1. Resumen de la solución

Un solo binario Go 1.27 con dos servidores `net/http`: el público (8080) aplica el pipeline y reenvía con `httputil.ReverseProxy`, y el de administración (9090) escribe en PostgreSQL. El camino caliente solo lee una **tabla de rutas inmutable** en memoria (`atomic.Pointer`) y Redis (rate limit, caché de API keys, salud). Cada escritura sube una versión global en la base y avisa por `LISTEN/NOTIFY`; todas las instancias recargan. Se entrega como imagen `scratch` < 20 MB con un compose local; el destino de producción es Kubernetes.

## 2. Stack

Versiones confirmadas el 2026-10-17; se fijan con exactitud en `go.mod` en la Fase 0.

| Capa | Tecnología y versión | Por qué |
|---|---|---|
| Lenguaje | Go 1.27 | Decidido en el relevamiento. La stdlib cubre HTTP/1.1 y h2c (`http.Protocols`), proxy, `slog`, `uuid` y `testing/synctest`. |
| Servidor y proxy | `net/http`, `net/http/httputil.ReverseProxy` | Ya resuelve hop-by-hop, upgrade a WebSocket, trailers y `TE: trailers` (gRPC) y flush. Sin framework (D-08). |
| Router de administración | `http.ServeMux` con patrones de método | 18 endpoints fijos; la stdlib alcanza. |
| Base de datos | PostgreSQL 18 · `jackc/pgx/v5` (pgxpool) con SQL a mano | Fuente de verdad (relevamiento). Unas 25 consultas, sin generador (D-03). |
| Migraciones | `pressly/goose/v3` con `embed.FS` y lock de sesión de Postgres | Subida y bajada en un archivo, embebidas, un lock (advisory) entre instancias (D-07). |
| Almacén compartido | Redis 8 · `redis/go-redis/v9` | Contadores, caché y salud (RN-05). Cliente oficial (D-04). |
| JWT | `golang-jwt/jwt/v5` + caché JWKS propia | Fija el algoritmo, tolerancia, `exp` obligatorio y reloj inyectable (D-13). |
| Logs | `log/slog` (JSON a stdout) | Stdlib. |
| Métricas | `prometheus/client_golang` | Estándar de Prometheus; colectores del runtime y del proceso. |
| Trazas | OpenTelemetry Go SDK + exportador OTLP/HTTP propio (codificación JSON) | OTLP por HTTP; `otlptracehttp` arrastra gRPC y protobuf y deja la imagen en 29 MB (D-21). |
| `.env` | `joho/godotenv` | `Load` no pisa las variables reales (CA-27.5). |
| Deseables | `getkin/kin-openapi` (HU-40), `andybalholm/brotli` (HU-37) | Solo cuando se implemente cada deseable. |
| Tests | `testing` + `testing/synctest`, `testcontainers-go`, `alicebob/miniredis/v2`, `google/go-cmp` | Ver §13 (D-14, D-18). |
| Lint y formato | golangci-lint v2.15 + gofumpt + goimports | D-19. |
| Contenedor | Build multi-stage → `FROM scratch` + certificados CA | Imagen < 20 MB (RNF-05). |
| Local | Docker Compose: Postgres, Redis, Prometheus v3, gateway ×1–2, servicio `echo` de ejemplo | HU-33. |
| Hosting | Kubernetes administrado como destino. En esta versión solo se entregan el compose y la imagen. | D-17. |
| Autenticación | Propia del gateway (JWT, API key, tokens de administración) | La spec la define. No hay proveedor externo. |

## 3. Estilo de arquitectura

- **Estilo:** monolito modular organizado por funcionalidades, en un proceso con dos servidores (D-01). Hay paquetes de dominio bajo `internal/`, un paquete `gateway` para el camino caliente y `app` para el arranque.
- **Reglas de dependencia:**

| Paquete | Puede importar | No puede importar |
|---|---|---|
| `platform/*` (db, redisx, httpx) | stdlib, librerías | ningún paquete de funcionalidad |
| Dominio: `catalog`, `apikeys`, `audit`, `routing`, `auth`, `ratelimit`, `resilience`, `health`, `obs`, `config` | `platform/*` y otros de dominio, sin ciclos (`routing` → `catalog`; `auth` → `routing`, `apikeys`; `health` → `catalog`) | `gateway`, `admin`, `app` |
| `gateway` (camino caliente) | `routing`, `auth`, `ratelimit`, `resilience`, `health`, `obs`, `config` (constantes), `platform/httpx`, `platform/redisx` | `platform/db` y `catalog` **directo**: la regla `depguard` del linter lo hace cumplir (RNF-01); los `_test` quedan fuera de la regla para armar tablas con `catalog.Route` |
| `admin` | `catalog`, `apikeys`, `audit`, `routing` (lectura), `obs`, `platform/httpx` | `gateway` |
| `app`, `cmd/gateway` | todo (solo arma las piezas) | — |

- Las interfaces se declaran en el paquete que las consume. Hay pocas: `auth.Provider` (es parte del contrato de la spec), el reloj y la recarga (`func(ctx) error`) que se pasa a `admin` y a `health`.

## 4. Componentes

```mermaid
flowchart LR
  C[Clientes / LB] -->|8080 HTTP/1.1 · h2c| PUB
  subgraph Proceso gateway
    PUB[gateway: pipeline + proxy] --> TBL[(routing.Table<br/>atomic.Pointer)]
    PUB --> RES[resilience<br/>breaker · expulsión · presupuesto]
    PUB --> HS[health snapshot local]
    ADM[admin :9090] --> CAT[catalog]
    ADM --> AK[apikeys]
    ADM --> AUD[audit]
    POL[health poller] --> CAT
    REL[routing.Reloader] --> TBL
  end
  PUB -->|rate limit · caché API keys · caché respuestas| R[(Redis)]
  PUB -->|miss de API key| PG[(PostgreSQL)]
  PUB --> UP[Upstreams]
  CAT -->|tx + pg_notify| PG
  AK --> PG
  AUD --> PG
  PG -.->|LISTEN gateway_config / gateway_health| REL
  POL -->|lock · estado por instancia| R
  POL -->|GET health_path| UP
  HS -.->|HGETALL tras aviso| R
  P[Prometheus] -->|/metrics con token| ADM
  PUB -.->|OTLP| OT[Colector OTLP]
```

| Componente | Responsabilidad | HU |
|---|---|---|
| `gateway` | Pipeline público (logging, CORS, SizeLimit, RouteMatch, IPFilter, Auth, RateLimit, validación, Filters) y Proxy (balanceo, reintentos, plazo, breaker, WebSocket, gRPC, caché, compresión, TLS a upstreams) | 03–07, 11, 13, 28, 36–41 |
| `routing` | Tabla inmutable, normalización del path, búsqueda, canary y peso, recarga por aviso y cada 30 s | 01, 02, 25, 34, 35 |
| `catalog` | Servicios y rutas: persistencia, validación, `register`, descubrimiento OpenAPI y sincronización, versión global + aviso | 16–20 |
| `apikeys` | Generación, hash, rotación, revocación, búsqueda con caché Redis y fallback a la base, `last_used_at` en lote | 09, 21, 22 |
| `auth` | Contrato `Provider`, registro de tipos, JWT (secreto/JWKS), API key, scopes | 08–10 |
| `ratelimit` | Ventana deslizante exacta en Redis (script Lua), falla abierta | 12 |
| `resilience` | Breaker por servicio, expulsión pasiva por instancia, presupuesto de reintentos (todo local, RN-04) | 03, 13, 14 |
| `health` | Poller con lock en Redis, estado por instancia en Redis, activa/desactiva servicios, snapshot local para el balanceo | 03, 15 |
| `admin` | Servidor 9090, roles, límite de body, auditoría de escrituras, `/healthz`, `/readyz`, `/metrics` | 18–24, 29, 32 |
| `audit` | Escritura (en la transacción del cambio) y consulta paginada por cursor | 23 |
| `obs` | Configuración de `slog`, registro de métricas, trazas OTel | 28, 29, 31 |
| `config` | Lectura y validación de variables de entorno, `.env` | 27 |
| `app` | Orden de arranque, apagado ordenado, conexión de piezas | 26 |
| `deploy/prometheus` | Configuración de raspado, 10 reglas de alerta y sus tests | 30 |

### 4.1 Camino caliente (una request)

1. `logging` crea el `request_id`, el span raíz y un writer que conserva `Hijacker`, `Flusher` y `Unwrap`.
2. CORS, después el límite de tamaño (`http.MaxBytesReader`) y el tope de path: más de 8 192 bytes en el path crudo → 414 antes de normalizar (CA-07.4). El servidor público usa `MaxHeaderBytes` de 64 KiB (431, CA-07.5); las dos constantes van con `PublicReadTimeout` en `config` (S-38, C-08). Después del 414 y antes de normalizar, un header de override de método (`X-HTTP-Method-Override`, `X-HTTP-Method`, `X-Method-Override`, en minúsculas y con `_` → `-`, como `isIdentityHeader`) o un `POST` con `_method` en la query → 400 `method override not allowed` (CA-07.6, D-25, C-09).
3. Normalización (RN-25), después `table.Lookup(method, host, path)`. La tabla está ordenada por largo de prefijo y se recorre en forma lineal. Cada ruta precalcula su prefijo estático y la forma de su patrón (los `{…}` sin nombre, con el texto antes y después de ellos, sin la `/` final; C-07); `Lookup` compara el resto del patrón por segmentos sin asignar memoria, elige el patrón más específico entre los de prefijo más largo y recién ahí filtra por método y sortea por peso entre las rutas de esa misma forma (RN-01, RN-02, C-05). Un segmento con `{…}` guarda el literal anterior a la primera `{` y el posterior a la última `}`, y se compara con `HasPrefix` + `HasSuffix` y largo mínimo, sin asignar memoria. El orden de la tabla agrega, entre dos `{…}`, más caracteres literales antes de la primera `{` y después de la última `}` primero (el texto del medio no cuenta; C-08); el desempate final por forma es en orden de bytes (S-37). Con 1 000 rutas son microsegundos; se optimiza solo si el benchmark de RNF-01 falla (D-09). Desde C-08, la prioridad ya no decide la auth entre rutas ambiguas: `catalog` no deja guardarlas (RN-29, D-24). `routing` usa los segmentos de `catalog.Segments`, los mismos que compara RN-29, y su orden pone siempre la ruta contenida antes que la que la contiene.
4. Auth → RateLimit (un `EVALSHA` con las 1–2 claves) → Filters.
5. Proxy: `ReverseProxy` con `Rewrite` (path, `X-Forwarded-*`, `traceparent`, `X-Request-ID`; quita `Expect`, porque el servidor del gateway ya le contesta el 100 al cliente y la espera del 100 del upstream caería dentro de `timeout_ms`, B-43) y un `Transport` propio que, antes de tocar el body, pide permiso al breaker (D-26) y, en cada intento, elige la instancia (round-robin sobre las sanas según health ∧ no expulsada) y aplica timeout, backoff, presupuesto y plazo total. `ModifyResponse` descarta `Access-Control-*`. `ErrorHandler` traduce a 502, 503 o 504.

### 4.2 Camino frío (una escritura)

`admin` → `catalog` abre una transacción. Dentro de ella hace el cambio, el `UPDATE config_state SET version = version + 1`, inserta la fila de auditoría y llama a `pg_notify('gateway_config', <versión>)`. Después del commit, `Reloader.Reload()` corre **antes de responder** (CA-25.2). Las otras instancias reciben el aviso y recargan. Una recarga nunca reemplaza la tabla por una de versión menor o igual.

## 5. Estructura de carpetas

```text
api-gateway/
├── cmd/gateway/main.go            # punto de entrada; flag -healthcheck para el compose
├── internal/
│   ├── app/                       # arranque, orden, apagado (HU-26)
│   ├── config/                    # variables de entorno (HU-27)
│   ├── platform/
│   │   ├── db/                    # pool, helper de transacción, goose, listener NOTIFY
│   │   │   └── migrations/        # 00001_init.sql, 00002_…sql (embebidas)
│   │   ├── redisx/                # cliente y timeouts por operación
│   │   └── httpx/                 # error en texto/gRPC, IP del cliente, request id, JSON
│   ├── catalog/                   # servicios, rutas, register, discovery (HU-16..20)
│   ├── routing/                   # tabla, lookup, normalize, reloader (HU-01,02,25,34,35)
│   ├── apikeys/                   # HU-21, 22 y búsqueda cacheada
│   ├── auth/                      # provider.go, jwt.go, jwks.go, apikey.go (HU-08..10)
│   ├── ratelimit/                 # sliding_window.lua + limiter (HU-12)
│   ├── resilience/                # breaker.go, ejector.go, budget.go
│   ├── health/                    # poller y snapshot (HU-15)
│   ├── gateway/                   # pipeline + proxy (un archivo por etapa)
│   ├── admin/                     # servidor 9090, handlers, roles, auditoría
│   ├── audit/                     # HU-23
│   └── obs/                       # logs, métricas, trazas
├── examples/echo/                 # upstream de ejemplo: openapi.json, /health, WS; se auto-registra
├── deploy/prometheus/             # prometheus.yml, alerts.yml, alerts_test.yml
├── test/e2e/                      # tests con build tag e2e contra el compose
├── compose.yaml                   # perfil "multi" agrega gateway-2
├── Dockerfile
├── Makefile
├── .golangci.yml
├── .env.example
└── README.md
```

Los tests unitarios van junto al código (`*_test.go`). Los de integración llevan el build tag `integration`.

## 6. Modelo de datos

PostgreSQL 18. Todos los ids son `uuid DEFAULT gen_random_uuid()` y las fechas son `timestamptz` (UTC). La migración `00001_init` crea las tablas del núcleo. Cada deseable agrega sus columnas en su propia migración (marcadas abajo con *HU-xx*).

### services
| Campo | Tipo | Reglas |
|---|---|---|
| id | uuid | PK |
| name | text | NOT NULL, UNIQUE |
| version | text | NOT NULL DEFAULT '' (RN-17) |
| upstream_url | text | NOT NULL; esquema http/https (validado en la app) |
| public_prefix | text | NULL; empieza con `/`, sin `/` final |
| health_path | text | NOT NULL DEFAULT '/health' |
| is_active | boolean | NOT NULL DEFAULT true |
| deactivated_by | text | NULL; CHECK IN ('manual','health'); NULL si está activo |
| api_version | text | NOT NULL DEFAULT 'v1' |
| cb_max_failures | int | NOT NULL DEFAULT 5, CHECK ≥ 0 |
| cb_cooldown_seconds | int | NOT NULL DEFAULT 30, CHECK ≥ 0 |
| health_fail_threshold | int | NOT NULL DEFAULT 3, CHECK ≥ 0 |
| initial_weight | int | NOT NULL DEFAULT 100, CHECK 0–100 |
| registered_at | timestamptz | NOT NULL DEFAULT now() |
| validate_requests | boolean | *HU-40* DEFAULT false |
| tls_profile | text | *HU-38* NULL; nombre de un perfil en `TLS_PROFILES_DIR` |
| http2 | boolean | *HU-41* DEFAULT false |

### routes
| Campo | Tipo | Reglas |
|---|---|---|
| id | uuid | PK; estable entre re-registros |
| service_id | uuid | NOT NULL, FK → services ON DELETE CASCADE, índice |
| source | text | NOT NULL, CHECK IN ('openapi','manual') |
| path_pattern | text | NOT NULL |
| upstream_url | text | NOT NULL (= `upstream_urls[1]`) |
| upstream_urls | text[] | NOT NULL, no vacía |
| allowed_methods | text[] | NOT NULL DEFAULT '{}'; guardado **en mayúsculas, sin repetidos y ordenado** |
| strip_prefix | boolean | NOT NULL DEFAULT true |
| auth_type | text | NOT NULL DEFAULT 'jwt'; sin CHECK (es extensible): se valida contra el registro de proveedores |
| auth_scopes | text[] | NOT NULL DEFAULT '{}' |
| rate_limit_rpm | int | NOT NULL DEFAULT 0, CHECK ≥ 0 |
| timeout_ms | int | NOT NULL DEFAULT 5000 (≤ 0 ⇒ 5 s en el proxy) |
| retry_count | int | NOT NULL DEFAULT 2, CHECK ≥ 0 |
| filters | jsonb | NOT NULL DEFAULT '[]' — `[{name, args}]` |
| weight | int | NOT NULL DEFAULT 100, CHECK 0–100 |
| pinned_fields | text[] | NOT NULL DEFAULT '{}' |
| created_at | timestamptz | NOT NULL DEFAULT now() (desempate CA-02.3) |
| updated_at | timestamptz | NOT NULL DEFAULT now() |
| host | text | *HU-35* NULL; minúsculas, sin puerto ni `*` |
| canary_match | jsonb | *HU-34* NULL — `{type, name, value}` |
| ip_allow / ip_deny | cidr[] | *HU-39* NOT NULL DEFAULT '{}' |
| cache_enabled | boolean | *HU-36* DEFAULT false |
| request_schema | jsonb | *HU-40* NULL; schema de la operación con `$ref` internos resueltos |

Índices: `UNIQUE (service_id, path_pattern, allowed_methods)` (hace cumplir el 409 de CA-18.3, porque los métodos se guardan normalizados) y `(service_id)`.

### api_keys
| Campo | Tipo | Reglas |
|---|---|---|
| id | uuid | PK |
| key_hash | char(64) | NOT NULL, UNIQUE (SHA-256 hex) |
| service_id | uuid | NULL, FK → services ON DELETE CASCADE |
| name | text | NOT NULL |
| scopes | text[] | NOT NULL DEFAULT '{}' |
| rate_limit_rpm | int | NOT NULL DEFAULT 0, CHECK ≥ 0 |
| is_active | boolean | NOT NULL DEFAULT true |
| expires_at | timestamptz | NULL |
| rotated_from | uuid | NULL, FK → api_keys ON DELETE SET NULL |
| created_at | timestamptz | NOT NULL DEFAULT now(); índice DESC |
| last_used_at | timestamptz | NULL |

### audit_log
| Campo | Tipo | Reglas |
|---|---|---|
| id | uuid | PK |
| at | timestamptz | NOT NULL DEFAULT now() |
| actor | text | NOT NULL — `admin`, `readonly`, `register`, `health-poller`, `anonymous` (RN-06) |
| action | text | NOT NULL — p. ej. `route.update_weight` (lista en §7.3) |
| target | text | NOT NULL DEFAULT '' |
| before / after | jsonb | NULL; sin secretos |
| result | text | NOT NULL, CHECK IN ('ok','denied','error') |
| request_id | text | NOT NULL |

Índices: `(at DESC, id DESC)` para el cursor y `(target)`. No tiene FK, así que sobrevive al borrado de un servicio (CA-23.5). Ningún código ejecuta `DELETE` sobre esta tabla.

### config_state
| Campo | Tipo | Reglas |
|---|---|---|
| id | smallint | PK, CHECK (id = 1): una sola fila |
| version | bigint | NOT NULL; sube en 1 en cada escritura de configuración (D-06) |

### Redis (efímero, reconstruible)
| Clave | Tipo | TTL | Uso |
|---|---|---|---|
| `rl:r:{route_id}:{client}` | ZSET (score = ms, member = `ms-request_id`) | 60 s | Límite por ruta y cliente (`user_id` o IP) |
| `rl:k:{apikey_id}` | ZSET | 60 s | Límite del consumidor |
| `apikey:{hash}` | string JSON (incluye "no existe") | 60 s | Caché de API keys (CA-09.3) |
| `health:instances` | HASH `url → {fails, healthy, checked_at}` | — | Salud por instancia (CA-03.6) |
| `lock:health-poller` | string (token) | 45 s, se renueva en cada ciclo | Un solo poller (CA-15.5) |
| `cache:{route_id}:{sha256(path?query+Vary)}` | string (status, headers, body) | `max-age` | *HU-36* |

### Concurrencia
- **Registro y edición de rutas:** `SELECT … FOR UPDATE` sobre la fila del servicio dentro de la transacción. Dos `register` o un `register` y un `PATCH` del mismo servicio se ejecutan uno después del otro. El `UPSERT` de `register` usa `ON CONFLICT (name)`.
- **Versión:** el `UPDATE config_state` toma el lock de la fila y ordena todas las escrituras. Las recargas pasan por un mutex y descartan snapshots viejos.
- **Rate limit:** un script Lua atómico por request (lo leen y lo escriben todas las instancias).
- **Migraciones:** advisory lock de goose (CA-26.4).

## 7. Contratos (API o interfaces)

### 7.1 API de administración (puerto 9090)

Las respuestas de error son texto plano (RN-21). Errores comunes: 401 (CA-24.1), 403 por rol, 413, 400 `invalid request body`, 500 `internal error` o `table rebuild failed`. En el puerto público, un body del cliente que se corta da 400 `invalid request body` y uno que se estanca da 408 `request timeout`; ninguno cuenta como fallo del upstream (B-27). Los bodies completos y los textos exactos están en la spec (HU indicada).

| Método | Ruta | Entrada | Salida | Errores propios | HU |
|---|---|---|---|---|---|
| POST | `/gateway/register` | `name`, `upstream_url` + opcionales de CA-16.3 | 201 `{status, routes}` | 400 campos; 403 por los límites de `register` (RN-28); 409 `route conflicts with service "<nombre>"` (RN-27); 409 `route is ambiguous with "<patrón>" of service "<nombre>"` (RN-29); 502 `registration failed: …` | 16, 17 |
| GET | `/gateway/routes` | — | 200 `[ruta]` (desde la tabla en memoria) | — | 18 |
| POST | `/gateway/routes` | `service_name`, `path_pattern` + campos de ruta | 201 ruta | 400 campo; 409 `route already exists`; 409 `route conflicts with service "<nombre>"` (RN-27); 409 `route is ambiguous with "<patrón>" of service "<nombre>"` (RN-29); 404 `service "<nombre>" not found` | 18 |
| PATCH | `/gateway/routes/{id}` | subconjunto de campos | 200 ruta | 400 `field "<campo>" is not editable`; 404; 409 | 18 |
| DELETE | `/gateway/routes/{id}` | — | 200 `{status:"deleted"}` | 404 | 18 |
| PATCH | `/gateway/routes/{id}/weight` | `{weight}` | 200 `{status, weight}` | 400 rango; 404 | 19 |
| PATCH | `/gateway/routes/{id}/rate-limit` | `{rate_limit_rpm}` | 200 `{status, rate_limit_rpm}` | 400; 404 | 19 |
| PUT | `/gateway/routes/{id}/upstreams` | `{upstream_urls}` | 200 `{status, upstream_urls}` | 400 vacía o esquema; 404 | 19 |
| DELETE | `/gateway/services/{name}` | — | 200 `{status:"deregistered"}` | 404 `service "<name>" not found` | 20 |
| POST | `/gateway/services/{name}/deactivate` | — | 200 `{status:"deactivated"}` | 404 | 20 |
| POST | `/gateway/apikeys` | `name`, `service_id?`, `scopes?`, `rate_limit_rpm?`, `expires_at?` | 201 `{id, key, warning}` | 400 | 21 |
| GET | `/gateway/apikeys` | — | 200 `[apikey sin key ni hash]` (por `created_at` DESC) | — | 21 |
| DELETE | `/gateway/apikeys/{id}` | — | 200 `{status:"revoked"}` | 404 `api key not found` | 21 |
| POST | `/gateway/apikeys/{id}/rotate` | `{grace_seconds?}` | 201 `{id, key, warning}` | 404 | 22 |
| GET | `/gateway/audit` | `actor, action, target, from, to, limit, cursor` | 200 `{items, next_cursor}` | 400 fechas o `limit` | 23 |
| GET | `/metrics` | token (cualquier rol excepto `register`) | texto Prometheus | — | 29 |
| GET | `/healthz` | sin token | 200 vacío | — | 32 |
| GET | `/readyz` | sin token | 200 | 503 `routes not loaded` · `database unavailable` · `shutting down` | 32 |

- **Cursor de auditoría:** `base64url(at_unix_nanos:id)` sobre el índice `(at DESC, id DESC)`.
- **PATCH:** se decodifica primero en `map[string]json.RawMessage` para detectar qué campos llegaron y cuáles no son editables. Después se aplica sobre la ruta cargada.
- **Ids:** un id con formato inválido devuelve 404 (`uuid.Parse` de la stdlib).

### 7.2 Interfaces internas

```go
// auth — contrato de proveedor (HU-10, fuente §5.1)
type Identity struct {
    UserID    string   // sub o "apikey:<name>"
    Scopes    []string
    APIKeyID  string   // vacío si no es API key
    KeyRPM    int      // límite del consumidor
}
type Provider interface {
    Authenticate(r *http.Request, rt *routing.Route) (Identity, error) // error → 401 con su motivo
}
func (reg *Registry) Register(authType string, p Provider)

// routing
func (t *Table) Lookup(method, host, path string) (*Route, bool) // path ya normalizado
func (rl *Reloader) Reload(ctx context.Context) error             // reconstruye y reemplaza de forma atómica
func (rl *Reloader) Current() *Table

// ratelimit — un solo viaje a Redis para ambos límites
type Limit struct{ Key string; RPM int }
func (l *Limiter) Allow(ctx context.Context, now time.Time, reqID string, limits ...Limit) (Decision, error)

// resilience (local, sin Redis)
func (b *Breakers) Allow(serviceID string, p BreakerParams) (probe bool, done func(Outcome), err error) // Success, Failure, Abandoned; tabla de HU-14 (C-10)
func (e *Ejector) Report(instance string, ok bool); func (e *Ejector) Ejected(instance string) bool
func (bu *Budgets) Request(serviceID string); func (bu *Budgets) TryRetry(serviceID string) bool
```

### 7.3 Acciones de auditoría
`service.register`, `service.delete`, `service.deactivate`, `service.health_deactivate`, `service.health_activate`, `route.create`, `route.update`, `route.delete`, `route.update_weight`, `route.update_rate_limit`, `route.replace_upstreams`, `apikey.create`, `apikey.revoke`, `apikey.rotate`. Una escritura rechazada (401/403/400) se registra con la acción del endpoint al que se llamó.

### 7.4 Notificaciones Postgres
| Canal | Payload | Quién publica | Efecto |
|---|---|---|---|
| `gateway_config` | versión nueva | toda escritura de `catalog` (dentro de la tx) | Recarga si la versión es mayor que la cargada |
| `gateway_health` | — | poller, después de escribir `health:instances` | `HGETALL` y reemplazo del snapshot de salud |

El listener usa una conexión dedicada del pool. Al reconectar, recarga ambas cosas.

## 8. Integraciones externas

| Necesidad | Proveedor | Cómo se usa | Decisión |
|---|---|---|---|
| Identidad de usuarios (JWT) | El IdP que exponga `JWT_JWKS_URL`, o un secreto HMAC compartido | Descarga del JWKS con timeout de 5 s, caché de 10 min, refresco forzado ante `kid` desconocido como máximo una vez por minuto; si el refresco falla, se siguen usando las claves anteriores | D-13 |
| Métricas | Prometheus (compose: v3, UI en 9091) | Raspa `/metrics` cada 15 s con el token de lectura (secreto de compose → `credentials_file`) | — |
| Trazas | Cualquier colector OTLP/HTTP | `OTEL_EXPORTER_OTLP_ENDPOINT`; vacío = no se generan trazas | D-21 |
| OpenAPI de los servicios | Los propios servicios | `GET <upstream_url>/openapi.json`, timeout de 10 s, body ≤ `MAX_BODY_BYTES` | — |
| Pagos, notificaciones, archivos, búsqueda, IA | — | No aplica | — |

## 9. Seguridad y datos personales

- **Administración:** el token se compara con `subtle.ConstantTimeCompare` contra cada token configurado, sin cortar al primero que coincide (CA-24.6). Los roles se resuelven en un middleware según RN-13. Un rol sin variable configurada no existe. El puerto 9090 solo se publica en `127.0.0.1` en el compose y en Kubernetes queda como `ClusterIP` con NetworkPolicy.
- **JWT:** el método se fija con `WithValidMethods` (`HS256`, o `RS256`+`ES256` si hay JWKS) y se rechaza `none`. Además: `WithExpirationRequired`, `WithLeeway(60s)`, `WithIssuer` y `WithAudience`: con JWKS siempre (`config` garantiza que existen, CA-27.9); con HMAC, solo si están configurados.
- **API keys:** 32 bytes de `crypto/rand`, y en la base solo queda SHA-256 hex (alcanza por la entropía de 256 bits; no hace falta un hash lento). La clave en claro se muestra una vez. `?api_key=` se quita de la query antes de reenviar y nunca se loguea.
- **Entradas:** path normalizado y `%2F`/`%2E`, `;`/`\` crudos, `%5C` y `%00` → 400 antes de enrutar (RN-25, C-03); el upstream recibe los demás reservados codificados tal como llegaron (B-16). Bodies limitados con `MaxBytesReader` en ambos puertos. JSON validado campo por campo en `catalog` y `apikeys`. URLs solo `http`/`https`. CIDR con `netip.ParsePrefix`. `host` sin `*`.
- **Suplantación:** se borran `X-User-ID` y `X-User-Scopes` del cliente (RN-09). `X-Forwarded-For` y `-Proto` solo se toman en cuenta si la conexión viene de `TRUSTED_PROXIES`, y las grafías con `_` de los headers de reenvío del cliente se borran (B-48). `setForwarded` borra, en cualquier grafía, `X-Real-IP`, `X-Forwarded-Prefix` y, desde un peer no confiable, también la cadena de `X-Forwarded-For` y los `X-Forwarded-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP`; después fija `X-Forwarded-For`, `X-Real-IP` (con `httpx.ClientIP`, la misma IP del rate limit) y `X-Forwarded-Prefix` (el `public_prefix` quitado por `strip_prefix`) (C-13, CA-04.5, CA-04.8).
- **Smuggling:** el servidor de Go rechaza requests con CL/TE ambiguos y el proxy quita los headers hop-by-hop.
- **Prefijos entre servicios (RN-27, C-04):** `catalog` rechaza con `ErrConflict` (409) una ruta cuyo prefijo estático queda anidado con el de otro servicio (también cuando el más corto termina dentro de un segmento con `{` y es prefijo textual del otro; la `/` final no cuenta; C-07), en `Register` y en el alta y edición de rutas, con un solo chequeo compartido dentro de la transacción y después del `UPDATE config_state` (S-35). Riesgo aceptado: otro servicio con el mismo prefijo exacto entra al reparto por peso con su `initial_weight`; el rol `register` es de confianza, como en el SSRF.
- **Ambigüedad entre patrones (RN-29, C-08):** `catalog/pattern.go` suma `contains(a, b)` y `overlaps(a, b)` sobre los segmentos ya parseados (literal, o `{…}` con texto anterior y posterior), sin regex. Un chequeo `checkAmbiguity`, junto a `checkPrefixConflicts` (misma transacción, después de `bumpVersion`), compara las rutas del servicio que se escribe contra las de todos los servicios y devuelve `ErrConflict` (409) si dos ambiguas, o con la misma forma, comparten algún método y difieren en `auth_type` o `auth_scopes`. Corre en POST y PATCH de rutas y en `Register`; DELETE no puede crear ambigüedad. El discovery identifica cada operación por forma y métodos (CA-17.7, CA-17.9) y rechaza con 502 dos operaciones de la misma forma con métodos en común (CA-17.5). `path_pattern`, `public_prefix` y `health_path` con `//`, `.` o `..` dan 400 (502 en el discovery).
- **Límites del rol `register` (RN-28, C-06):** el token `register` es uno solo para todos los servicios, así que no se confía en él para tocar lo ajeno. `catalog.Register` recibe si el actor es `admin`; si no, en la misma transacción y antes del chequeo de RN-27: rechaza un `upstream_url` distinto del guardado, no reactiva un `deactivated_by = manual` y compara los pares (servicio, prefijo) con los que el servicio se superpone (las superposiciones que acepta RN-27) antes y después: uno nuevo da 403; y si se envía `public_prefix`, `health_path`, `health_fail_threshold`, `cb_max_failures` o `cb_cooldown_seconds` distinto del guardado, 403 `forbidden: <campo> change needs admin` (C-07). Cada caso es un `catalog.ErrForbidden` con su texto, que admin responde con 403 y audita (D-15).
- **SSRF en `register`:** el gateway hace GET a la `upstream_url` que le mandan. Se acepta porque solo lo pueden llamar los roles `register`/`admin`, y con `register` el `upstream_url` de un servicio existente ya no cambia (RN-28). Queda anotado como riesgo.
- **TLS a upstreams (HU-38):** los perfiles se leen como archivos de `TLS_PROFILES_DIR/<perfil>/{ca.pem,cert.pem,key.pem}`. La clave privada nunca llega a la base, a los logs ni a la auditoría. No existe opción para saltar la verificación.
- **Secretos:** solo en variables de entorno o `.env` (fuera de git). `.env.example` sin valores reales. El linter corre `gosec` y CI corre `govulncheck`.
- **Datos personales:** se guardan `sub` o el nombre del consumidor en logs, trazas y auditoría. La IP no se registra en logs: solo aparece en claves de Redis durante 60 s. Retención: logs 30 días y trazas 7 días (D-20). La auditoría no se borra y su `actor` es un rol, no una persona.

## 10. Configuración y secretos

Todas las variables se validan al arrancar. Si una falta o tiene mal formato, el mensaje nombra la variable y el proceso termina con código distinto de 0.

| Variable | Para qué | Ejemplo (nunca un valor real) |
|---|---|---|
| `POSTGRES_DSN` | Base de datos (obligatoria) | `postgres://gateway:changeme@postgres:5432/gateway?sslmode=disable` |
| `ADMIN_TOKEN` | Rol admin (obligatoria, ≥ 32 caracteres) | `<64 hex aleatorios>` |
| `ADMIN_READONLY_TOKEN` | Rol de lectura (opcional) | `<64 hex aleatorios>` |
| `REGISTER_TOKEN` | Rol de registro (opcional) | `<64 hex aleatorios>` |
| `JWT_SECRET` | HMAC-SHA256 (≥ 32 bytes) | `<secreto aleatorio>` |
| `JWT_JWKS_URL` | JWKS del IdP (si está, gana); solo `https://` (CA-27.8) | `https://idp.example.com/.well-known/jwks.json` |
| `JWT_ISSUER` / `JWT_AUDIENCE` | Claims exigidos: obligatorios con JWKS, opcionales con HMAC (CA-27.9) | `https://idp.example.com/` / `api` |
| `PORT` | Puerto público | `8080` |
| `REDIS_ADDR` / `REDIS_PASS` | Redis | `redis:6379` / `` |
| `CORS_ORIGINS` | Orígenes permitidos, separados por coma (`*` = cualquiera, sin credenciales) | `https://app.example.com` |
| `CORS_ALLOW_HEADERS` | Headers extra de CORS (S-05) | `X-Tenant-Id` |
| `MAX_BODY_BYTES` | Límite de body (ambos puertos) | `10485760` |
| `REQUEST_DEADLINE_MS` | Plazo total por request | `15000` |
| `TRUSTED_PROXIES` | CIDR de los proxies de confianza | `10.0.0.0/8` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | Colector de trazas (vacío = sin trazas) | `http://otel-collector:4318` |
| `OTEL_TRACES_SAMPLER_ARG` | Tasa de muestreo | `0.1` |
| `TLS_PROFILES_DIR` | *HU-38* Directorio de perfiles TLS | `/etc/gateway/tls` |

- Valores fijos de la fuente §10 (puerto de administración 9090, intervalos, TTL, pool de 200/20/90 s) como constantes con nombre en `config`.
- Los tests los reducen con opciones de construcción, no con variables de entorno (S-01).
- En Kubernetes: un Secret para los tokens, `JWT_SECRET` y el DSN, y un ConfigMap para lo demás.

## 11. Errores, logs y monitoreo

- **Respuesta de error:** un solo helper `httpx.Error(w, r, status, msg)`. Escribe texto plano, o, si la request es gRPC, responde HTTP 200 + `grpc-status`/`grpc-message` según RN-22. Siempre conserva `X-Request-ID`. Un 500 nunca muestra el detalle interno: la causa va al log.
- **Panics:** un middleware de recuperación responde 500 y loguea ERROR, pero vuelve a lanzar `http.ErrAbortHandler` (el `ReverseProxy` lo usa a propósito).
- **Dependencias:**
  - Redis: timeout de 50 ms por operación en el camino caliente; si falla, se sigue sin él (RN-03) y sube la métrica.
  - Postgres en el camino caliente (lookup de API key con Redis caído o sin caché): timeout de 1 s (`apikeys.lookupTimeout`, H-64).
  - Postgres en administración: un error → 500 sin cambios.
  - Tabla: si se guardó el cambio pero falló la reconstrucción → 500 `table rebuild failed`; la fila de auditoría pasa a `error` (S-04).
- **Logs:** `slog` JSON a stdout, con nivel mínimo INFO. Una línea `request` por request con los campos de CA-28.1. El path se loguea sin query. Hay eventos de ciclo de vida, poller y administración (CA-28.6).
- **Métricas:**
  - Las 9 de la fuente §11.2, más los colectores Go y de proceso, en un registro propio.
  - `gateway_upstream_healthy` y `gateway_circuit_breaker_state` se calculan al raspar (colector propio sobre tabla + snapshot + estado local) para no dejar series viejas.
  - El pool de Postgres, al raspar (T-87, H-64): `gateway_db_pool_acquired_conns`, `gateway_db_pool_idle_conns`, `gateway_db_pool_max_conns` y `gateway_db_pool_empty_acquires_total`.
- **Trazas:** `ParentBased(TraceIDRatioBased(OTEL_TRACES_SAMPLER_ARG))` con propagador W3C. Spans: raíz, Auth, RateLimit y uno por intento al upstream (instancia y status).
- **Dónde se mira:** local en la UI de Prometheus (9091) con las 10 alertas de `deploy/prometheus/alerts.yml`. En producción, la plataforma de logs y trazas que se elija (30 d / 7 d).

## 12. Convenciones de código

- **Formato:** `gofumpt` + `goimports`, verificados en CI.
- **Linter:** golangci-lint v2 con `govet`, `staticcheck`, `errcheck`, `gosec`, `revive`, `bodyclose`, `errorlint`, `contextcheck`, `noctx` y `depguard`. `depguard` hace cumplir las reglas de §3.
- **Nombres:** código, archivos e identificadores en inglés; mensajes de error HTTP en inglés (RNF-13). Comentarios en inglés y solo para explicar el porqué. Docs y commits en español.
- **Tipado:** Go con tipado estático. No se usa `any` salvo en los bordes de JSON. Tipos con nombre para los enums (`AuthType`, `Source`, `DeactivatedBy`). Los datos externos (env, JSON de administración, OpenAPI, JWKS) se validan al entrar y se convierten a tipos del dominio.
- **Errores:** `fmt.Errorf("…: %w", err)`; `errors.Is`/`As` con errores centinela por paquete. Ningún error se descarta en silencio.
- **Contexto:** `context.Context` como primer parámetro en todo lo que hace I/O.
- **Concurrencia:** las goroutines tienen dueño y se cancelan con el contexto del proceso. Todo el estado compartido pasa por `atomic` o `sync`.
- **Reloj:** los componentes con lógica de tiempo reciben `now func() time.Time` (por defecto `time.Now`). Los bucles con ticker se prueban con `testing/synctest` (D-14).
- **Ponytail:** stdlib primero y una dependencia nueva solo si ahorra mucho código o riesgo. Cada atajo lleva un comentario `ponytail:` y se anota en su tarea.

## 13. Estrategia de pruebas

| Tipo | Qué cubre | Herramienta |
|---|---|---|
| Unitarias | Lookup, normalización, peso (10 000 sorteos con semilla), breaker, expulsión, presupuesto, CORS, filtros, JWT/JWKS (httptest + reloj), config, mapeo gRPC, parseo de OpenAPI, cursor | `go test -race`, `synctest`, `httptest`, miniredis (`FastForward` para los TTL) |
| Integración (`-tags integration`) | Migraciones (subir → bajar → subir con el mismo esquema), repos, `register` y sincronización, API de administración completa con base real, caché de API keys con Redis detenido, rate limit con 2 instancias en el mismo proceso, propagación A→B < 5 s, lock de migraciones y del poller, apagado ordenado, "cero SQL en el camino caliente" (`pgx.QueryTracer` cuenta las consultas) | testcontainers-go (Postgres 18, Redis 8) |
| Punta a punta (`-tags e2e`) | Compose con 2 gateways + `echo`: registro, request 200, WebSocket, h2c/gRPC (deseable), propagación entre contenedores | `docker compose` + `go test` |
| Benchmarks | RNF-01 (1 000 rutas, p99 < 1 ms), CA-25.3 (100 lectores + recarga cada 1 ms) | `testing.B` + test de p99 |
| Alertas | Sintaxis y disparo de las 10 reglas | `promtool check rules` / `promtool test rules` (imagen de Prometheus) |
| Imagen | Tamaño < 20 MB (sin comprimir: `docker export` de un contenedor \| `wc -c`, independiente del store de Docker) y llamada HTTPS a un upstream público | script de CI |

- Cada CA del núcleo tiene al menos un test con su id en el nombre (`TestCA_12_3_…`) para trazar (RNF-11).
- Para los tests de tiempo hay dos herramientas: `now` inyectable para la lógica que compara instantes y `synctest` para tickers y esperas. Ninguna mezcla `synctest` con sockets reales.
- Upstreams falsos con `httptest.Server`; las aserciones con stdlib + `go-cmp`.

## 14. Presupuestos de calidad

| Métrica | Objetivo | Cómo se mide |
|---|---|---|
| Resolución de ruta | p99 < 1 ms con 1 000 rutas y paths de hasta 8 KiB, sin SQL | Benchmark + test p99 + QueryTracer (RNF-01) |
| Propagación de configuración | < 5 s entre instancias; en la misma instancia, la request siguiente | Test de integración con 2 instancias (RNF-02/03) |
| Latencia agregada por el gateway | p99 < 5 ms a 1 000 req/s por instancia (2 vCPU), con rate limit y Redis local | Prueba de carga con k6 contra `echo`. **Supuesto:** cierra la pregunta abierta 3 de la spec; es informativa y no bloquea CI |
| Redis caído | 0 respuestas 5xx causadas por Redis | Test de integración (RNF-04) |
| Imagen | < 20 MB | Chequeo en CI (RNF-05) |
| Apagado | Una request de 10 s termina; corte a los 15 s | Test de integración (RNF-06) |
| Carreras | 0 con `-race` | CI (RNF-09) |
| Accesibilidad / i18n | No aplica: no hay UI. Fechas en UTC ISO 8601 y mensajes en inglés | — |

## 15. Despliegue e infraestructura

- **Entornos:** local (compose) y CI. Producción con Kubernetes como objetivo; los manifiestos y el proveedor se entregan con `/cambio` o en `/entregar` (D-17).
- **Imagen:**
  - `golang:1.27` construye con `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w"`.
  - La imagen final es `FROM scratch` + `ca-certificates.crt` + binario, con `USER 65532`.
  - El flag `-healthcheck` hace GET a `localhost:9090/healthz` para el `healthcheck` del compose.
- **Compose (`compose.yaml`):**
  - `postgres:18-alpine` y `redis:8-alpine` con healthchecks.
  - `prom/prometheus:v3` en `9091:9090`, con el token de lectura como secreto de compose desde el entorno.
  - `gateway` en `8080` y `127.0.0.1:9090`.
  - `echo` se auto-registra con `REGISTER_TOKEN`.
  - El perfil `multi` agrega `gateway-2` (`8081`, `127.0.0.1:9092`).
  - El README explica `host.docker.internal` (CA-33.3).
- **CI (GitHub Actions; se asume repo en GitHub):** en cada push corren lint, `go test -race ./...`, integración (Docker del runner), `promtool`, `govulncheck`, `docker build` y el chequeo de tamaño. La rama principal está protegida con esos checks obligatorios.
- **Arranque:**
  - Orden: config → servidor de administración (solo responde `/healthz`, `/readyz` y `/metrics` hasta tener la tabla) → base (si falla, termina) → migraciones (si fallan, termina) → Redis (si falla, sigue degradado y reconecta en segundo plano) → poller → tabla (si falla, termina) → servidor público (D-16).
- **Apagado:**
  - `readyz` pasa a 503 y `public.Shutdown` corre con 15 s de gracia.
  - Las conexiones WebSocket y gRPC tomadas con hijack se registran y se cierran al vencer el plazo.
  - Después se detienen poller y listener, se hace `admin.Shutdown` y se cierran los pools (RN-19).
- **Kubernetes (para la etapa de entrega):**
  - Deployment con ≥ 2 réplicas y `RollingUpdate`, probes en `/healthz` y `/readyz`, y `terminationGracePeriodSeconds: 25` con `preStop` de 5 s (el balanceador deja de mandar tráfico antes del cierre).
  - Service público vía Ingress o LB; 9090 como `ClusterIP` + NetworkPolicy. h2c hacia el pod llega con gRPC (HU-41, T-57 y T-58): en la v1.0, HTTP/1.1. Manifiestos en `deploy/k8s/` (entrega 1.0.0).
  - En Kubernetes, `TRUSTED_PROXIES` lleva el CIDR del Ingress o del balanceador que está delante del gateway: si no, la IP de la conexión es la del Ingress para todos los clientes, y el rate limit por IP (CA-12.7) y los upstreams (`X-Forwarded-For`, `X-Real-IP`) ven a todos con la misma IP. (C-13).
  - Postgres y Redis administrados.
- **Respaldos:** Postgres administrado con backup diario + PITR de 7 días; restauración probada antes de producción. Redis no se respalda: su contenido es efímero (RN-05).
- **Volver atrás:**
  - Las imágenes llevan tags inmutables; se vuelve atrás con `kubectl rollout undo`.
  - Las migraciones son compatibles hacia atrás (expandir y después contraer), así que la versión anterior funciona con el esquema nuevo. Las bajadas existen, pero no se aplican solas.
- **Costo aproximado de producción:** USD 80–120/mes (2 nodos chicos + Postgres y Redis administrados + LB, por ejemplo en DOKS o GKE Autopilot). Se confirma al elegir el proveedor.

## 16. Decisiones

- **D-01** — Monolito modular por funcionalidades, un binario con dos servidores. Contexto: relevamiento §6. Alternativas: microservicios (proxy y administración separados). Motivo: un equipo, despliegue único, la tabla vive en el mismo proceso que el proxy. Consecuencias: el poller y la administración escalan junto con el proxy; los límites se hacen cumplir con `depguard`.
- **D-02** — Go 1.27 con la stdlib primero (`net/http`, `ReverseProxy`, `slog`, `uuid`, `synctest`, h2c nativo). Contexto: lenguaje decidido. Alternativas: frameworks (chi, echo, fasthttp). Motivo: la stdlib cubre todo y queda menos código. Consecuencias: middlewares propios simples.
- **D-03** — pgx v5 con SQL a mano. Contexto: elegido por el usuario. Alternativa: sqlc. Motivo: pocas consultas, sin paso de generación. Consecuencias: los tests de integración cubren el mapeo de columnas.
- **D-04** — Redis 8 + go-redis v9, un nodo (no cluster). Motivo: el script de rate limit usa varias claves. Consecuencias: con Redis Cluster habría que usar hash tags.
- **D-05** — Propagación por `LISTEN/NOTIFY`, con recarga de respaldo cada 30 s. Contexto: elegido por el usuario. Alternativa: Redis pub/sub. Motivo: el aviso es transaccional (solo sale con el commit) y no depende de Redis. Consecuencias: con Redis caído la propagación sigue < 5 s, lo que **mejora** S-08 (corrección de detalle anotada en la spec).
- **D-06** — `gateway_config_version` = versión global en `config_state`, que sube 1 por cada escritura en la misma transacción. Contexto: contradicción entre CA-25.6 y CA-29.6, resuelta por el usuario. Alternativa: contador por instancia. Motivo: las instancias coinciden cuando están sincronizadas, así que la métrica detecta desincronía. Consecuencias: la recarga de 30 s compara primero la versión y solo reconstruye si cambió. CA-25.6 se reinterpreta: la versión expuesta sube con cada escritura aplicada (corrección de detalle en la spec).
- **D-07** — goose v3 con migraciones embebidas y lock de sesión de Postgres. Alternativa: golang-migrate. Motivo: subida y bajada en un archivo, API de librería simple, lock incluido.
- **D-08** — Proxy sobre `httputil.ReverseProxy` con un `Transport` propio que reintenta. Alternativa: cliente HTTP a mano. Motivo: WebSocket, trailers, hop-by-hop y flush ya resueltos. Consecuencias:
  - Si la ruta tiene reintentos, el body se guarda en memoria y se reenvía con `GetBody`, con el tope de D-23.
  - "Error antes de enviar" se detecta con `httptrace.WroteHeaders`.
  - `timeout_ms` cubre la conexión al upstream y cuenta desde que se terminó de enviar el body (sin body, desde que empieza el intento) hasta los headers de respuesta, como `ResponseHeaderTimeout`, también en gRPC y WebSocket (C-12, D-27). El dial y el handshake TLS del pool terminan juntos, con un solo contexto, en el límite del intento: `timeout_ms` (en HTTP, como mucho lo que queda del plazo; en WebSocket, aunque pase el plazo, RN-26). El intento lo deja en el contexto, porque net/http hace el dial con `context.WithoutCancel` y sin tope el dial de un intento abandonado seguía vivo (B-49, B-51); sin límite en el contexto, el tope es `REQUEST_DEADLINE_MS`. El pool hace su propio handshake TLS (`DialTLSContext`) y, como net/http, negocia HTTP/1.1 para un WebSocket. Los de `DefaultTransport` (30 s y 10 s) cortaban un `timeout_ms` mayor (B-47). Cualquier error antes de tener la conexión es de conexión (B-47), salvo que el plazo de la request ya haya vencido: entonces es del plazo (504, CA-13.6), porque en HTTP el límite de conexión puede vencer en el mismo instante (B-52).
- **D-09** — Tabla inmutable reemplazada con `atomic.Pointer`, búsqueda lineal sobre las rutas ordenadas por largo de prefijo. Alternativa: árbol radix. Motivo: 1 000 rutas en µs; menos código. Consecuencias: se optimiza solo si el benchmark falla.
- **D-10** — Rate limit con ventana deslizante exacta: ZSET por clave + script Lua que cubre ambos límites en un solo viaje, usando la hora del gateway. Motivo: S-15 exige exactitud. Consecuencias: la memoria crece con el rpm (un elemento por request dentro de la ventana).
- **D-11** — Salud por instancia en el hash de Redis `health:instances`. Cada gateway la copia a un snapshot local al recibir `gateway_health` y cada 30 s. Motivo: CA-03.6 sin tocar Redis en cada request. Consecuencias: si Redis cae, se usa el último snapshot (S-09).
- **D-12** — Breaker, expulsión pasiva y presupuesto propios, en memoria. Alternativa: `sony/gobreaker`. Motivo: parámetros que cambian en caliente (CA-14.6), reloj inyectable, regla de cooldown "desde el último fallo". Son unas 150 líneas.
- **D-13** — `golang-jwt/jwt/v5` + caché JWKS propia (parseo RSA/EC con stdlib, `singleflight`). Alternativas: `keyfunc`, `lestrrat-go/jwx`. Motivo: las reglas exactas de CA-08.3 y CA-08.7 se prueban con reloj inyectable.
- **D-14** — Tiempo en tests: `now func() time.Time` inyectable, `testing/synctest` para tickers y esperas, miniredis `FastForward` para los TTL de Redis. Motivo: cumple S-01 sin una interfaz de reloj en todo el código.
- **D-15** — La auditoría de una escritura aceptada se inserta en la misma transacción que el cambio. Toda escritura que termina con status ≥ 400 se inserta aparte desde el middleware: 4xx como `denied` y 5xx como `error`, salvo el 500 `table rebuild failed` (S-04), que ya tiene su fila. `target` se recorta a 128 caracteres con `…` al final, con los controles y el UTF-8 inválido como U+FFFD (B-44, B-45, B-46). Motivo: RN-14, sin escrituras sin auditar.
- **D-16** — El servidor de administración abre antes de cargar la tabla y solo atiende `/healthz`, `/readyz` y `/metrics` hasta tenerla. Contexto: CA-26.1 ("servidores al final") vs CA-25.1 (`/readyz` 503 durante el arranque). Motivo: el orquestador necesita las probes durante las migraciones. El puerto público abre al final.
- **D-17** — Hosting: Kubernetes administrado como objetivo de diseño; en esta versión solo se entregan el compose y la imagen. Contexto: elegido por el usuario. Alternativas: VM con compose, decidir después.
- **D-18** — Tests de integración con testcontainers-go (elegido por el usuario), unitarios con miniredis y aserciones con stdlib + go-cmp.
- **D-19** — golangci-lint v2 + gofumpt (elegido por el usuario).
- **D-20** — Retención de logs 30 días y trazas 7 días (elegido por el usuario); la auditoría es permanente.
- **D-21** — Observabilidad: `slog`, `client_golang`, OTel con exportador OTLP/HTTP (no gRPC) para cuidar el tamaño de la imagen. Consecuencia (T-46): `otlptracehttp` importa igual gRPC y protobuf (+12 MB, imagen de 29 MB), así que el exportador es propio, con OTLP/HTTP en JSON (`obs/otlp.go`, sin reintentos ni gzip).
- **D-23** — El body se guarda en memoria para reintentos solo si mide ≤ 1 MB (constante `retryBodyMaxBytes`).
  - Criterio: un tamaño conocido de `Content-Length` ≤ 1 MB, o una request sin body (`ContentLength == 0` / `http.NoBody`), se guarda y se puede reintentar.
  - Un body > 1 MB, o de tamaño desconocido (chunked, sin `Content-Length`), se reenvía en streaming sin guardarlo, y esa request tiene un solo intento.
  - Si ese único intento falla, se responde 502 `upstream unavailable` (o 504 si se agotó el plazo), igual que al agotar los intentos, y cuenta como fallo para el breaker.
  - Contexto: guardar bodies de hasta `MAX_BODY_BYTES` (10 MB) por request concurrente puede agotar la memoria. Decidido por el usuario.
  - Alternativas: guardar hasta `MAX_BODY_BYTES`; volcar a disco los bodies grandes.
  - Motivo: limita la memoria a concurrencia × 1 MB sin agregar código. Los bodies grandes suelen ser subidas, donde reintentar es caro y poco útil.
  - Consecuencias: la spec lo refleja desde C-01 (CA-13.1, 13.3, 13.4, RN-10). CA-13.9 (1 MB + 1 byte) y CA-13.10 (chunked) verifican que haya un solo intento.
  - Desde C-10, un probe del semiabierto tiene un solo intento y nunca guarda su body, sea cual sea su tamaño.
- **D-24** — Rechazar en la escritura las rutas ambiguas con distinta auth, en vez de sumar reglas de prioridad (C-08). Contexto: H-50, H-57, H-61 y H-68 fueron combinaciones de patrones donde la prioridad mandaba un request anónimo a la ruta pública. Alternativas: rechazar todo solapamiento con distinta auth (rompe `/x/{id}` + `/x/{id}/orders`, que es común en OpenAPI), rechazar todo par ambiguo aunque tenga la misma auth (rechaza specs válidos) y seguir parchando el desempate. Motivo: la prioridad solo es segura cuando un patrón contiene al otro; lo demás se decide en la escritura, que es donde el admin puede corregirlo. Consecuencias: el camino caliente no cambia; `catalog` compara O(n·m) patrones dentro de la transacción (1 000 × 1 000 comparaciones baratas como máximo); las rutas guardadas antes de C-08 se revisan en la próxima escritura del servicio; un canary cuya v2 cambia la auth necesita pasos manuales.
- **D-25** — Rechazar el override de método con 400 en vez de quitar el header o respetarlo (C-09). Contexto: H-81, una ruta `none` `[POST]` frente a una `jwt` `[DELETE]` deja pasar un DELETE anónimo con `X-HTTP-Method-Override`. Alternativas: quitar el header (el upstream ejecuta en silencio un POST que nadie pidió) y enrutar por el método pedido (más lógica en el camino caliente y otra vía para esquivar la auth). Motivo: falla visible y antes de buscar ruta, como CA-01.8. Consecuencias: el `_method` del body no se ve; los upstreams tienen que tener el override desactivado (S-39). En RN-29, `shareMethod` trata `HEAD` como `GET`. Desde C-11, el mismo chequeo rechaza `X-Original-URL` y `X-Rewrite-URL` con su propio mensaje (`url override not allowed`, CA-07.7), con la misma comparación de nombres.
- **D-26** — El breaker decide al llegar la request, antes de leer el body, y `REQUEST_DEADLINE_MS` corre desde la llegada (C-10). Contexto: H-95 (B-35 dejaba sin probe a un servicio que solo recibe bodies en streaming) y H-96 (se leía el body para después responder 503). Alternativas: leer antes el body de los probes (B-35, descartada por H-95 y H-96), un plazo fijo y corto para el body del probe (agrega una regla; queda la tasa mínima de body para la v1.1, T-92). Motivo: una sola decisión, sin I/O antes del permiso, y la máquina de estados de HU-14 se prueba fila por fila. Consecuencias:
  - `Breakers.Allow` aplica la tabla de HU-14 (T1 a T13) y devuelve si la request es probe; sale `AllowStreaming`. `maxProbes = 1` sigue siendo constante.
  - El `transport` pide permiso antes de envolver o leer el body; un probe hace un solo intento con el body en streaming (D-23).
  - La hora de llegada se toma al entrar al pipeline público con el `now` inyectable y viaja en el contexto; el timer del plazo usa el tiempo restante. Al vencer, `stall` distingue el body del cliente sin terminar (408, `Abandoned`) del upstream lento (504; desde C-12, `Failure` solo si un intento anterior ya falló por el upstream, D-27). WebSocket y gRPC siguen exentos (RN-26).
  - Una respuesta de error con el body del cliente sin terminar (el 503 de T6/T9, el 502 de una conexión rechazada, el 504 sin tiempo) lleva `Connection: close`: si no, net/http lee el body antes de mandar los headers, para reusar la conexión. El proxy envuelve el body antes de `ReverseProxy` en un `earlyCloseBody`, cuyo `Close` no espera un body sin terminar (lo cierra en segundo plano): el `Close` diferido de `ReverseProxy` y el de `http.Transport` ante un dial fallido lo leían hasta el `ReadTimeout` (B-39). El servidor todavía lo descarta después de responder, antes de cerrar la conexión; eso retiene la conexión hasta el `ReadTimeout`, pero ya no la respuesta, el log ni el resultado del breaker.
  - Riesgo aceptado S-40: un probe con body lento ocupa el lugar hasta el plazo (o hasta el `ReadTimeout` del servidor, si vence antes).
- **D-27** — Solo es falla del breaker lo atribuible al upstream, y `timeout_ms` cuenta desde el fin del body (C-12). Contexto: H-100 (un cliente que termina el body justo antes de `timeout_ms` o del plazo provocaba fallas con el upstream sano y mantenía el circuito abierto) y H-101 (con el plazo agotado en el pipeline salía un intento igual, y su 504 contaba como falla). Alternativas: un tiempo mínimo para el upstream desde el fin del body (otra constante, y el plazo seguía siendo un atajo), plazo vencido siempre sin resultado (con los valores por defecto, 3 × 5 s > 15 s, un upstream colgado nunca abría) y siempre falla (deja la variante de H-100 con el plazo). Motivo: el upstream solo responde por el tiempo que tuvo él. Consecuencias:
  - El `transport` arranca `timeout_ms` al empezar el intento, para la conexión; con body, lo pausa cuando el transport, ya conectado, empieza a leerlo, y lo vuelve a arrancar en su EOF (`sentBody`, también en el `GetBody` de un reenvío por conexión vieja) hasta los headers de respuesta; la lectura de la respuesta la acota el plazo. Un timeout de conexión es falla y error de la instancia (B-40).
  - `outcome` devuelve `Failure` solo por 5xx final, error de conexión, timeout de headers o handshake fallido; el plazo vencido esperando los headers, solo si la request ya tuvo un intento fallido por esas causas; si no, `Abandoned`. Un error del transport antes de pedir conexión (`GetConn` de `httptrace`), como un header que net/http no manda, es `Abandoned`, no se reintenta ni se reporta a la expulsión pasiva (B-42).
  - Con el tiempo restante ≤ 0 no sale ningún intento (chequeo sincrónico con `now`, no solo el timer): 504 y `Abandoned`.
  - Riesgos aceptados en S-41: una ruta con `timeout_ms` ≥ el plazo que queda, o un upstream que deja de leer el body a mitad de camino, no suma fallos si se cuelga; lo saca el health poller.
- **D-22** — Deseables: `kin-openapi` solo para HU-40; `andybalholm/brotli` para HU-37; perfiles TLS como archivos en `TLS_PROFILES_DIR` (cierra la pregunta abierta 1 de la spec); h2c con `http.Protocols` (cierra la pregunta abierta 2).

## 17. Riesgos técnicos

| Riesgo | Mitigación |
|---|---|
| La imagen supera 20 MB al sumar OTel y kin-openapi | `-s -w`, exportador HTTP, chequeo de tamaño en CI desde la Fase 0 |
| Memoria por guardar bodies para reintentos | Solo se guardan bodies ≤ 1 MB y únicamente si `retry_count > 0`, la request no es streaming y no es probe (D-23); métrica de memoria del proceso |
| ZSET grandes con rpm muy altos | Documentar el costo; si hace falta, `/cambio` a ventana aproximada |
| Se cae la conexión de `LISTEN` | Reconexión con backoff + recarga al reconectar + respaldo de 30 s |
| `Shutdown` no espera conexiones tomadas con hijack (WS/gRPC) | Registro propio de esas conexiones; se cierran a los 15 s |
| Ventana entre `readyz` 503 y el cierre en Kubernetes | `preStop` de 5 s en los manifiestos |
| Revocar con Redis caído deja la entrada en caché hasta 60 s si Redis vuelve con datos | Redis sin persistencia en el compose y en producción; log ERROR |
| SSRF vía `register` | Solo roles de confianza; revisión en `/verificar` |
| Crecimiento de `audit_log` sin borrado | Índice por fecha; si crece mucho, particionar por mes (decisión futura) |
| Complejidad de gRPC y streaming en el proxy | Deseable al final, aislado en `gateway/grpc.go` con tests e2e |

## 18. Trazabilidad

| HU | Componente(s) |
|---|---|
| 01, 02 | `routing` |
| 03 | `gateway` (balancer), `resilience` (Ejector), `health` (snapshot) |
| 04, 05, 06, 07, 11 | `gateway` |
| 08, 10 | `auth` |
| 09 | `auth` + `apikeys` |
| 12 | `ratelimit` + `gateway` |
| 13 | `gateway` (transport) + `resilience` (Budgets) |
| 14 | `resilience` (Breakers) + `gateway` |
| 15 | `health` + `catalog` |
| 16, 17, 18, 19, 20 | `catalog` + `admin` |
| 21, 22 | `apikeys` + `admin` |
| 23 | `audit` + `admin` |
| 24 | `admin` |
| 25 | `routing` (Reloader) + `catalog` (versión + NOTIFY) + `platform/db` |
| 26 | `app` + `platform/db` (goose) |
| 27 | `config` |
| 28, 29, 31 | `obs` + `gateway` + `admin` |
| 30 | `deploy/prometheus` |
| 32 | `admin` + `app` |
| 33 | `Dockerfile`, `compose.yaml`, `examples/echo`, README |
| 34, 35 | `routing` + `catalog` |
| 36, 37, 38, 41 | `gateway` (+ `catalog` para los campos) |
| 39, 40 | `gateway` + `catalog` |

## Historial de cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | 2026-10-17 | Borrador inicial con las decisiones del usuario: K8s como objetivo, pgx a mano, LISTEN/NOTIFY, versión global, testcontainers, golangci-lint + gofumpt, retención 30 d / 7 d. |
| 0.2 | 2026-10-17 | D-23: el body se guarda para reintentos solo si mide ≤ 1 MB; si es mayor o de tamaño desconocido, la request no se reintenta. |
| 1.0 | 2026-10-17 | Aprobado por el usuario. |
| 1.1 | 2026-10-17 | C-01: se actualiza la referencia a la spec v1.1 y la consecuencia de D-23 (CA-13.9, CA-13.10). |
| 1.1 | 2026-10-17 | Detalle (T-01): golangci-lint v2.15 (última estable al instalar) en vez de v2.14; módulo `github.com/deivi/api-gateway` con `go 1.27.2`. |
| 1.2 | 2026-10-17 | C-02: referencia a la spec v1.2; JWKS solo por https y `WithIssuer`/`WithAudience` siempre con JWKS. |
| 1.2 | 2026-10-17 | Detalle (T-69): RNF-05 mide el tamaño sin comprimir con `docker save` (§13). |
| 1.2 | 2026-10-17 | Detalle (T-12): `gateway` lee las constantes del pool de `config`; la regla `depguard` del camino caliente excluye los `_test` (usan el tipo `catalog.Route`, sin base). `routing.Route` embebe `catalog.Route` (T-11). |
| 1.2 | 2026-10-17 | Detalle (B-14): `routing` (sin sus `_test`) tampoco puede importar `platform/db` ni `pgx`: regla `depguard` `hot-path-routing` (RNF-01). |
| 1.3 | 2026-10-17 | C-03: referencia a la spec v1.3; §9 suma `;`/`\` crudos, `%5C` y `%00` al 400 de path. |
| 1.4 | 2026-10-17 | C-04: referencia a la spec v1.4; §9 suma el chequeo de prefijos entre servicios (`catalog.ErrConflict`, 409) y su riesgo aceptado; la tabla de API suma el 409 en `register` y rutas. |
| 1.4 | 2026-10-17 | Detalle (T-16): texto del 404 de `POST /gateway/routes` (`service "<nombre>" not found`); la ruta de `GET /gateway/routes` es `catalog.Route` (campos de la fuente §8 más `public_prefix`) y `LoadActive` la lee con `json_agg` sobre una sola vista SQL. |
| 1.4 | 2026-10-18 | Detalle (Fase 3): `auth.Provider` devuelve `*auth.Error` con `Status` (401, o 403 para la clave de otro servicio, S-12) y cualquier otro error es 500; el refresco del JWKS usa un mutex en vez de `singleflight` (mismo efecto, sin dependencia); `last_used_at` se escribe por uso en segundo plano (timeout 2 s), no en lote; `auth` exporta los tipos `jwt`/`apikey`/`none` para que `gateway` no importe `catalog`. |
| 1.4 | 2026-10-18 | Detalle (T-36): el `done` del breaker recibe `Outcome` (`Success`, `Failure`, `Abandoned`) en vez de `bool`, para que un cliente que corta no cuente como fallo ni como éxito. |
| 1.4 | 2026-10-18 | Detalle (Fase 4): `gateway.Options` suma `Metrics`, `RateLimiter`, `Now`, `Upstream`, `Ejector`, `Budgets`, `Breakers`, `Health` (`HealthView`, lo cumple `health.Snapshot`), `RequestDeadline` y `Hijacked`; el `Rewrite` deja solo el path y el `transport` hace `SetURL` con la instancia de cada intento; `gateway.Sources` alimenta `obs.Metrics.Watch` con los gauges del breaker y de salud; `/metrics` vive en `admin/server.go` (sin `admin/metrics.go`); `catalog/health.go` (`HealthTargets`, `HealthDeactivate`/`HealthActivate`) y helper de tests `platform/redisx/redistest` (Redis 8 con testcontainers). |
| 1.4 | 2026-10-18 | Detalle (T-44): `audit.Store` (`Write` de rechazos fuera de transacción, `Query`) y `audit.Write` acepta un `Querier` (tx o pool); `admin.Deps.Audit`; los rechazos 400/401/403 se auditan desde un envoltorio por patrón de escritura en `admin/audit.go`; `from`/`to` en RFC 3339 e inclusivos. |
| 1.4 | 2026-10-18 | Detalle (T-45, T-46): `gateway.Options.Tracing`; `obs.NewTracing(ctx, endpoint, ratio)` exporta a `<endpoint>/v1/traces`; spans `auth`, `ratelimit` y `upstream` (por intento, hasta los headers) solo cuando la etapa trabaja; `admin` loguea cada escritura (`admin write` / `admin write rejected`). |
| 1.4 | 2026-10-18 | Detalle (T-47): `admin.Deps.ShuttingDown`; constantes `PublicReadTimeout`/`PublicWriteTimeout`/`PublicIdleTimeout`/`AdminReadTimeout` en `config`; `gateway.Hijacked.Track` exportado; poller, listener y snapshot de salud usan un contexto que no cancela la señal, para detenerse después del drenaje (RN-19). |
| 1.4 | 2026-10-18 | Detalle (T-48): Prometheus `v3.15.0` en el compose en `127.0.0.1:9091` (`ADMIN_READONLY_TOKEN` obligatorio en el compose); `make rules` corre `promtool check config` + `test rules` y CI suma el job `rules`; las alertas de p99 se expresan como "más del 1 % sobre el bucket `le`" porque `histogram_quantile` no supera el último bucket. |
| 1.4 | 2026-10-18 | Detalle (T-46, CI del PR 4): exportador OTLP/HTTP JSON propio en vez de `otlptracehttp` (gRPC y protobuf llevaban la imagen a 29 MB); `obs.NewTracing(endpoint, ratio)` sin contexto ni error; RNF-05 se mide con `docker export` porque `docker save` exporta capas comprimidas con el store de containerd. |
| 1.4 | 2026-10-18 | Detalle (B-27): 400/408 para los errores del body del cliente en el puerto público; el plazo de la request usa `WithCancelCause` + `AfterFunc` para mirar el body antes de cancelar. |
| 1.5 | 2026-10-18 | C-05: referencia a la spec v1.5; §4 describe la coincidencia por patrón, el grupo de peso por forma del patrón y el método después del patrón (H-50). |
| 1.5 | 2026-10-19 | Detalle (T-83): `routing.Route` guarda `segs`, `trailing` y `shape`; el orden de la tabla es prefijo más largo → más segmentos → barra final → literal sobre `{…}` → forma, y el grupo de peso es la forma; de un `{` en adelante, el resto del segmento se ignora. |
| 1.5 | 2026-10-19 | Detalle (T-81): pool de Postgres con `MaxConns` = `config.PostgresQueryConns` (10) + `PostgresListenConns` (2); `apikeys.Store.RunTouches` escribe `last_used_at` cada `config.LastUsedFlushInterval` (15 s) en un solo `UPDATE … FROM unnest` y al apagar, antes de cerrar el pool; el provider `apikey` rechaza sin lookup las claves que no son `gw_` + 64 hex (`apikeys.WellFormed`). |
| 1.6 | 2026-10-19 | C-06: referencia a la spec v1.6; §9 suma los límites del rol `register` (`catalog.ErrForbidden`, 403) y la tabla de API suma el 403 en `register`. |
| 1.6 | 2026-10-19 | Detalle (T-77): con `register`, el `upstream_url` se compara también antes de descargar el spec (una URL rechazada no recibe el GET); `bumpVersion` corre justo después del lock del servicio para leer las superposiciones antes y después con `config_state` bloqueada; una superposición entre servicios es un prefijo estático idéntico (un anidado aceptado por RN-27 siempre incluye uno). |
| 1.7 | 2026-10-19 | C-07: referencia a la spec v1.7; §4 suma el literal después de `}`, la `/` final que no cuenta y el desempate por literales y por forma; §9 suma RN-27 con `{` a mitad de segmento y, para `register`, los pares (servicio, prefijo) y los campos que necesitan admin. |
| 1.7 | 2026-10-19 | Detalle (T-84 a T-86, B-29): `catalog/pattern.go` (`TrimPatternSlash`, `PatternShape`, `validBraces`) compartido por `routing` y `catalog`; `routing.Route` ya no guarda `trailing`; RN-27 compara `prefixKey` (prefijo sin la `/` final, con `{` si termina dentro de un segmento con `{…}`); `Register` relee el servicio después de `bumpVersion` si no existía (B-29) y `checkLimits`/`storedService` aplican RN-28. |
| 1.7 | 2026-10-19 | Detalle (T-79): `catalog.DecodeRoute` decodifica las rutas campo por campo y rechaza con 400 `field "<campo>" is not supported yet` los campos de HU-34 a HU-39 hasta T-49+; topes `timeout_ms` ≤ 300 000 y `retry_count` ≤ 10; los enteros de columnas `int4` ≤ `MaxInt32` y sin NUL en los textos; `admin.decode` nombra el campo en un error de tipo. |
| 1.7 | 2026-10-19 | Detalle (T-87): métricas del pool de Postgres; timeout de 1 s en el lookup de API key en Postgres; `ReverseProxy` con `BufferPool`; los trailers de request solo pasan en gRPC (sin los de identidad); `upstream_url` sin `/` final; `health_path` limpio y bien escapado; `MinConns` ≤ `MaxConns`; `admin` nombra su rol con `catalog.AdminActor`. |
| 1.8 | 2026-10-19 | C-08: referencia a la spec v1.8; §4.1 suma el 414 y `MaxHeaderBytes`; §7.1 suma el 409 por ambigüedad; §9 suma RN-29 y la validación de `//`, `.` y `..`; §14 acota RNF-01 a paths de hasta 8 KiB; D-24. |
| 1.8 | 2026-10-19 | Detalle (T-88): `catalog.Segments`/`Segment` los comparten `routing` (coincidencia) y RN-29 (`contains`, `ambiguous`, `checkAmbiguity`); el desempate entre `{…}` cuenta solo el texto antes de la primera `{` y después de la última `}`; `syncDiscovered` identifica las rutas por forma y métodos y actualiza el `path_pattern` al renombrar un `{…}`. |
| 1.9 | 2026-10-19 | C-09: referencia a la spec v1.9; §4.1 suma el 400 por override de método; se agrega D-25 (HEAD = GET en RN-29). |
| 2.0 | 2026-10-19 | C-10: referencia a la spec v2.0; `Breakers.Allow` aplica la tabla de HU-14 y devuelve si la request es probe (sale `AllowStreaming`); D-23 suma que los probes no guardan el body; se agrega D-26 (decidir antes del body y plazo desde la llegada). |
| 2.1 | 2026-10-19 | C-11: referencia a la spec v2.1; D-25 suma el 400 ante `X-Original-URL` y `X-Rewrite-URL` (CA-07.7). |
| 2.1 | 2026-10-19 | Detalle (T-91): en D-26, el 503 sin permiso del breaker cierra la conexión y se manda con `Flush`, porque net/http lee el body sin leer antes de responder. |
| 2.2 | 2026-10-19 | C-12: referencia a la spec v2.2; D-08: `timeout_ms` desde el fin del body hasta los headers; D-26 remite a D-27; se agrega D-27 (falla atribuible al upstream). Detalle (H-107): en riesgos, los probes no guardan el body. |
| 2.2 | 2026-10-19 | Detalle (B-39): en D-26, el `Connection: close` va en toda respuesta de error con el body sin terminar y el `Close` del body no espera (`earlyCloseBody`); sale el `Flush` del 503. |
| 2.2 | 2026-10-20 | Detalle (B-40, H-109 y H-113): `timeout_ms` cubre la conexión al upstream, con o sin body, y se pausa mientras se envía el body (D-08, D-27); S-41 habla del upstream que deja de leer el body a mitad de camino. |
| 2.2 | 2026-10-20 | Detalle (B-42, H-111): en D-27, un error del transport antes de pedir conexión es `Abandoned` y no se reporta a la expulsión pasiva. |
| 2.2 | 2026-10-20 | Detalle (H-38, decidido por el usuario): en D-15, el middleware audita toda escritura con status ≥ 400 (4xx `denied`, 5xx `error`, sin duplicar la fila de S-04) y `target` se recorta a 128 caracteres con `…` (B-44, B-45). |
| 2.2 | 2026-10-20 | Detalle (B-43, H-118): en el paso 5 del pipeline, `Rewrite` quita `Expect`. |
| 2.2 | 2026-10-20 | Detalle (B-46, H-127): en D-15, los controles y el UTF-8 inválido del `target` se guardan como U+FFFD. |
| 2.2 | 2026-10-20 | Detalle (B-47, H-131): en D-08, el pool sin timeout propio de dial ni de handshake TLS; un error antes de la conexión es de conexión. |
| 2.2 | 2026-10-20 | Detalle (B-48, H-128): en Suplantación, se borran las grafías con `_` de los headers de reenvío del cliente. |
| 2.3 | 2026-10-20 | C-13: referencia a la spec v2.3; en Suplantación, los headers de reenvío y de IP que fija o borra `setForwarded` (CA-04.5, CA-04.8); en Kubernetes, `TRUSTED_PROXIES` con el CIDR del Ingress o del balanceador. |
| 2.3 | 2026-10-20 | Detalle (B-49, H-141): en D-08, el tope de dial y de handshake TLS del pool es `REQUEST_DEADLINE_MS`. |
| 2.3 | 2026-10-21 | Detalle (B-50, H-152): `go 1.27.3` en `go.mod` y `golang:1.27.3` en el `Dockerfile`, por GO-2026-6809. |
| 2.3 | 2026-10-21 | Detalle (B-51, H-153, H-154): en D-08, el dial y el handshake TLS terminan juntos en el límite del intento (`timeout_ms`; en HTTP, como mucho el plazo que queda). |
| 2.3 | 2026-10-21 | Detalle (B-52, H-161): en D-08, un error del intento con el plazo vencido es del plazo, aunque sea de conexión. |
| 2.3 | 2026-10-21 | Detalle (entrega 1.0.0): en §15, h2c hacia el pod queda para gRPC (T-57, T-58) y se nombran los manifiestos de `deploy/k8s/`. |
| 2.3 | 2026-12-10 | Detalle (B-53): `go 1.27.5` en `go.mod` y `golang:1.27.5` en el `Dockerfile`, por GO-2026-6859 y GO-2026-7052. |
