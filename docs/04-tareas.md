# Plan de tareas — API Gateway

> Estado: APROBADO | Versión: 2.3 | Fecha: 2026-10-20
> Basado en: 02-spec.md v2.3 · 03-arquitectura.md v2.3

**Progreso:** 129 / 148 tareas (T y B)

Leyenda: `[ ]` pendiente · `[~]` en curso · `[x]` hecha · `[!]` bloqueada · `[P]` se puede hacer en paralelo con las otras `[P]` de su fase, una vez cumplidas sus dependencias · Tamaño S / M / L

**Reglas para todas las tareas** (no se repiten en cada una):
- "Hecho" exige además: `go test -race ./...`, `golangci-lint run ./...` y `docker build` en verde; si la tarea toca Postgres o Redis, también `go test -race -tags integration ./...`.
- Cada CA cubierto tiene al menos un test con su id en el nombre (`TestCA_12_3_…`, RNF-11). Los tiempos se prueban con `now` inyectable o `synctest` (D-14).
- Un commit por tarea: `tipo(T-xx): resumen`. Los atajos `ponytail:` se anotan en la nota de la tarea.
- Dependencias nuevas: versión exacta según la documentación oficial (skill `fuentes-oficiales`).

## Fase 0 · Base

- [x] **T-01** — Proyecto, estructura y linter · S
  - Qué: `git init`, `go.mod` (Go 1.27), carpetas de arquitectura §5, `.gitignore` (`.env`, `graphify-out/`, binarios), `.golangci.yml` v2 con los linters de §12 y reglas `depguard` de §3, `Makefile` (`test`, `lint`, `integration`, `build`, `rules`), test de ejemplo.
  - Cubre: —
  - Archivos: `go.mod`, `.gitignore`, `.golangci.yml`, `Makefile`, `cmd/gateway/main.go`, `internal/*/doc.go`
  - Hecho cuando: `go test ./...` pasa el test de ejemplo; `golangci-lint run` en verde; un import de prueba `gateway → platform/db` hace fallar `depguard` (y se quita).
  - Depende de: —
  - Nota: módulo `github.com/deivi/api-gateway` (supuesto: ajustar si el repo de GitHub es otro), `go 1.27.2`, golangci-lint v2.15 con depguard en 4 reglas (platform, domain, hot-path, admin); se probó que `gateway → platform/db` falla. `make rules` sale con error hasta T-48.

- [x] **T-02** — Configuración validada al arrancar · M
  - Qué: `internal/config`: lee env + `.env` (godotenv sin pisar reales), valida formatos, largos mínimos y tokens distintos, defaults de fuente §10, constantes con nombre (puerto 9090, intervalos, TTL, pool). `.env.example` completo.
  - Cubre: HU-27 (CA-27.1 a CA-27.7)
  - Archivos: `internal/config/config.go`, `config_test.go`, `.env.example`
  - Hecho cuando: tests de tabla por cada variable obligatoria, formato inválido, largo mínimo, tokens repetidos, JWKS + secreto, precedencia de variables reales; el error nombra la variable.
  - Depende de: T-01
  - Nota: `config.Load(envFile)` usa `godotenv.Read` (v1.5.1) + `os.LookupEnv` primero: las reales ganan sin mutar el entorno. Errores acumulados con `errors.Join`, `VAR: <centinela>: detalle`, sin mostrar valores. Supuestos: `POSTGRES_DSN` no se valida en formato (lo hace pgx al conectar, T-06); con JWKS el secreto se ignora; `TLS_PROFILES_DIR` queda para HU-38.

- [x] **T-03** — Imagen `scratch` y chequeo de tamaño · S · [P]
  - Qué: Dockerfile multi-stage (`CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"`, CA certs, `USER 65532`); flag `-healthcheck` (GET `localhost:9090/healthz`); `make build` falla si la imagen pesa ≥ 20 MB.
  - Cubre: HU-33 (CA-33.1, parte de tamaño y certificados)
  - Archivos: `Dockerfile`, `.dockerignore`, `cmd/gateway/main.go`, `Makefile`
  - Hecho cuando: `make build` construye y reporta < 20 MB; `-healthcheck` sale ≠ 0 sin servidor.
  - Depende de: T-01
  - Nota: imagen de 2,5 MB (`docker image inspect .Size`, comprimido con el store de containerd; ~6 MB sin comprimir), `USER 65532:65532`, CA certs de `golang:1.27.2`. `-healthcheck` probado con `httptest` y en el contenedor (exit 1 sin servidor). La llamada HTTPS a un upstream público (§13) no aplica todavía: no hay proxy.

- [x] **T-04** — Pipeline de CI · S
  - Qué: GitHub Actions: lint (incluye gofumpt), `go test -race`, integración (Docker del runner), `govulncheck`, `docker build` + tamaño. `promtool` se suma en T-48.
  - Cubre: — (RNF-05, RNF-09)
  - Archivos: `.github/workflows/ci.yml`
  - Hecho cuando: el workflow es válido (`actionlint` o corrida local con `act` si está) y los mismos comandos pasan en local.
  - Depende de: T-01, T-03
  - Nota: 3 jobs (`lint`, `test` con integración y `govulncheck@v1.9.0` vía `go run`, `image` con `make build`); actions fijadas a checkout v7.0.1, setup-go v7.0.0 (`go-version-file`), golangci-lint-action v9.3.0 con lint v2.15.0. Validado con `actionlint` 1.7.12; falta correrlo en GitHub (no hay remoto) y proteger la rama.

- [x] **T-05** — Preparación de Graphify · S
  - Qué: `.graphifyignore` con `docs/` y `prototipos/`; `graphify update .`; `graphify hook install`.
  - Cubre: —
  - Archivos: `.graphifyignore`, `.gitignore`
  - Hecho cuando: `graphify query "config"` devuelve nodos de `internal/config`; el hook queda instalado.
  - Depende de: T-01 a T-04
  - Nota: grafo de 93 nodos con graphify 0.9.84; hooks `post-commit` y `post-checkout` + merge driver de `graph.json`. Los hooks viven en `.git/hooks` (no se versionan): quien clone corre `graphify hook install`.

- [x] **T-64** — Config: JWKS solo por https, con issuer y audience · S · C-02
  - Qué: `JWT_JWKS_URL` con esquema distinto de `https` → no arranca; con `JWT_JWKS_URL`, faltan `JWT_ISSUER` o `JWT_AUDIENCE` → no arranca y nombra cada una. `.env.example` con el aviso.
  - Cubre: HU-27 (CA-27.8, CA-27.9)
  - Archivos: `internal/config/config.go`, `config_test.go`, `.env.example`
  - Hecho cuando: tests por CA (`http://`, otro esquema, sin issuer, sin audience, sin ambos); `TestCA_27_4_*` pasan con `https://` y los dos claims.
  - Depende de: T-02
  - Nota: `reader.httpsURL` exige esquema `https` y host (url.Parse baja el esquema a minúsculas, así que `HTTP://` también se rechaza); con JWKS se exigen `JWT_ISSUER` y `JWT_AUDIENCE` con `ErrMissing` y se nombra cada una. Tests con `jwksEnv()`. El endpoint OTLP sigue con `httpURL` (fuera de C-02).

- [x] **T-65** — Simplificación: una sola validación de URL en config · S
  - Qué: unir `httpURL` y `httpsURL` (y el `isHTTPURL` que usa `origins`) en `webURL(name, schemes...)`, con `slices.Contains(schemes, u.Scheme) && u.Hostname() != ""` y el mensaje armado con los esquemas; borrar `httpsURL`. Sin cambio de comportamiento (hallazgo 1 de `/ponytail-review` de T-64).
  - Cubre: — (CA-27.2, CA-27.8 siguen igual)
  - Archivos: `internal/config/config.go`
  - Hecho cuando: los tests de `internal/config` pasan sin cambios; queda una sola función que valida el esquema y el host.
  - Depende de: T-64
  - Nota: `parseWebURL(s, schemes...)` es la única validación de esquema + host; la usan `reader.webURL` (JWKS con `"https"`, OTLP con `"http", "https"`) y `origins` (que ya no parsea dos veces). El mensaje pasa de `http(s)` a `http or https`. Tests sin cambios.

- [x] **T-66** — Config: error de sistema al no poder leer `.env` · S
  - Qué: si `.env` existe pero no se puede leer (sin permisos, es un directorio), devolver el `*fs.PathError` tal cual (ruta + error del sistema, sin contenido) en vez de "malformed file". El resto de los errores de godotenv sigue genérico (B-01). Hallazgo 2 de `/ponytail-review` de la Fase 0.
  - Cubre: CA-27.2 (mensaje útil), CA-27.3 (sin filtrar secretos)
  - Archivos: `internal/config/config.go`, `config_test.go`
  - Hecho cuando: test con un directorio como `envFile` (y, si el sistema lo permite, un archivo `0o000`) → el error nombra la ruta y la causa del sistema y no contiene `malformed`; `TestLoad_MalformedDotEnvDoesNotLeakSecrets` sigue pasando.
  - Depende de: T-02
  - Nota: `load` devuelve el `*fs.PathError` de godotenv (abrir o leer) envuelto con `config: %w`; el resto sigue como "malformed". El caso `0o000` se salta si corre como root.

- [x] **T-67** — depguard: una regla general para `platform` · S
  - Qué: reemplazar la lista de 13 paquetes de la regla `platform` por `deny` de `github.com/deivi/api-gateway/internal` con `allow` de `$gostd` y `github.com/deivi/api-gateway/internal/platform`, para que un paquete nuevo quede cubierto. Hallazgo 3 de `/ponytail-review` de la Fase 0.
  - Cubre: — (reglas de dependencia de `docs/03-arquitectura.md` §3)
  - Archivos: `.golangci.yml`
  - Hecho cuando: `golangci-lint run ./...` en verde; un import de prueba `platform/db → config` falla con depguard y el import prohibido de T-01 (`gateway → platform/db`) sigue fallando (ambos se quitan); un import `platform/x → platform/y` no falla.
  - Depende de: T-01
  - Nota: `list-mode: lax` con `deny` de `internal` y `allow` de `$gostd` + `internal/platform`; verificado con 3 imports de prueba (ya quitados). Sin atajos `ponytail:`.

- [x] **T-68** — Config: secretos redactados en logs · S
  - Qué: `Config.LogValue()` (slog) y `String()` que omitan `AdminToken`, `AdminReadonlyToken`, `RegisterToken`, `JWTSecret`, `RedisPass` y la contraseña de `PostgresDSN` (H-03 de `05-verificacion.md`).
  - Cubre: — (RNF-07)
  - Archivos: `internal/config/config.go`, `config_test.go`
  - Hecho cuando: test: `fmt.Sprintf("%+v", cfg)` y un `slog` JSON de `cfg` no contienen ningún secreto ni la contraseña del DSN.
  - Depende de: T-02
  - Nota: `Config.String()` y `LogValue()` formatean una copia `redacted()` (tipo `plain` sin métodos, para no recursar); secretos vacíos quedan vacíos, el resto `[REDACTED]`. DSN: `url.Redacted()` sin `?password=`; si no es URL, se oculta entero. `JWTSecret` sale en JSON como base64 de `[REDACTED]`. Sin atajos `ponytail:`.

- [x] **T-69** — CI e imagen: dependencias fijadas y chequeos de imagen firmes · S
  - Qué: actions por SHA con comentario de versión y Dependabot (`github-actions`, `docker`); `persist-credentials: false`, `branches: [main]`, `concurrency` (H-04, H-13); `golang:1.27.2@sha256:…`; `make build` mide un tamaño definido (sin comprimir, `docker save | wc -c`) y lo anota en arquitectura §13 (H-05); el chequeo de certificados cuenta `BEGIN CERTIFICATE` > 100 (H-08); `*.pfx`, `*.jks`, `*.keystore`, `id_rsa*` en los ignores (H-24).
  - Cubre: — (RNF-05, RNF-07, CA-33.1 parte de imagen)
  - Archivos: `.github/workflows/ci.yml`, `.github/dependabot.yml`, `Dockerfile`, `Makefile`, `.gitignore`, `.dockerignore`, `docs/03-arquitectura.md`
  - Hecho cuando: `actionlint` válido; `make build` en verde; un `ca-certificates.crt` vacío hace fallar `make build`; `git check-ignore x.pfx` lo ignora.
  - Depende de: T-03, T-04
  - Nota: actions y `golang` fijados por SHA/digest con la versión en comentario; Dependabot semanal (`github-actions`, `docker`); `make build` mide `docker save | wc -c` (sin comprimir, 2 592 768 bytes) y exige > 100 `BEGIN CERTIFICATE` (verificado: un archivo vacío da 0 y falla). El workflow no corrió en GitHub (no hay remoto). Sin atajos `ponytail:`.

- [x] **T-70** — `make build`: el chequeo de tamaño no pasa si `docker save` falla · S
  - Qué: sin `pipefail`, un `docker save` que falla deja `wc -c` en 0 y `0 < 20 MB` pasa; exigir `test $$size -gt 0` antes de comparar (H-08 de `05-verificacion.md`, hallazgo 3 de `/ponytail-review` de T-65 a T-69).
  - Cubre: — (RNF-05)
  - Archivos: `Makefile`
  - Hecho cuando: `make build` en verde; con `docker save` reemplazado por un comando que falla, el chequeo de tamaño falla (se prueba y se revierte).
  - Depende de: T-69
  - Nota: `make build` exige `size > 0` antes de comparar con el límite; probado con un `docker` falso cuyo `save` falla (sale con "docker save produced no output") y revertido. Sin atajos `ponytail:`.

- [x] **T-71** — CI e imagen: Dependabot para Go y chequeos de imagen sin huecos · S
  - Qué: `package-ecosystem: gomod` en Dependabot y `schedule: cron` semanal para `govulncheck` (H-07); `EXPOSE 8080` solo, sin el puerto de administración (H-08); `SHELL := /bin/bash` y `.SHELLFLAGS := -eo pipefail -c` en el Makefile, con lo que sobra la línea `-gt 0` de T-70 (H-10); `.dockerignore` con patrones `**/` y `.envrc`, `.netrc`, `secrets/`, `docker-compose.override.yml` (H-11). Hallazgos de `05-verificacion.md` (cuarta verificación).
  - Cubre: — (RNF-05, RNF-07)
  - Archivos: `.github/dependabot.yml`, `.github/workflows/ci.yml`, `Dockerfile`, `Makefile`, `.dockerignore`
  - Hecho cuando: `actionlint` válido; `make build` en verde; un `docker save` que falla a mitad hace fallar `make build` (se prueba y se revierte); `docker image inspect` muestra solo `8080/tcp`; `deploy/.env` no entra al contexto de build.
  - Depende de: T-70
  - Nota: Dependabot `gomod`; `schedule` cron lunes 06:00 en `ci.yml` (corre todos los jobs, incluido `govulncheck`); `EXPOSE 8080`; `.dockerignore` con `**/` + `.envrc`, `.netrc`, `secrets/`, `docker-compose.override.yml` (verificado: `deploy/.env` no entra al contexto). Makefile: `SHELL := /bin/bash -eo pipefail` en vez de `.SHELLFLAGS`, porque el make 3.81 de macOS lo ignora (probado con un `docker save` falso que falla: `make build` sale con error); se quitó la línea `-gt 0`. Sin atajos `ponytail:`.

## Fase 1 · Esqueleto funcionando

Al cerrar la fase: `docker compose up --build` levanta todo, `echo` se auto-registra desde su OpenAPI y una request por `:8080` llega a `echo` y responde 200.

- [x] **T-06** — Base de datos y migraciones embebidas · M
  - Qué: `platform/db`: pgxpool, helper de transacción, goose con `embed.FS` y lock de sesión; migración `00001_init` (services, routes, api_keys, audit_log, config_state con fila id = 1, índices de §6).
  - Cubre: HU-26 (CA-26.3, CA-26.4)
  - Archivos: `internal/platform/db/{pool.go,tx.go,migrate.go}`, `migrations/00001_init.sql`, `migrate_integration_test.go`
  - Hecho cuando: test de integración sube → baja → sube con esquema idéntico (comparando `information_schema`); dos migradores concurrentes: uno aplica, el otro espera.
  - Depende de: T-02
  - Nota: `db.Migrate`/`MigrateDown` (goose `Provider` + `SessionLocker` sobre `pgx/stdlib`, lock `db.LockID`, sondea cada 1 s hasta 2 min); `NewPool` (pgxpool + ping); `InTx` (commit/rollback). `00001_init` con las tablas del núcleo de §6. Tests de integración con testcontainers `postgres:18`: up-down-up con esquema idéntico (columnas, índices y constraints), 4 migradores concurrentes aplican 1 vez, y un migrador bloquea mientras otra sesión tiene el lock. Versiones: pgx v5.11.0, goose v3.29.0, testcontainers-go v0.44.0. Sin atajos `ponytail:`.

- [x] **T-07** — Utilidades HTTP y logger base · S · [P]
  - Qué: `platform/httpx`: `Error(w, r, status, msg)` en texto plano, request id (reusa `X-Request-ID` o genera ≥ 64 bits hex), IP del cliente con `TRUSTED_PROXIES`, helpers JSON. `obs`: `slog` JSON a stdout, nivel INFO.
  - Cubre: HU-28 (CA-28.4)
  - Archivos: `internal/platform/httpx/*.go`, `internal/obs/log.go`
  - Hecho cuando: tests de request id (reuso, generado, presente en errores), de IP (con y sin proxy confiable) y de `Error`.
  - Depende de: T-01
  - Nota: `httpx.WithRequestID` (middleware: reutiliza `X-Request-ID` solo si es imprimible y ≤ 128 bytes, si no genera 128 bits hex; lo pone en request, response y contexto), `RequestID(ctx)`, `Error` (texto plano + id; el espejo gRPC de RN-22 queda para T-58), `ClientIP` (XFF de derecha a izquierda, gana el primer salto no confiable; cadena malformada → IP de la conexión), `WriteJSON`/`DecodeJSON`; `obs.NewLogger(w)` JSON a INFO. Sin atajos `ponytail:`.

- [x] **T-08** — Tabla de rutas y búsqueda · M · [P]
  - Qué: `routing`: tipos `Route`/`Table`, prefijo estático (RN-01), normalización del path y rechazo de `%2F`/`%2E` (RN-25), constructor que solo incluye servicios activos y ordena por largo de prefijo, `Lookup(method, host, path)` con filtro de método. Benchmark con 1 000 rutas.
  - Cubre: HU-01 (CA-01.1 a CA-01.8)
  - Archivos: `internal/routing/{route.go,table.go,normalize.go}`, `*_test.go`, `table_bench_test.go`
  - Hecho cuando: tests de cada CA; benchmark y test de p99 < 1 ms con 1 000 rutas (RNF-01).
  - Depende de: T-01
  - Nota: `routing.NewTable` (solo rutas con `ServiceActive`, orden estable por largo de prefijo), `Lookup(method, host, path)` con recorrido lineal (el host se ignora hasta HU-35), `Normalize` (`path.Clean` sobre el path escapado, conserva `/` final; `%2F`/`%2E` → `ErrInvalidPath`). `Route` solo trae los campos de enrutamiento; las demás tareas agregan los suyos. Benchmark: ~2 µs/lookup con 1 000 rutas. Atajo `ponytail:` (comentario `shortcut:` en `Lookup`): búsqueda lineal, pasar a trie de segmentos con >10 000 rutas. C-05: T-83 cambia la coincidencia (patrón por segmentos, método después del patrón) y ajusta estos tests; la tarea sigue hecha.

- [x] **T-09** — Registro de servicios (sin descubrimiento) · M
  - Qué: `catalog`: modelos y repos de servicios y rutas (SQL a mano), `Register` con validación, defaults, `/` final del prefijo, upsert `ON CONFLICT (name)` con `FOR UPDATE`, reactivación, `version + 1`, `pg_notify` y fila de auditoría en la misma transacción.
  - Cubre: HU-16 (CA-16.1 a CA-16.6), HU-23 (CA-23.1, escrituras de registro)
  - Archivos: `internal/catalog/{service.go,route.go,repo.go,register.go}`, `internal/audit/write.go`, tests de integración
  - Hecho cuando: tests de integración de alta, re-registro, reactivación (`manual` y `health`), validaciones 400 y auditoría escrita en la transacción.
  - Depende de: T-06
  - Nota: `catalog.Register(ctx, db.Beginner, RegisterInput, actor, requestID)` → `RegisterResult{Routes, Version}`; `ErrInvalid` (400) con el texto exacto de CA-16.2. Una sola tx: `SELECT … FOR UPDATE` (para `before`), upsert `ON CONFLICT (name)` con `COALESCE` (solo se actualiza lo enviado; los defaults aplican al insertar), `config_state.version + 1`, `pg_notify('gateway_config')` y `audit.Write`. `auto_discover` se acepta pero no hace nada hasta T-10; `validate_requests`/`tls_profile` quedan para HU-34+ (no están en el esquema). Nuevo `platform/db/dbtest.Start` (Postgres de testcontainers ya migrado). Supuestos: `upstream_url` solo `http`/`https` con host; un `public_prefix` `/` queda como `''`. Sin `catalog/route.go`: los modelos de ruta llegan con T-10/T-11. Sin atajos `ponytail:`.

- [x] **T-10** — Descubrimiento OpenAPI básico · M
  - Qué: descarga `<upstream_url>/openapi.json` (timeout 10 s, tope `MAX_BODY_BYTES`), una ruta por operación con defaults (`source = openapi`, `strip_prefix = true`, método en mayúsculas), ignora claves no-método, versión body vs `info.version`, errores 502 `registration failed: <motivo>` sin cambios.
  - Cubre: HU-17 (CA-17.1, CA-17.4, CA-17.5), HU-16 (CA-16.7)
  - Archivos: `internal/catalog/{discovery.go,openapi.go}`, tests con `httptest`
  - Hecho cuando: tests de armado de `path_pattern` (con y sin prefijo, path `/`), claves ignoradas, cada tipo de fallo de descarga sin cambios en la base.
  - Depende de: T-09
  - Nota: `catalog.discover` (GET `<upstream>/openapi.json`, cliente con timeout 10 s, tope `MaxBodyBytes`, una ruta por operación, ignora claves no-método) y `ErrDiscovery` (`registration failed: <motivo>`, sin la URL del upstream). `Register` pasó a método de `catalog.Registry` (`NewRegistry(db, maxBody)`): descarga antes de abrir la tx y, si falla, no cambia nada; versión del body gana sobre `info.version`. Supuesto: `auto_discover` ausente = `true` (los tests de T-09 ahora mandan `false`). Atajo (`shortcut:` en `insertDiscovered`): solo inserta rutas nuevas con `ON CONFLICT DO NOTHING`; actualizar, borrar, `pinned_fields`, manuales y cambio de prefijo son de T-21. Extensiones `x-gateway-*` son de T-20.

- [x] **T-11** — Recarga atómica de la tabla · M
  - Qué: `routing.Reloader`: lee servicios activos y rutas de `catalog` + versión, construye y reemplaza con `atomic.Pointer` bajo mutex, descarta versiones ≤ a la cargada; `Current()`.
  - Cubre: HU-25 (CA-25.2, CA-25.3, CA-25.6), HU-01 (CA-01.6 con datos reales)
  - Archivos: `internal/routing/reloader.go`, `reloader_test.go`, `reloader_integration_test.go`
  - Hecho cuando: test de 100 lectores + recarga cada 1 ms durante 1 s con `-race`, versión uniforme por lectura y p99 < 1 ms; integración: servicio inactivo fuera de la tabla.
  - Depende de: T-08, T-09
  - Nota: `routing.Reloader` (`NewReloader(Loader)`, `Reload` con carga + reemplazo bajo mutex, descarta versión ≤ cargada y conserva la tabla si falla; `Current` con `atomic.Pointer`, `nil` antes de la primera carga). `Table.Version` lleva la versión de config (la métrica `gateway_config_version` es de T-33). `catalog.Route` es el modelo único y `routing.Route` lo embebe (sin duplicar campos; `gateway` no importa `catalog`). `catalog.LoadActive` lee versión y rutas activas en una sola sentencia (misma foto). En el test de CA-25.3 los lectores ceden la CPU entre lecturas (`runtime.Gosched`): sin eso el reloader casi no corre con `-race`; resultado ~780 k lecturas y ~1 000 recargas en 1 s. Sin atajos `ponytail:`.

- [x] **T-12** — Pipeline mínimo y proxy · M
  - Qué: `gateway`: logging (request id + writer con `Hijacker`/`Flusher`/`Unwrap`), RouteMatch (normaliza, 400/404), Proxy con `ReverseProxy.Rewrite` (strip de prefijo, `X-Forwarded-*`, `X-Request-ID`), `Transport` con pool 200/20/90 s, un solo `upstream_url`, `ErrorHandler` a 502.
  - Cubre: HU-04 (CA-04.1 a CA-04.7), RNF-10
  - Archivos: `internal/gateway/{server.go,logging.go,routematch.go,proxy.go}`, tests con `httptest`
  - Hecho cuando: tests de cada CA de HU-04 contra un upstream falso; test de configuración del pool.
  - Depende de: T-07, T-11
  - Nota: `gateway.NewHandler(Tables, trusted, log)` = Logging → RouteMatch → Proxy. `statusWriter` guarda el status y expone `Flush`/`Hijack` como métodos y por `Unwrap`; la línea de log es mínima (`request_id`, `method`, `path` sin query, `status`, `latency_ms`), la completa es de T-45. RouteMatch: 400 `invalid path`, 404 `route not found` (también sin tabla). Proxy: `Rewrite` con path normalizado, strip de `public_prefix` solo en límite de segmento, XFF = cadena previa + IP de la conexión, `X-Forwarded-Proto` entrante solo desde `TRUSTED_PROXIES`; `ModifyResponse` borra `Access-Control-*`; `ErrorHandler` → 502 `upstream unavailable`. `catalog.Route` suma `ServiceName`, `PublicPrefix`, `UpstreamURL`, `StripPrefix`. `depguard` del camino caliente excluye `_test` (probado: un import real en código de `gateway` sigue fallando; los imports en blanco `_` no los marca, ya pasaba antes). Sin atajos `ponytail:`.

- [x] **T-13** — Servidor de administración y roles · M
  - Qué: `admin`: servidor 9090 con `ServeMux`, middleware de roles (`subtle.ConstantTimeCompare` contra todos los tokens), `MaxBytesReader`, `/healthz`, `/readyz` (tabla + base < 1 s), `POST /gateway/register` que recarga antes de responder. Hasta tener tabla solo atiende `/healthz`, `/readyz` y `/metrics` (D-16).
  - Cubre: HU-24 (CA-24.1 a CA-24.7), HU-32 (CA-32.1, CA-32.2, CA-32.3 sin `shutting down`), HU-16 (CA-16.8), HU-25 (CA-25.1, `/readyz`)
  - Archivos: `internal/admin/{server.go,roles.go,register.go,health.go}`, tests
  - Hecho cuando: tests de matriz rol × endpoint, roles no configurados inexistentes, 413, `/readyz` 503 sin tabla y con base lenta.
  - Depende de: T-07, T-10, T-11
  - Nota: `admin.NewHandler(Deps{Tokens, Registry, Tables, DB, MaxBodyBytes, Log})`. Roles: SHA-256 del token comparado con `subtle.ConstantTimeCompare` contra los 3 tokens sin salir antes (no filtra rol ni largo); token vacío nunca matchea; esquema `Bearer` sin distinguir mayúsculas. Orden: probes sin token → roles (401/403) → sin tabla 503 `routes not loaded` salvo `/metrics` (supuesto: D-16 no fija el código) → mux. `/readyz` con ping de 1 s (probado con `synctest`). `register`: 400 (`ErrInvalid`), 502 (`ErrDiscovery`), 500 `internal error` (causa solo al log), 413 vía `MaxBytesReader`; recarga antes del 201. Arreglo en `httpx.DecodeJSON`: ahora envuelve el error tras el valor (antes un body válido + relleno que pasaba el tope daba 400 en vez de 413). Atajo (`shortcut:` en `register.go`): si falla la recarga responde 500 `table rebuild failed` pero la auditoría con `result=error` es de T-16. La auditoría de rechazos (401/403) es de T-44.

- [x] **T-72** — Path: 400 ante `;`/`\` crudos, `%5C` y `%00` · S · C-03
  - Qué: `routing.Normalize` devuelve `ErrInvalidPath` si el path trae `;` o `\` sin codificar, `%5C`/`%5c` o `%00`; `%3B` sigue pasando codificado (B-16).
  - Cubre: HU-01 (CA-01.8), RN-25
  - Archivos: `internal/routing/normalize.go`, `internal/routing/table_test.go`, `internal/gateway/gateway_test.go`
  - Hecho cuando: tests de `Normalize` con `/a/..;/b`, `/admin;x`, `/a\b`, `/a%5c..`, `/a%5C`, `/a%00` → `ErrInvalidPath` y `/files/a%3Bb` aceptado; test de `gateway` con 400 `invalid path` sin llamar al upstream.
  - Depende de: T-08
  - Nota: dos condiciones en el recorrido byte a byte de `Normalize` (B-16): `;` y `\` crudos → `ErrInvalidPath`, y `%5C`/`%00` junto a `%2F`/`%2E`. `;` salió de la lista de caracteres que pasan crudos. `%3B` sigue llegando codificado al upstream (`TestRN_25_UpstreamKeepsReservedEscapes`). Un NUL crudo no llega: el servidor de Go rechaza los caracteres de control en la URL. Sin atajos `ponytail:`.

- [x] **T-14** — Arranque, compose y servicio de ejemplo · M
  - Qué: `app`: orden de arranque D-16 (config → admin → base → migraciones → tabla → público), salida ≠ 0 con log ERROR. `compose.yaml` (Postgres, Redis, gateway, `echo`). `examples/echo` con `openapi.json`, `/health` y auto-registro con `REGISTER_TOKEN`. README inicial con `host.docker.internal`. Test e2e de punta a punta.
  - Cubre: HU-26 (CA-26.1), HU-25 (CA-25.1, puerto público cerrado), HU-33 (CA-33.1 llamada HTTPS, CA-33.2 parcial: sin Prometheus, CA-33.3)
  - Archivos: `internal/app/app.go`, `cmd/gateway/main.go`, `compose.yaml`, `examples/echo/*`, `test/e2e/smoke_test.go`, `README.md`
  - Hecho cuando: `go test -tags e2e ./test/e2e/...` levanta el compose, `echo` queda registrado y la request responde 200; integración: base caída → código ≠ 0; config inválida (p. ej. sin `ADMIN_TOKEN`) → código ≠ 0 y el error nombra la variable (cierra el ⚠️ de CA-27.1/2/3/8/9); `TestRun` se reemplaza.
  - Depende de: T-12, T-13
  - Nota: `app.Run(ctx, cfg, log)`: pool `pgxpool` perezoso → admin 9090 → ping (tope 10 s) → `db.Migrate` → `Reload` → público; cada fallo devuelve `errDatabase`/`errMigrations`/`errTable` y `main` loguea ERROR y sale con 1 (probado también con el binario real). CA-25.1 se prueba sin Docker con una "base" TCP que acepta y no responde: `/healthz` 200, `/readyz` 503 y puerto público cerrado. `examples/echo` (stdlib) se construye con el mismo `Dockerfile` (`ARG CMD`) y reintenta el registro cada 2 s hasta el 201. Compose: `POSTGRES_PASSWORD` nueva en `.env.example` (el DSN del gateway se arma con ella; `REGISTER_TOKEN` pasa a ser obligatoria para el compose), 9090 solo en `127.0.0.1`, `extra_hosts: host-gateway` para `host.docker.internal` en Linux, Redis sin persistencia. E2E con `TestMain` (un compose para todos): `/echo/hello` → 200 con prefijo quitado y CA-33.1 vía ruta manual a `https://example.com` (necesita internet). Prometheus queda para T-48; Redis y poller no se conectan todavía (T-29, T-41). Atajo (`shortcut:` en `app.go`): al salir los servidores se cierran sin gracia; el apagado ordenado es de T-47.

- [x] **T-74** — Tests que dejan pasar mutaciones en la Fase 1 · M
  - Qué: hallazgos de `05-verificacion.md` (octava verificación).
    - CA-25.1 (H-04): `LOCK TABLE routes` desde otra sesión, `/readyz` 503 y dial al público que falla; al soltar, 404. Sin `connect_timeout` en el DSN del test y `done` todavía abierto antes de mirar el puerto.
    - CA-26.1 (H-05): `TestCA_26_1_StartMigratesAnEmptyDatabase` (Postgres sin migrar → existe `config_state`) y `TestCA_26_1_TableLoadFailureEndsStart` (`REVOKE SELECT ON routes` → `errTable` y público cerrado); fallo de base con la línea ERROR `database unavailable` en `cmd/gateway`.
    - CA-23.1 (H-06): cliente que corta (`afterSaved = cancel`) + recarga fallida → fila marcada; el fake de `MarkAuditError` exige `ctx.Deadline()`.
    - RN-25 y CA-17.5 (H-09, H-10): sub-delims crudos (`/p/items:batch`, `/p/a+b=c`, `/p/x@y!$&'()*,`, `/p/a~b`) en `TestRN_25_…`; B-15 con `prefix = "/api"` y mensaje `invalid path "x"`.
    - CA-04.5 y CA-04.6 (H-11, parte de H-31): dos headers `X-Forwarded-For` → cadena completa; `Forwarded` entrante no llega; peer `[::ffff:…]` confiable; `*got = seen{}` en cada iteración; upstream que responde 101 `h2c` → el cliente no recibe 101.
    - CA-25.2 (H-12): `Loader` que retiene v4 hasta que v5 guarde → `Current().Version == 5`.
    - Umbrales (H-18): `/readyz` a 999 ms → 200 y a 1 s → 503 con `synctest`; timeout de 10 s del OpenAPI; `initial_weight` 0 y 100 y `cb_max_failures` 0 aceptados; el proxy usa el `Transport` de RNF-10.
    - Menores (H-31): `bearer` en minúsculas; CA-32.1 con `fakeDB{block: true}` → 200 inmediato; CA-16.8: el fake de `Reload` comprueba que todavía no se respondió.
  - Cubre: CA-04.5, CA-04.6, CA-16.4, CA-16.8, CA-17.1, CA-17.5, CA-23.1, CA-24.1, CA-25.1, CA-25.2, CA-26.1, CA-32.1, CA-32.3, RN-25, RNF-10
  - Archivos: `internal/app/*_test.go`, `cmd/gateway/main_test.go`, `internal/admin/admin_test.go`, `internal/gateway/gateway_test.go`, `internal/routing/reloader_test.go`, `internal/catalog/*_test.go`; código solo si un umbral necesita exponerse para el test
  - Hecho cuando: cada mutación de §3 de la octava verificación que quedó en verde (y las del revisor: sin `db.Migrate`, `readyDBTimeout = 30s`, `initial_weight` 1..99, `discoveryTimeout = 10min`, XFF solo el primero, `Reloader` sin mutex, quitar sub-delims, B-15 solo sin prefijo, `Transport: http.DefaultTransport`) hace fallar un test; suite completa en verde.
  - Depende de: T-14, B-18
  - Nota: el reloj inyectable en `gateway/logging.go` (H-31) queda para T-45. Hecho solo con tests: las 20 mutaciones (las de §3, las del revisor y las de H-31) dan rojo con `go test -overlay`. Desvíos: el fallo de tabla se provoca con `ALTER TABLE routes RENAME` (el usuario del contenedor es superusuario y `REVOKE` no lo afecta); la recarga concurrente se prueba como "dos `Load` nunca se solapan" (con `Loader` que retiene v4 el chequeo de versión ya descarta la vieja, con o sin mutex, así que esa versión del test no distinguía la mutación). `fakeDB.delay` falla si la respuesta llega en el deadline o después (`/readyz` a 1 s → 503 sin carrera de timers); el `fakeRegistry` exige `ctx.Deadline()`. El test unitario de CA-25.1 tarda 10 s (sin `connect_timeout`, decide `dbStartTimeout`). Sin atajos `ponytail:`.

## Fase 2 · Enrutamiento y administración de rutas

- [x] **T-15** — Reparto canary por peso · S · [P]
  - Qué: selección por peso entre candidatas del mismo prefijo, peso 0 excluido, suma 0 → `created_at` más antiguo (desempate por `id`), reparto tras filtrar método.
  - Cubre: HU-02 (CA-02.1 a CA-02.5)
  - Archivos: `internal/routing/{weight.go,weight_test.go}`
  - Hecho cuando: 10 000 sorteos con semilla dentro de ±2 puntos; tests de peso 0, suma 0 y método.
  - Depende de: Fase 1
  - Nota: `NewTable` marca en cada ruta dónde termina su grupo de prefijo estático idéntico (contiguo por el orden por largo); `Lookup` toma la primera que coincide y `Table.pick` sortea entre las del grupo que aceptan el método, sin asignar memoria (dos pasadas). Una sola candidata o suma 0 → `created_at` más antiguo y luego `id` menor. Azar con `math/rand/v2` (`Table.intn`, reemplazable en tests con semilla PCG). CA-02.5 probado con el `Reloader` (versión nueva → el sorteo siguiente usa el peso nuevo); el e2e de admin es de T-18. Sin atajos `ponytail:`. C-05: T-83 cambia el grupo de prefijo por grupo de patrón; la tarea sigue hecha.

- [x] **T-16** — Rutas manuales: crear, listar y borrar · M · [P]
  - Qué: `POST/GET/DELETE /gateway/routes`, validación de campos, métodos normalizados, 409 por índice único, 404 por id inválido, auditoría; helper común de escritura (500 `internal error` / `table rebuild failed` con auditoría `error`).
  - Cubre: HU-18 (CA-18.1, CA-18.2, CA-18.3, CA-18.6, CA-18.7, CA-18.8, CA-18.9, CA-18.10 en el alta y el `DELETE` con el chequeo de T-73 · C-04, B-19)
  - Archivos: `internal/catalog/routes.go`, `internal/admin/routes.go`, tests de integración
  - Hecho cuando: tests de integración por cada CA, incluido el fallo de reconstrucción simulado.
  - Depende de: Fase 1
  - Nota: `catalog/routes.go`: `RouteInput` (`NewRouteInput` trae los defaults, el JSON solo pisa lo enviado; `validate` normaliza métodos a mayúsculas, sin repetidos y ordenados), `CreateRoute` (lock del servicio, 23505 → 409 `route already exists`, `bumpVersion`, `checkPrefixConflicts`, auditoría `route.create`), `DeleteRoute` (`route.delete`, `before` = fila), `MarkAuditError`; `ErrNotFound` → 404. `catalog.Route` suma los campos de ruta y de servicio del GET con tags JSON; `routeView` es el único mapeo y `LoadActive` lo lee con `json_agg` (fechas en UTC). `audit.Write` devuelve el id y `audit.MarkError` lo pasa a `error`. `admin.written` es el helper común (400/404/409/502/500 + recarga antes de responder + auditoría `error` si falla la recarga); lo usa también `register` (se quitó el atajo de T-13). Ids con `uuid.Parse` de la stdlib. Supuestos: `path_pattern` empieza con `/`; métodos solo letras; `timeout_ms` 0 vale (⇒ 5 s), negativo 400; un `DELETE` también corre el chequeo de RN-27 (B-19). `host`, `canary_match`, `ip_*` y `cache_enabled` quedan para T-49 y siguientes (sin columnas todavía); auditar los 400 es de T-44. Atajo `shortcut:` en `routes.go`: `auth_type` contra el set fijo `jwt`/`apikey`/`none` hasta que exista el registro de proveedores (T-25).

- [x] **T-17** — Rutas: edición parcial · S
  - Qué: `PATCH /gateway/routes/{id}` con `map[string]json.RawMessage`, campos no editables, `pinned_fields` en rutas descubiertas, 409 si queda igual a otra.
  - Cubre: HU-18 (CA-18.3 en edición, CA-18.4, CA-18.5, CA-18.10 al editar `path_pattern` · C-04)
  - Archivos: `internal/catalog/routes.go`, `internal/admin/routes.go`, tests
  - Hecho cuando: tests de subconjunto de campos, cada campo no editable y `pinned_fields`.
  - Depende de: T-16
  - Nota: `catalog.UpdateRoute` (`route.update`, `before`/`after`): rechaza antes de abrir la transacción cualquier campo fuera de los 10 editables (`path_pattern`, `allowed_methods`, `strip_prefix`, `auth_type`, `auth_scopes`, `rate_limit_rpm`, `timeout_ms`, `retry_count`, `filters`, `weight`) con 400 `field "<campo>" is not editable` (CA-18.5; también `service_name`/`upstream_*`, que no se editan acá). Lee la ruta, le aplica el parche con `json.Unmarshal` sobre un `RouteInput`, reusa `validate`, 23505 → 409 y `checkPrefixConflicts`; bloquea servicio y luego ruta (mismo orden que `CreateRoute`). En `source = openapi` agrega a `pinned_fields` las claves enviadas (supuesto: se fijan las enviadas, hayan cambiado o no; `{}` es un parche válido que igual sube la versión). Un `null` vacía las listas y no toca los escalares. `admin`: helper `pathRouteID` compartido con `DELETE`. El test de pines convierte una ruta en `openapi` por SQL porque las descubiertas llegan con T-21.

- [x] **T-18** — Peso, rate limit y upstreams en caliente · S
  - Qué: `PATCH …/weight`, `PATCH …/rate-limit`, `PUT …/upstreams` con sus validaciones, `pinned_fields` y auditoría.
  - Cubre: HU-19 (CA-19.1 a CA-19.4)
  - Archivos: `internal/catalog/routes.go`, `internal/admin/routes.go`, tests
  - Hecho cuando: tests de integración por endpoint; la request siguiente en la misma instancia ve el cambio.
  - Depende de: T-16
  - Nota: `catalog/hot.go`: `SetWeight` (`route.update_weight`), `SetRateLimit` (`route.update_rate_limit`) y `ReplaceUpstreams` (`route.replace_upstreams`, `upstream_url` = primer elemento) validan antes de abrir la transacción y comparten `hotWrite` (lock servicio → ruta con el nuevo `lockRoute`, que ahora usa también `UpdateRoute`; cambio; pin del campo solo si `source = openapi`; `bumpVersion`; auditoría con `before`/`after`). Sin RN-27: no cambia el path. `validUpstreamURL` sale de `register` y se aplica a cada URL de la lista (sin userinfo, query ni fragmento, RNF-07). Admin: body sin el campo → 400 `invalid request body` (`decodeRequired`); `upstream_urls` ausente o `[]` → 400 `upstream_urls cannot be empty`. Supuestos: rpm negativo → 400 `invalid rate_limit_rpm`; URL inválida → 400 `invalid upstream_urls` (la spec no fija los textos). CA-19.5 entre instancias es de T-22/T-23. Sin atajos `ponytail:`.

- [x] **T-19** — Baja y desactivación de servicios · S · [P]
  - Qué: `DELETE /gateway/services/{name}` (cascada) y `POST …/deactivate` (`manual`), auditoría.
  - Cubre: HU-20 (CA-20.1 a CA-20.4)
  - Archivos: `internal/catalog/services.go`, `internal/admin/services.go`, tests
  - Hecho cuando: tests de integración de cascada, desactivación (rutas fuera de la tabla), reactivación al registrar y 404.
  - Depende de: Fase 1
  - Nota: `catalog.DeleteService` (`service.delete`, `before` = fila; rutas y API keys por `ON DELETE CASCADE`) y `DeactivateService` (`service.deactivate`, `is_active = false`, `deactivated_by = manual`) comparten `serviceWrite`: `FOR UPDATE` del servicio, cambio, `bumpVersion` y auditoría; 404 `service "<name>" not found`. Sin chequeo de RN-27: las rutas del servicio se van o quedan todas juntas y la comparación ya incluye inactivos (S-34). La reactivación al registrar ya la hacía el upsert (CA-20.3, probado). `admin/services.go` usa `written` (recarga antes de responder). Sin atajos `ponytail:`.

- [x] **T-20** — Extensiones `x-gateway-*` del núcleo · S
  - Qué: leer las extensiones de RN-24 (núcleo) con sus defaults y `retry_count` 2; validarlas con los validadores de T-16; 502 `invalid <extensión> in <MÉTODO> <path>`.
  - Cubre: HU-17 (CA-17.2, CA-17.3, CA-17.6)
  - Archivos: `internal/catalog/{openapi.go,discovery.go}`, `testdata/orders_openapi.json`
  - Hecho cuando: el ejemplo de fuente §9.3 crea exactamente las 3 rutas esperadas; tests de cada extensión inválida sin cambios.
  - Depende de: T-16
  - Nota: `DiscoveredRoute` = método + `RouteInput` (defaults de `NewRouteInput`, `PathPattern` = path del spec). `operation` vuelca cada extensión del núcleo en su campo (`coreExtensions`, en orden fijo) con un `json.Unmarshal` por campo, así un error de tipo nombra su extensión, y después corre `RouteInput.validate` (los validadores de T-16) y traduce `invalid <campo>` a `invalid <extensión> in <MÉTODO> <path>`; una operación que no es objeto → `invalid operation <MÉTODO> <path>`. Paths y métodos se recorren ordenados para que el error reportado sea siempre el mismo. `insertDiscovered` guarda los campos (sigue el atajo de T-10 hasta T-21). Supuesto: el `<path>` del mensaje es el del spec (el que escribe el autor del servicio), sin `public_prefix`. Todo en `discovery.go` (sin `openapi.go` aparte); las extensiones deseables son de T-49 y siguientes. Sin atajos `ponytail:` nuevos.

- [x] **T-21** — Re-registro: sincronización de rutas descubiertas · M
  - Qué: diff spec ↔ rutas `openapi`: crear, actualizar respetando `pinned_fields`, borrar las que salen, `initial_weight` solo al crear, no pisar manuales (WARN), cambio de prefijo con ids nuevos, todo en una transacción.
  - Cubre: HU-17 (CA-17.7 a CA-17.11)
  - Nota C-04: la sincronización pasa por el chequeo de RN-27 de T-73 (409 sin cambios).
  - Archivos: `internal/catalog/sync.go`, `sync_integration_test.go`
  - Hecho cuando: tests de integración por cada CA, incluido un fallo inyectado a mitad que deja todo igual.
  - Depende de: T-17, T-20
  - Nota: `catalog.syncDiscovered` reemplaza a `insertDiscovered` (se va el atajo de T-10) y corre en la transacción de `Register` solo si hubo descubrimiento. Identidad = métodos + `path_pattern` con el prefijo efectivo: existente → `UPDATE` de los campos del spec (`strip_prefix`, `auth_*`, `rate_limit_rpm`, `timeout_ms`, `retry_count`, `filters` y `upstream_url(s)` = el del servicio) salvo los de `pinned_fields`, peso intacto; nueva → `INSERT … ON CONFLICT DO NOTHING RETURNING id` con `initial_weight`, y sin fila es que una manual tiene ese path y métodos (no se crea, `RegisterResult.Warnings`, que admin loguea en WARN); las que sobran → `DELETE`. Un prefijo nuevo cambia la identidad, así que CA-17.10 sale solo (ids nuevos, sin pines). RN-27 sigue corriendo después (C-04). `discover` rechaza `get` y `GET` en el mismo path (`duplicate operation`), porque serían dos juegos de extensiones para una ruta. CA-17.11 se prueba con un trigger que falla en el `INSERT` de `/zz-boom` después de actualizar `/orders`. Supuesto a confirmar: una ruta descubierta cuyo `path_pattern` o métodos se editaron por `PATCH` ya no coincide con el spec, así que el próximo registro la borra y recrea la original (lectura literal de fuente §9.4); si se prefiere conservarla, va por `/cambio`. Sin atajos `ponytail:`.

- [x] **T-22** — Propagación entre instancias · M · [P]
  - Qué: listener `LISTEN gateway_config` en conexión dedicada con reconexión y backoff (recarga al reconectar), recarga de respaldo cada 30 s que compara la versión antes de reconstruir. Test "cero SQL en el camino caliente" con `pgx.QueryTracer`.
  - Cubre: HU-25 (CA-25.4, CA-25.5), HU-19 (CA-19.5), RNF-01 (sin SQL), RNF-02, RNF-03
  - Archivos: `internal/platform/db/listener.go`, `internal/routing/reloader.go`, tests de integración
  - Hecho cuando: integración con 2 instancias en el proceso: escritura en A visible en B < 5 s; sin aviso, B recarga a los 30 s (`synctest`); 0 consultas durante 1 000 requests.
  - Depende de: Fase 1
  - Nota: `db.Listen` (conexión propia del pool, sacada con `Hijack` para que nunca vuelva al pool; backoff 100 ms → 2 s; llama a `connected` en cada conexión, la primera incluida). `routing/poll.go`: `ReloadIfNewer` (no reconstruye si la versión no es mayor, D-06), `Check` (lee la versión con tope de 5 s y recarga si subió) y `Poll` (cada `PollInterval` = 30 s). `app/propagate.go` lo conecta después de cargar la tabla: aviso con versión → `ReloadIfNewer`; payload ilegible o (re)conexión → `Check`; `catalog.ConfigVersion` es la consulta barata. Tests: `synctest` (no recarga a 30 s − 1 ns, sí a 30 s; sin cambio no reconstruye; un fallo se reintenta al tick siguiente), integración del listener con `pg_terminate_backend` y dos instancias en el proceso (B ve el cambio de A en ~10 ms, también el peso de CA-19.5 y una escritura hecha con el listener caído); RNF-01 con un `pgx.QueryTracer` en el pool de B: 0 sentencias en 1 000 requests por el gateway. Archivos: `poll.go` en vez de tocar `reloader.go`. Sin atajos `ponytail:`.

- [x] **T-23** — Perfil `multi` del compose · S
  - Qué: `gateway-2` en el perfil `multi` (8081, `127.0.0.1:9092`); e2e de propagación entre contenedores.
  - Cubre: HU-33 (CA-33.4), HU-25 (CA-25.4 e2e)
  - Archivos: `compose.yaml`, `test/e2e/propagation_test.go`
  - Hecho cuando: el e2e cambia un peso en `gateway` y `gateway-2` lo aplica en < 5 s.
  - Depende de: T-18, T-22
  - Nota: `gateway-2` hereda todo de `gateway` con un ancla YAML (`<<: *gateway`) y solo cambia `profiles: [multi]` y puertos (`8081`, `127.0.0.1:9092`). El e2e levanta siempre el perfil `multi`; `TestCA_25_4_…` sigue una ruta de `echo` por id (echo tiene 3 y el orden de `GET /gateway/routes` no es estable entre recargas), cambia su peso en `:9090` y `:9092` lo muestra en ~50 ms; `:8081` también responde 200. README con el perfil. En la sesión en la nube el e2e corrió sobre una copia con el CA del proxy en la etapa de build; `TestCA_33_1_…` (example.com por HTTPS) falla ahí por el mismo proxy (x509 dentro del contenedor), no por este cambio: queda para CI o local. Sin atajos `ponytail:`.
- [x] **T-73** — Prefijos anidados entre servicios: 409 en `register` · S · C-04
  - Qué: `catalog.ErrConflict` y un chequeo compartido (RN-27): prefijo estático de cada ruta del servicio contra los de las rutas de los demás servicios (activos o no), anidado en límite de segmento y distinto → `route conflicts with service "<nombre>"`; idéntico se acepta. Corre en la transacción de `Register` después del `UPDATE config_state` (S-35). `admin` lo traduce a 409.
  - Cubre: HU-16 (CA-16.9), RN-27
  - Archivos: `internal/catalog/{register.go,conflict.go}`, `internal/admin/register.go`, tests
  - Hecho cuando: test unitario de la comparación (anidado, `/`, idéntico, `/ordersbis`, prefijo con `{`); integración: registro anidado → 409 sin cambios en la base; canary con el mismo prefijo → 201; test de admin con 409.
  - Depende de: T-09, T-10, T-13
  - Nota: `catalog/conflict.go` (`ErrConflict`, `nested`, `conflicting`, `checkPrefixConflicts`) corre en `Register` tras `bumpVersion`; admin → 409. Aclaración RN-27 "espejo": anidado vale si el lado del prefijo corto tiene también el profundo (canary). T-16/T-17/T-21 llaman a `checkPrefixConflicts` con el `service_id` tras escribir. Fixture de CA-16.7 con prefijos distintos (dos servicios sin prefijo chocan por `/`).

## Fase 3 · Borde y autenticación

- [x] **T-24** — CORS y límite de body · S · [P]
  - Qué: etapas CORS (orígenes, `*` sin credenciales, preflight 204, `CORS_ALLOW_HEADERS`) y SizeLimit (`Content-Length` y `MaxBytesReader`); `ModifyResponse` descarta `Access-Control-*`.
  - Cubre: HU-06 (CA-06.1 a CA-06.6), HU-07 (CA-07.1 a CA-07.3)
  - Archivos: `internal/gateway/{cors.go,sizelimit.go}`, tests
  - Hecho cuando: tests por CA, incluido el body chunked que supera el límite sin llegar completo al upstream.
  - Depende de: Fase 2
  - Nota: `gateway.NewHandler(Tables, Options, log)`: `Options` junta `TrustedProxies`, `CORSOrigins`, `CORSAllowHeaders` y `MaxBodyBytes` (de `config`). Orden Logging → CORS → SizeLimit → RouteMatch → Proxy. `cors.go`: sin `Origin` no toca nada; origen ni listado ni `*` → 403 `origin not allowed` (también el preflight); permitido → los 4 headers de CA-06.3 (también en los errores del gateway) y `Allow-Credentials: true` solo si está listado (aunque también haya `*`); `OPTIONS` con origen permitido → 204 + `Max-Age: 3600` sin rutear ni autenticar. Supuesto: un `OPTIONS` sin `Origin` no es preflight y se rutea como cualquier request. `sizelimit.go`: `Content-Length` > límite → 413; si no, `MaxBytesReader`; el `ErrorHandler` del proxy convierte `*http.MaxBytesError` (chunked que supera) en el mismo 413 y el upstream no recibe el body completo. CA-06.6 ya lo hacía `ModifyResponse` (T-12), ahora con test propio. En la nube `docker build` no baja módulos por el proxy: se verificó la imagen con una copia vendorizada (4,9 MB). Sin atajos `ponytail:`.

- [x] **T-25** — Contrato de autenticación y scopes · S · [P]
  - Qué: `auth.Provider`, `Identity`, `Registry`, tipo `none`, tipo desconocido → 401, chequeo de scopes (todos), identidad en el contexto; etapa Auth en el pipeline.
  - Cubre: HU-10 (CA-10.1 a CA-10.5)
  - Archivos: `internal/auth/{provider.go,registry.go,scopes.go}`, `internal/gateway/auth.go`, tests
  - Hecho cuando: un proveedor de prueba registrado con un tipo nuevo autentica sin tocar el pipeline; tests de scopes y de contexto.
  - Depende de: Fase 2
  - Nota: `auth/provider.go`: `Identity`, `Provider` (`Authenticate(r, *routing.Route)`), `*auth.Error` con `Status` y `Reason` (`Unauthorized`/`Forbidden`; el body es `unauthorized: <motivo>`), `WithIdentity`/`FromContext`. `auth/registry.go`: `Registry` (`Register`, `Has`, `Authenticate`): `none` saltea la etapa entera (también los scopes, CA-10.1); tipo sin proveedor → 401 `unsupported auth type`; después del proveedor, `HasScopes` (todos) → 403 `unauthorized: insufficient scopes`. `gateway/auth.go`: etapa Auth después de RouteMatch; `*auth.Error` → su status y texto, cualquier otro error → 500 `internal error` con log ERROR (supuesto: la spec no dice qué hacer si el proveedor no puede consultar su almacén); la identidad queda en el contexto para RateLimit y Filters (en la línea de log entra con T-45). `gateway.Options.Auth`; `app.authProviders()` arma el registro (jwt y apikey llegan con T-27 y T-31). `examples/echo/openapi.json` marca sus operaciones `x-gateway-auth: none` para que el e2e siga en 200 (antes el default `jwt` no se aplicaba). Atajo `ponytail:` en `catalog/routes.go`: `auth_type` sigue validándose contra el set fijo `jwt`/`apikey`/`none`, espejo de lo que registra `app` (catalog no puede importar auth: ciclo auth → routing → catalog).

- [x] **T-26** — Filtros de headers y anti-suplantación · S
  - Qué: borrar `X-User-ID`/`X-User-Scopes` entrantes; filtros `InjectUserHeaders`, `AddRequestHeader`, `RemoveRequestHeader` en orden; nombre desconocido ignorado.
  - Cubre: HU-11 (CA-11.1 a CA-11.4)
  - Archivos: `internal/gateway/filters.go`, tests
  - Hecho cuando: tests por CA con upstream falso que registra los headers.
  - Depende de: T-25
  - Nota: `routing/filters.go`: `NewTable` decodifica `routes.filters` una vez por recarga (`Route.RequestFilters()`, args solo de texto; un JSON ilegible = sin filtros, no tumba la recarga). `gateway/filters.go`: `applyFilters` corre en el `Rewrite` sobre los headers de salida, antes de los `X-Forwarded-*` (fuente §4.8: "la copia filtrada, más…"): borra `X-User-ID`/`X-User-Scopes` del cliente siempre (también en rutas `none` y sin filtros) y aplica en orden `AddRequestHeader` (`Set`), `RemoveRequestHeader` y `InjectUserHeaders` (solo con identidad en el contexto). Supuestos: `X-User-Scopes` lleva los scopes separados por espacio (como el claim `scope`); un `AddRequestHeader` con nombre que no es token o valor con caracteres de control se ignora (si no, el transport fallaría la request entera); args faltantes = filtro ignorado. Dependencia de test nueva: `google/go-cmp` v0.7.0 (prevista en §2). Sin atajos `ponytail:`.

- [x] **T-27** — JWT con secreto HMAC · M
  - Qué: proveedor `jwt` con `golang-jwt/jwt/v5`: `WithValidMethods`, `exp` obligatorio, leeway 60 s, `iss`/`aud` opcionales solo con HMAC (C-02), `scopes`/`scope`, mensajes 401 de CA-08.4/08.5.
  - Cubre: HU-08 (CA-08.1, CA-08.4, CA-08.5, CA-08.6)
  - Archivos: `internal/auth/jwt.go`, `jwt_test.go`
  - Hecho cuando: tests de tabla con reloj inyectable (59 s / 61 s, `none`, firma mala, `nbf`, `iss`, `aud`).
  - Depende de: T-25
  - Nota: `auth/jwt.go`: `NewJWT(JWTConfig{Secret, Issuer, Audience, Now})` con `golang-jwt/jwt/v5` v5.3.1 (verificado en su código): `WithValidMethods([HS256])` (rechaza `none` y HS384/HS512), `WithExpirationRequired`, `WithLeeway(60s)`, `WithTimeFunc(now)`; `WithIssuer`/`WithAudience` solo si están configurados (CA-08.6; la librería exige el claim cuando se configura). Claims propios: `scopes` (lista) gana sobre `scope` (texto, `strings.Fields`); `scopes` que no es lista → token inválido. Cualquier fallo → 401 `unauthorized: invalid token` sin detalle. `bearerToken` (CA-08.4) queda para el JWKS. Supuesto: un token sin `sub` es inválido (no hay usuario para identidad ni rate limit). `app.authProviders(cfg)` registra `jwt` con `JWT_SECRET`. Sin atajos `ponytail:`.

- [x] **T-28** — JWKS con caché · M
  - Qué: descarga con timeout 5 s, caché 10 min, refresco forzado por `kid` desconocido como máximo 1/min con `singleflight`, parseo RSA/EC con stdlib, claves anteriores ante fallo, 401 si nunca se descargó; no afecta arranque ni `/readyz`. Con JWKS, `iss` y `aud` siempre exigidos (C-02).
  - Cubre: HU-08 (CA-08.2, CA-08.3, CA-08.5 con JWKS, CA-08.7)
  - Archivos: `internal/auth/jwks.go`, `jwks_test.go`
  - Hecho cuando: tests con `httptest.NewTLSServer` y reloj inyectable para refresco, `kid` desconocido, límite por minuto, JWKS caído y token sin `iss` o sin `aud` → 401.
  - Depende de: T-27
  - Nota: nunca escribir `JWT_JWKS_URL` en logs (ni en errores que terminen en logs) con usuario y contraseña: se enmascaran los dos. `URL.Redacted()` solo enmascara la contraseña, así que hace falta reemplazar `User` entero; el `url.Error` de `http.Client` tampoco oculta el usuario. Test: URL con `user:pass@` y JWKS caído → el log no contiene ni `user` ni `pass` (RNF-07).
  - Nota: `auth/jwks.go`: `NewJWKS(JWKSConfig{URL, Client, Now, Log, Timeout})` descarga recién con el primer token (arranque y `/readyz` no dependen, S-07). `Key(ctx, kid)`: camino rápido con `RWMutex` si la clave existe y tiene < 10 min; si no, un mutex de refresco (un solo download a la vez y los que esperan reusan el resultado: hace lo de `singleflight` sin sumar la dependencia) y se descarga solo si pasó ≥ 1 min desde el último intento, exitoso o no (cubre "kid desconocido como máximo 1/min" y evita martillar un JWKS caído). Timeout 5 s con contexto propio (`WithoutCancel`), body ≤ 1 MB, claves RSA y EC P-256 parseadas con stdlib (`ecdsa.ParseUncompressedPublicKey` rechaza puntos fuera de la curva), se ignoran `use` ≠ `sig` y otros tipos. Fallo → log ERROR y siguen las claves anteriores; sin claves nunca → 401 `invalid token`. Redirecciones solo a `https`. Logs: `redactURL` deja esquema, host y path y se loguea `url.Error.Err` (no el `url.Error`, que cita el usuario); test con `user:pass@` y query. `NewJWT` con `Keys` fija `RS256`+`ES256` y elige la clave por `kid`; `iss`/`aud` siempre con JWKS (los garantiza `config`, CA-27.9). `app.authProviders(cfg, log)`: JWKS gana sobre el secreto. Sin atajos `ponytail:`.

- [x] **T-29** — Cliente Redis con arranque degradado · S · [P]
  - Qué: `platform/redisx`: cliente con timeout de 50 ms por operación en el camino caliente; en `app`, si Redis no responde al arrancar, log ERROR y reconexión en segundo plano.
  - Cubre: HU-26 (CA-26.2), HU-32 (CA-32.4)
  - Archivos: `internal/platform/redisx/client.go`, `internal/app/app.go`, tests de integración
  - Hecho cuando: integración con Redis detenido: el proceso arranca, `/readyz` 200 y, al levantar Redis, se conecta.
  - Depende de: Fase 2
  - Nota: `platform/redisx/client.go`: `New(addr, pass)` con dial, lectura, escritura y espera del pool en `HotTimeout` = 50 ms, sin reintentos (`MaxRetries: -1`, `DialerRetries: 1`) y `ContextTimeoutEnabled` (opciones verificadas en el código de go-redis v9.23.0): con Redis colgado una operación termina en ~50 ms (test con un socket que no responde). `Connect` hace un ping y, si falla, log ERROR; `Reconnect` reintenta con backoff 100 ms → 2 s hasta que responde (log INFO `redis connected`) o termina el contexto; el cliente ya reconecta solo en el comando siguiente, así que esto solo avisa. `app.run`: Redis después de las migraciones y antes de la tabla (CA-26.1); la goroutine de reconexión vive en un contexto que se cancela al salir de `run`. Integración (Postgres real + miniredis levantado después en la misma dirección): arranca con Redis caído, `/readyz` 200 y luego se conecta. `testConfig` apunta Redis a un puerto libre. Dependencias nuevas: `redis/go-redis/v9` v9.23.0 y `alicebob/miniredis/v2` v2.40.0 (tests), previstas en §2. Sin atajos `ponytail:`.

- [x] **T-30** — API keys: crear, listar y revocar · M
  - Qué: `apikeys`: `gw_` + 64 hex de `crypto/rand`, SHA-256 en la base, validaciones, listado sin clave ni hash, revocación con borrado de caché `apikey:<hash>`; endpoints en `admin` con auditoría sin secretos.
  - Cubre: HU-21 (CA-21.1 a CA-21.4)
  - Archivos: `internal/apikeys/{key.go,repo.go,service.go}`, `internal/admin/apikeys.go`, tests de integración
  - Hecho cuando: tests de integración por CA; la auditoría no contiene la clave ni el hash.
  - Depende de: T-29
  - Nota: `apikeys/key.go`: `generate` (`gw_` + hex de 32 bytes de `crypto/rand`), `Hash` (SHA-256 hex), `CacheKey` (`apikey:<hash>`). `apikeys/store.go`: `Store{DB, Cache redis.Cmdable, Now, Log}`, `Key` (vista de listado sin clave ni hash, fechas UTC), `ErrInvalid`/`ErrNotFound`, `invalidateCache` (un error de Redis se loguea en ERROR y la operación sigue: el cambio ya está guardado y la entrada vence en 60 s). `apikeys/service.go`: `Create` (valida y guarda el hash con su auditoría `apikey.create` en la misma transacción; `after` sin `key_hash`), `List` (`json_agg` por `created_at DESC`, `[]` vacío), `Revoke` (`FOR UPDATE`, `is_active = false`, auditoría `apikey.revoke` con `before`/`after`, borra la caché después del commit). Admin: `Deps.APIKeys`, `POST/GET/DELETE /gateway/apikeys` (sin recarga de tabla: las claves no están en ella); 404 `api key not found` también con id mal formado. Supuestos (la spec solo dice 400): falta `name` → `invalid request body`; `invalid service_id` (formato o inexistente, por FK 23503), `invalid expires_at: must be in the future` (también igual a ahora), `invalid rate_limit_rpm`, scope vacío → `invalid scopes`; revocar una ya revocada vuelve a dar 200. Auditar los 400/401/403 es de T-44. `app` arma el cliente Redis antes del servidor de administración (conecta perezoso) y le pasa el `Store`. Sin atajos `ponytail:`. Observación: en una corrida de toda la integración en paralelo falló una vez `routing` (no se reprodujo en 10 corridas; probable p99 de RNF-01 bajo carga), ajeno a esta tarea.

- [x] **T-31** — API keys en el pipeline · M
  - Qué: proveedor `apikey`: `X-API-Key` o `?api_key=` (se quita de la query), caché 60 s (incluye "no existe"), fallback a la base con Redis caído, motivos 401, restricción por `service_id` (403 antes que scopes), `last_used_at` en segundo plano (timeout 2 s).
  - Cubre: HU-09 (CA-09.1 a CA-09.9)
  - Archivos: `internal/apikeys/lookup.go`, `internal/auth/apikey.go`, tests (miniredis + integración)
  - Hecho cuando: tests por CA, incluido TTL con `FastForward`, Redis detenido y revocación con efecto inmediato.
  - Depende de: T-25, T-30
  - Nota: `apikeys/lookup.go`: `Lookup(ctx, hash)` lee `apikey:<hash>` de Redis; si no está (o Redis falla) va a la base por `key_hash` y cachea el `Record` 60 s (`config.APIKeyCacheTTL`), también el "no existe" (`found:false`); un error de Redis se saltea (RN-03) y se loguea solo en la transición (ERROR al caer, INFO al volver: campo `cacheDown` del `Store`), un error de la base es error. `Touch` escribe `last_used_at` en una goroutine con contexto propio de 2 s (`WithoutCancel`), sin hacer esperar la respuesta (test con la fila bloqueada por otra transacción). `auth/apikey.go`: `NewAPIKey(KeyLookup, now)`; `X-API-Key` gana sobre `?api_key=`; orden: falta → no existe → revocada → vencida (`expires_at` ≤ ahora) → servicio de la clave ≠ servicio de la ruta (403, antes que scopes, S-12) → scopes; recién ahí `Touch` (supuesto: un 403 por scopes no es "uso exitoso", por eso el proveedor chequea los scopes también y el registro los vuelve a chequear sin costo). Identidad `apikey:<name>` con `APIKeyID` y `KeyRPM`. `gateway/proxy.go`: en rutas `apikey` el `Rewrite` saca todo `api_key` de la query (también `api%5Fkey`) dejando el resto byte a byte (`withoutParam`). `auth` exporta `JWT`/`APIKey`/`None` para que `gateway` no importe `catalog` (depguard). `app` registra `apikey` con el `Store`. Sugerencia fuera de alcance: el header `X-API-Key` sí llega al upstream (la spec solo pide quitar el parámetro de la query). Sin atajos `ponytail:`.

- [x] **T-32** — Rotación de API keys · S
  - Qué: `POST /gateway/apikeys/{id}/rotate` con `grace_seconds`, copia de atributos, `rotated_from`, vencimiento de la vieja e invalidación de su caché.
  - Cubre: HU-22 (CA-22.1 a CA-22.4)
  - Archivos: `internal/apikeys/rotate.go`, `internal/admin/apikeys.go`, tests
  - Hecho cuando: con `grace_seconds = 60` y reloj inyectable, ambas pasan a los 59 s y la vieja da 401 `API key is expired` a los 61 s.
  - Depende de: T-31
  - Nota: `apikeys/rotate.go`: `Rotate(ctx, id, graceSeconds, …)` en una transacción: `FOR UPDATE` de la vieja solo si `is_active` (revocada o inexistente → 404 `api key not found`, CA-22.3), `INSERT … SELECT` que copia nombre, scopes, servicio, límite y vencimiento con `rotated_from`, y `expires_at = least(expires_at, ahora + grace)` en la vieja (`least` ignora NULL: CA-22.2); auditoría `apikey.rotate` con `before` y `after = {old, new}` sin hashes; después del commit borra la caché de la vieja. `ahora` es `Store.Now`, el mismo reloj del proveedor, así CA-22.4 se prueba con reloj inyectable + `FastForward` de miniredis (59 s pasan las dos; 61 s la vieja da `API key is expired`). Admin: `POST /gateway/apikeys/{id}/rotate` con body opcional (`decodeOptional`: vacío = default 86400 s; 413 y 400 como el resto). Supuesto: `grace_seconds` negativo → 400 `invalid grace_seconds`; 0 vale (vence ya). README: sección de autenticación (tipos de `auth_type`, API keys, CORS). Sin atajos `ponytail:`.

## Fase 4 · Resiliencia

- [x] **T-33** — Métricas base · M · [P]
  - Qué: registro propio con las 9 métricas de fuente §11.2, colectores Go y de proceso, buckets de CA-29.3, `/metrics` en admin (sin `register`), `service = unknown`, `gateway_config_version` desde el Reloader.
  - Cubre: HU-29 (CA-29.1, CA-29.2, CA-29.3, CA-29.6)
  - Archivos: `internal/obs/metrics.go`, `internal/admin/metrics.go`, `internal/gateway/logging.go`, tests
  - Hecho cuando: test que raspa `/metrics` y verifica nombres, etiquetas y buckets; `/metrics` en 8080 da 404; integración con 2 instancias: versiones distintas antes de recargar e iguales después.
  - Depende de: Fase 3
  - Nota: `obs/metrics.go`: `NewMetrics(config func() (version, routes))` con registro propio (`client_golang` v1.25.0, verificado en su código): `gateway_requests_total`, `gateway_request_duration_ms` (buckets de CA-29.3, en ms), `gateway_upstream_errors_total` (constantes `Reason*`), `gateway_retries_total`, `gateway_ratelimit_store_errors_total` y los gauges `gateway_active_routes`/`gateway_config_version` leídos al raspar; colectores Go y de proceso. Supuesto: un método fuera de los estándar se etiqueta `other` (si no, un cliente crea series a voluntad). `gateway/logging.go` cuenta cada request una vez con el servicio que deja RouteMatch en un `reqState` del contexto (`unknown` sin ruta). Admin: `Deps.Metrics` en `GET /metrics` detrás de los roles (no hizo falta `admin/metrics.go`: es una línea en `server.go`). `app.newMetrics` lee el `Reloader` (`Table.Len` nuevo). Los gauges del breaker y de salud llegan con T-40 y T-42. Integración CA-29.6 con dos `Reloader` sobre la misma base. Imagen 6,4 MB. Sin atajos `ponytail:`.

- [x] **T-34** — Rate limit: ventana deslizante en Redis · M · [P]
  - Qué: `ratelimit.Limiter` con script Lua (ZSET por clave, ambos límites en un `EVALSHA`, hora del gateway), cálculo de `Retry-After` y de cupo restante.
  - Cubre: HU-12 (CA-12.1, CA-12.2, CA-12.3, CA-12.5)
  - Archivos: `internal/ratelimit/{sliding_window.lua,limiter.go}`, tests (miniredis + integración)
  - Hecho cuando: test de 60 requests en 0–59 s, 429 en 59,9 s y paso en 60,1 s; integración con 2 limitadores contra el mismo Redis.
  - Depende de: Fase 3
  - Nota: `ratelimit/sliding_window.lua` (embebido, `redis.NewScript` → `EVALSHA` con caída a `EVAL`): por cada clave borra lo que tiene score ≤ ahora − 60 s, cuenta y lee el más viejo; solo si ninguna está llena agrega la request a todas con `PEXPIRE` 60 s (una rechazada no consume cupo). `Limiter.Allow(ctx, now, reqID, limits...)`: los límites ≤ 0 no van a Redis (sin límites no hay viaje); `Decision` trae `Limit`/`Remaining`/`Reset` del límite con menos cupo (CA-12.6) y `RetryAfter` = el mayor tiempo hasta que salga la más vieja entre los límites llenos. Claves `RouteKey`/`ConsumerKey` (§6). El member lleva `ms-reqID-` + `crypto/rand.Text()`: con solo el request id (que puede venir del cliente) dos requests iguales pisarían su entrada y el límite se esquivaría. Integración con Redis 8 real (`platform/redisx/redistest`, testcontainers genérico): 61 requests concurrentes por 2 limitadores → 60 pasan. Sin atajos `ponytail:`.

- [x] **T-35** — Rate limit: etapa del pipeline · M
  - Qué: etapa RateLimit: cliente por `user_id` o IP (`TRUSTED_PROXIES`), límite de ruta + consumidor, headers `X-RateLimit-*` del más ajustado, 429 con `Retry-After`, falla abierta con métrica.
  - Cubre: HU-12 (CA-12.4, CA-12.5, CA-12.6, CA-12.7, CA-12.8)
  - Archivos: `internal/gateway/ratelimit.go`, tests
  - Hecho cuando: tests por CA; con Redis detenido pasa y `gateway_ratelimit_store_errors_total` sube 1.
  - Depende de: T-33, T-34
  - Nota: `gateway/ratelimit.go`: etapa entre Auth y Proxy (los filtros siguen en el `Rewrite`); cliente = `user_id` de la identidad o `httpx.ClientIP` con `TRUSTED_PROXIES` (CA-12.7); límite de ruta `rl:r:<route>:<cliente>` y, con API key de `rate_limit_rpm` > 0, `rl:k:<id>`, en un solo `Allow`. Sin límites no toca Redis ni agrega headers. Headers `X-RateLimit-*` en éxito y en 429 (+ `Retry-After`), en segundos redondeados hacia arriba. Supuesto: `X-RateLimit-Reset` = segundos hasta que salga la request más vieja de la ventana del límite más ajustado (la spec no fija el formato). Redis caído: pasa sin headers, `gateway_ratelimit_store_errors_total` +1 por request y log ERROR solo en la transición (INFO al volver, como T-31). `Options.RateLimiter` (nil = sin etapa) y `Options.Now`. Sin atajos `ponytail:`.

- [x] **T-36** — Circuit breaker por servicio · S · [P]
  - Qué: `resilience.Breakers` en memoria: cerrado/abierto/semiabierto con una sola prueba, cooldown desde el último fallo, parámetros que cambian en caliente.
  - Cubre: HU-14 (CA-14.1, CA-14.2, CA-14.3, CA-14.4, CA-14.6)
  - Archivos: `internal/resilience/breaker.go`, `breaker_test.go`
  - Hecho cuando: tests con reloj inyectable de cada transición y de concurrencia en semiabierto con `-race`.
  - Depende de: Fase 3
  - Nota: `resilience/breaker.go`: `NewBreakers(now)`, `Allow(serviceID, BreakerParams) (done func(Outcome), error)` con `ErrOpen`, `State(serviceID)` (0/1/2 para el gauge). Cooldown medido desde el último fallo; en semiabierto una sola prueba (`probing`). Cada transición sube una generación y los `done` de requests dejadas pasar antes se ignoran (un éxito viejo no cierra un circuito que otro abrió). Cambio de detalle sobre §7.2: `done` recibe `Outcome` (`Success`, `Failure`, `Abandoned`) en vez de `bool`: si el cliente se va, no cuenta ni como fallo (un cliente no puede abrir el circuito cancelando requests) ni como éxito, y una prueba abandonada libera el lugar para la siguiente. Supuesto: `cb_max_failures = 0` desactiva el breaker. Sin atajos `ponytail:`.

- [x] **T-37** — Expulsión pasiva y presupuesto de reintentos · S · [P]
  - Qué: `resilience.Ejector` (5 errores consecutivos → fuera 30 s) y `Budgets` (20 % de requests en 10 s por servicio).
  - Cubre: HU-03 (CA-03.2 unitario), HU-13 (CA-13.8 unitario)
  - Archivos: `internal/resilience/{ejector.go,budget.go}`, tests
  - Hecho cuando: tests con reloj inyectable: vuelve a los 30 s exactos; con 100 requests y 20 reintentos, `TryRetry` da false.
  - Depende de: Fase 3
  - Nota: `resilience/ejector.go`: `Report(instance, ok)` cuenta errores consecutivos (red, timeout o 5xx los decide quien llama); el 5.º expulsa 30 s y reinicia la cuenta; `Ejected` vuelve a dar false a los 30 s exactos. `resilience/budget.go`: `Request` una vez por request de cliente y `TryRetry` gasta un reintento solo si `reintentos + 1 ≤ 20 % de las requests` de los últimos 10 s (100 requests → 20 reintentos, el 21.º no). Atajo `ponytail:` en `budget.go`: la ventana son 10 cubetas de 1 s (se mueve de a segundos enteros) en vez de timestamps exactos, para no guardar memoria por request.

- [x] **T-38** — Balanceo entre instancias · M
  - Qué: `Transport` propio: round-robin sobre instancias sanas (no expulsadas), todas si ninguna está sana, otra instancia en el reintento, `upstream_url` si la lista está vacía, timeout por intento (`≤ 0` → 5 s).
  - Cubre: HU-03 (CA-03.1 a CA-03.5), HU-13 (CA-13.7)
  - Archivos: `internal/gateway/{transport.go,balancer.go}`, tests
  - Hecho cuando: tests con 3 `httptest.Server` por CA.
  - Depende de: T-37
  - Nota: `gateway/transport.go`: el `ReverseProxy` usa un `transport` propio sobre el pool de RNF-10 (`Options.Upstream` lo reemplaza en tests). El `Rewrite` deja solo el path; cada intento hace `ProxyRequest.SetURL` con la instancia elegida (base path y query de la instancia incluidos, como antes). Timeout por intento (`timeout_ms`, ≤ 0 → 5 s) con un timer que cubre también el body; en un 101 solo cubre el handshake (para T-43). Cada intento informa al `Ejector` (red, timeout o 5xx = error), salvo si el cliente se fue. `gateway/balancer.go`: round-robin por id de ruta sobre las instancias en rotación; si no hay ninguna, sobre todas (CA-03.3); `pick(route, avoid)` evita la que falló si hay otra (CA-03.4, probado en unitario: los reintentos llegan con T-39). `Options.Ejector`. Sin atajos `ponytail:`.

- [x] **T-39** — Reintentos, plazo total y tope de body · M
  - Qué: reintentos ante red/timeout/502/503/504 con backoff 50/100 ms, regla de idempotencia con `httptrace.WroteHeaders`, body guardado solo si ≤ 1 MB (`retryBodyMaxBytes`, D-23) y `GetBody`, streaming en el resto, presupuesto, `REQUEST_DEADLINE_MS` → 504, 502 `upstream unavailable`.
  - Cubre: HU-13 (CA-13.1 a CA-13.6, CA-13.8, CA-13.9, CA-13.10)
  - Archivos: `internal/gateway/{transport.go,retry.go}`, tests
  - Hecho cuando: tests por CA, incluidos 1 048 576 bytes (reintenta), 1 048 577 bytes (un intento) y chunked (un intento, streaming verificado sin leer entero).
  - Depende de: T-38
  - Nota: `gateway/transport.go`: `RoundTrip` abre el plazo total (`Options.RequestDeadline` = `REQUEST_DEADLINE_MS`, cubre también la lectura del body) y `attempts` corre hasta `retry_count + 1` intentos. El body se guarda (y se reenvía con `GetBody`) solo si `retry_count > 0` y `Content-Length` está entre 1 y 1 048 576; sin body se reintenta; > 1 MB o chunked → un intento en streaming (D-23). Se reintenta ante error de red/timeout o 502/503/504; un método no idempotente solo si falló antes de `httptrace.WroteHeaders`. Agotados → 502 `upstream unavailable`; plazo agotado (en un intento o en la espera) o sin tiempo para empezar otro → 504 `gateway timeout`; backoff 50 ms × 2ⁿ, otra instancia en cada reintento (`pick(route, avoid)`), `gateway_retries_total` por reintento hecho. Sin presupuesto se devuelve el resultado de ese intento tal cual (CA-13.8: un 503 llega como 503). Tests de tiempos con `synctest` y un `RoundTripper` falso (sin sockets); 1 MB + 1, chunked con streaming verificado y body idéntico por intento con servidores reales. **Supuesto a confirmar:** el presupuesto permite siempre al menos 10 reintentos por ventana de 10 s (`budgetMinRetries` en `resilience/budget.go`); con el 20 % solo, un servicio con poco tráfico no reintentaría nunca y CA-13.1 fallaría; 10 ≤ 20 mantiene CA-13.8. Sin atajos `ponytail:` nuevos.

- [x] **T-40** — Breaker en el proxy y métricas de fallo · M
  - Qué: consultar el breaker por intento (503 `service unavailable` si está abierto), definir fallo según RN-11, breaker compartido por servicio, etiqueta `reason` y gauge del breaker.
  - Cubre: HU-14 (CA-14.1 de punta a punta, CA-14.5, CA-14.7), HU-29 (CA-29.4, CA-29.5 parte breaker)
  - Archivos: `internal/gateway/{transport.go,proxy.go}`, `internal/obs/collector.go`, tests
  - Hecho cuando: un test por cada `reason` (`timeout`, `connection`, `5xx`, `circuit_open`, `deadline`); 3 + 2 fallos en dos rutas abren el circuito.
  - Depende de: T-33, T-36, T-39
  - Nota: `transport.RoundTrip` pide permiso al breaker del servicio una vez por request (abierto → 503 `service unavailable` sin llamar al upstream) y le informa el resultado final según RN-11 (`outcome`: intentos agotados o 5xx final = fallo, < 500 = éxito, cliente que se fue = `Abandoned`); antes de cada reintento vuelve a mirar `State` y corta con 503 si otra request lo abrió. Así una request con 3 intentos fallidos suma un solo fallo. `gateway_upstream_errors_total` por intento fallido (`timeout`, `connection`, `5xx`) y una vez por request cortada (`deadline`, `circuit_open`). `obs/collector.go`: `Metrics.Watch(Sources)` con `gateway_circuit_breaker_state` y `gateway_upstream_healthy` calculados al raspar; `gateway.Sources(tables, opts)` recorre los servicios e instancias de la tabla actual (`Table.Entries` nuevo), así no quedan series viejas; por ahora "en rotación" = no expulsada (T-42 suma la salud). `app` crea `Breakers`, `Ejector` y `Budgets` y los comparte con `Sources`. Sin atajos `ponytail:`.

- [x] **T-41** — Health poller: lock y chequeos · M · [P]
  - Qué: `health.Poller` cada 30 s con lock `lock:health-poller` (45 s, renovado), unión de instancias por servicio, GET en paralelo con timeout 5 s, conteo en `health:instances`, `pg_notify('gateway_health')`, se detiene con el contexto; sin Redis no corre.
  - Cubre: HU-15 (CA-15.1, CA-15.2, CA-15.5, CA-15.7, CA-15.8)
  - Archivos: `internal/health/{poller.go,store.go}`, tests (`synctest` + integración)
  - Hecho cuando: integración con 2 pollers: uno chequea y el otro toma el lock al vencer; apagado sin chequeos a medio hacer.
  - Depende de: T-29
  - Nota: `catalog/health.go`: `HealthTargets` lista los servicios activos o inactivos por salud con la unión sin repetir de los `upstream_urls` de sus rutas (sin rutas, su `upstream_url`). `health/store.go`: `health:instances` (HASH url → `{fails, healthy, checked_at}`) y `lock:health-poller` con un Lua que renueva si el token es el propio o toma el lock libre (`SET NX PX`). `health/poller.go`: `Poller.Run` hace una ronda al arrancar y después cada 30 s; `Cycle` sin lock (u otro dueño) no chequea; GET a `<instancia><health_path>` en paralelo, cliente de 5 s sin seguir redirecciones (sano = < 500); si el contexto termina a mitad de la ronda no guarda nada y `Run` vuelve recién cuando terminaron sus goroutines (CA-15.7). Fallos consecutivos por instancia, `healthy = fails < umbral`, log WARN con `status` (o `unreachable`), `fails` y `threshold`, INFO al recuperarse; guarda, `pg_notify('gateway_health')` y llama a `Apply` (T-42). Supuesto: `health_fail_threshold = 0` nunca saca una instancia. El token del lock es por proceso y no se libera al apagar: el otro lo toma al vencer (45 s), como dice CA-15.5. `app` lo arranca después de Redis y antes de la tabla, y lo espera al salir. Tests con `synctest` (store y HTTP falsos) e integración con Postgres + Redis reales y 2 pollers (intervalos reducidos, S-01). Sin atajos `ponytail:`.

- [x] **T-42** — Salud aplicada al tráfico · M
  - Qué: desactivar el servicio (`health`) cuando todas sus instancias superan el umbral y reactivarlo solo; auditoría `health-poller` y logs WARN; snapshot local (aviso + cada 30 s) usado por el balanceo; gauge `gateway_upstream_healthy`.
  - Cubre: HU-15 (CA-15.3, CA-15.4, CA-15.6), HU-03 (CA-03.6, CA-03.7), HU-29 (CA-29.5 parte salud)
  - Archivos: `internal/health/{apply.go,snapshot.go}`, `internal/gateway/balancer.go`, tests de integración
  - Hecho cuando: integración: instancia en umbral excluida en otra instancia del gateway; un solo fallo no la excluye; `manual` no se reactiva.
  - Depende de: T-38, T-41
  - Nota: `catalog/health.go`: `HealthDeactivate`/`HealthActivate` (actor `health-poller`, acciones `service.health_deactivate`/`service.health_activate`) con la escritura habitual (lock, cambio, versión + aviso, auditoría) y solo si el servicio sigue en el estado esperado: una escritura del admin en el medio gana (activar exige `deactivated_by = 'health'`, así uno manual no vuelve, RN-07). `health/apply.go`: `Apply` desactiva un servicio activo con todas sus instancias en el umbral y reactiva uno inactivo por salud cuando alguna instancia pasó el chequeo de esa ronda; logs WARN/INFO y un request id aleatorio para la fila de auditoría. `health/snapshot.go`: copia local de `health:instances` (`atomic.Pointer`), sin dato = sana; si Redis falla queda la última (S-09). `app.watchHealth`: copia en cada aviso `gateway_health`, al (re)conectar el listener y cada 30 s, log ERROR/INFO solo en la transición. `gateway.Options.Health` (`HealthView`): fuera del balanceo si está expulsada o pasó el umbral (S-20); el mismo criterio da `gateway_upstream_healthy`. Integración en `app` con Postgres + Redis reales: un fallo no la saca, tres sí (en la otra instancia), todas caídas → 404 y auditoría, una sana → vuelve, manual no se reactiva. Sin atajos `ponytail:`.

- [x] **T-43** — Proxy de WebSocket · M
  - Qué: upgrade por `ReverseProxy` (headers `Sec-WebSocket-*`, `wss` con upstream `https`), 502 `websocket proxy failed` + fallo al breaker, sin timeout de escritura, registro de conexiones tomadas para el apagado.
  - Cubre: HU-05 (CA-05.1 a CA-05.6), HU-28 (CA-28.5 parte WebSocket)
  - Archivos: `internal/gateway/{websocket.go,hijack.go}`, tests; ruta WS en `examples/echo`
  - Hecho cuando: tests con un upstream WS falso (eco bidireccional, handshake fallido, TLS, conexión que supera 1 s de timeout de escritura y sigue abierta); el log registra 101.
  - Depende de: T-40
  - Nota: `gateway/websocket.go`: `isWebSocket` (fuente §6.5) y `transport.webSocket`: un solo intento por el mismo breaker y balanceo, sin reintentos ni `REQUEST_DEADLINE_MS`; `timeout_ms` solo hasta el 101 (RN-26); el body del 101 sigue siendo `io.ReadWriteCloser` para el `ReverseProxy`. Handshake fallido (error o respuesta a la que el proxy no puede cambiar) → 502 `websocket proxy failed` y fallo al breaker; circuito abierto → 503 como cualquier request (CA-05.3). No hizo falta tocar los deadlines del servidor: `net/http` los limpia al hacer hijack (`server.go`, `hijackLocked`), y el test con `WriteTimeout` de 1 s pasa abierto a los 1,5 s. `gateway/hijack.go`: `Hijacked` registra las conexiones tomadas (el `statusWriter` las envuelve al hacer hijack y salen al cerrarse) y `CloseAll` las cierra; `app` lo pasa y llama a `CloseAll` al salir (el plazo de 15 s es de T-47). `examples/echo`: `/ws` con un eco mínimo de RFC 6455 (sin dependencias, frames ≤ 1 MB) y su operación en el OpenAPI. README: sección de resiliencia y métricas. Sin atajos `ponytail:`.

## Fase 5 · Auditoría y operación

- [x] **T-44** — Auditoría: rechazos y consulta · M · [P]
  - Qué: auditar escrituras rechazadas (401 `anonymous`, 403 con rol, 400) desde el middleware; `GET /gateway/audit` con filtros, cursor `base64url(at:id)`, `limit` 100 / tope 1000; revisar que toda escritura audite sin secretos.
  - Cubre: HU-23 (CA-23.1 a CA-23.5)
  - Archivos: `internal/audit/{query.go,cursor.go}`, `internal/admin/{audit.go,roles.go}`, tests de integración
  - Hecho cuando: tests de integración de cada filtro, paginación hasta `next_cursor = null`, `limit` inválido, filas conservadas tras borrar un servicio y una prueba por cada acción de §7.3.
  - Depende de: Fase 4
  - Nota: `admin/audit.go`: la tabla `writes` (patrón → acción de §7.3) registra los handlers de escritura y, en el mux de afuera, los envuelve con `auditRejected` antes del chequeo de roles, así un 401/403 sabe su acción y su `target` (`{id}` o `{name}`); si el handler respondió 400, 401 o 403 inserta una fila `denied` con el actor (`anonymous` sin token válido; si no, el rol, que se vuelve a resolver con `Tokens.authenticate`, extraído de `requireRole`) antes de devolver la respuesta. `audit.Store` (`Write` sin transacción, `Query`) y `audit.Write` acepta `Querier` (tx o pool). `GET /gateway/audit`: filtros armados con parámetros, orden `(at DESC, id DESC)`, cursor `base64url(at_unix_nanos:id)` con fila de comparación `(at, id) < (…)`, `limit + 1` para saber si hay página siguiente; `Deps.Audit` (nil = sin auditoría de rechazos ni endpoint). Supuestos: `from`/`to` en RFC 3339 (una fecha sola da 400) e inclusivos; `limit` ≤ 0 → 400 `invalid limit`; textos 400 `invalid from|to|limit|cursor`; 404, 409, 413 y 5xx sin commit no dejan fila (la tarea pide 401/403/400; el 500 `table rebuild failed` ya queda en `error`). Sin atajos `ponytail:`.

- [x] **T-45** — Logs completos · S · [P]
  - Qué: una línea `request` con todos los campos de CA-28.1, path sin query, nivel por status, eventos de ciclo de vida, administración y poller.
  - Cubre: HU-28 (CA-28.1, CA-28.2, CA-28.3, CA-28.5 parte streaming, CA-28.6)
  - Archivos: `internal/gateway/logging.go`, `internal/obs/log.go`, tests
  - Hecho cuando: tests que capturan el JSON: una línea por request (RNF-12), sin `api_key`, niveles correctos y eventos presentes.
  - Depende de: Fase 4
  - Nota: `gateway/logging.go`: `reqState` suma `upstream` (instancia del último intento, la pone `transport.attempt`) y `userID` (la etapa Auth); `stateOf(ctx)` evita chequeos en cada etapa. La línea `request` sale con `LogAttrs` al nivel de `levelOf(status)` (5xx ERROR, 4xx WARN, resto INFO) y solo agrega `service`, `upstream` y `user_id` si se conocen; `trace_id` llega con T-46. El streaming ya funcionaba (`statusWriter` con `Flush`/`Unwrap`): el test lo prueba con un 207 y un primer fragmento que llega antes del fin. Administración: el envoltorio por escritura de T-44 pasa a `trackWrite` y loguea INFO `admin write` (acción, `target`, actor, status) o WARN `admin write rejected` (400/401/403); `setTarget` da el nombre en `register` y el id en las altas. Ciclo de vida: `gateway started` (ya estaba), `gateway shutting down` y `gateway stopped`; el poller ya logueaba fallos y recuperaciones (T-41/T-42). `obs/log.go` no cambió (JSON a INFO, sin DEBUG). Ajuste de test: `TestCA_17_9` lee la primera línea del log, porque ahora la sigue la de `admin write`. Sin atajos `ponytail:`.

- [x] **T-46** — Trazas OpenTelemetry · M · [P]
  - Qué: `otlptracehttp` + `ParentBased(TraceIDRatioBased)`, propagador W3C, spans raíz/Auth/RateLimit/intento, `traceparent` al upstream, `trace_id` en el log; sin endpoint no hay trazas.
  - Cubre: HU-31 (CA-31.1 a CA-31.4)
  - Archivos: `internal/obs/trace.go`, `internal/gateway/*.go`, tests con exportador en memoria
  - Hecho cuando: tests de muestreo (1, 0, `traceparent` respetado), spans esperados y header propagado; `make build` sigue < 20 MB.
  - Depende de: Fase 4
  - Nota: dependencias `go.opentelemetry.io/otel` (+ `sdk`, `trace`) v1.47.0, la última estable, revisadas en su código. `obs/trace.go`: `NewTracing(endpoint, ratio)`; vacío → proveedor no-op (no genera ni exporta, CA-31.1); si no, `obs/otlp.go`, exportador propio OTLP/HTTP con codificación JSON a `<endpoint>/v1/traces` en lotes (`otlptracehttp` arrastraba gRPC y protobuf: binario de 29 MB y CI en rojo; probado contra un `otel/opentelemetry-collector` real), `Sampler` = `ParentBased(TraceIDRatioBased)`, recurso `service.name=api-gateway`; `Propagator` W3C. `gateway`: `Options.Tracing`; `logging` extrae el `traceparent` y abre el span raíz (servidor, método, path, status, servicio; ERROR en 5xx); las etapas abren hijos con el proveedor del span del contexto (`startSpan`, sin pasar tracers): `auth` (si la ruta no es `none`), `ratelimit` (si se consulta Redis) y `upstream` por intento (cliente, `gateway.instance`, status; termina al recibir los headers) que se inyecta como `traceparent` al servicio. `trace_id` en el log solo si el span graba. `app` lo arma y hace `Shutdown` con 5 s al salir. Supuestos: los spans de Auth y RateLimit solo existen cuando la etapa trabaja; sin muestrear igual se manda `traceparent` (flag 00) para que el servicio pueda sumarse al mismo id. Imagen 18,4 MB sin comprimir (`make build` mide ahora con `docker export`: con el store de containerd `docker save` da las capas comprimidas, y así se había medido mal 10,1 MB). Atajo `ponytail:` en `obs/otlp.go`: sin reintentos ni gzip; un lote fallido se descarta y el SDK reporta el error.


- [x] **T-47** — Apagado ordenado y timeouts de servidor · M · [P]
  - Qué: SIGTERM/SIGINT → `/readyz` 503 `shutting down`, `public.Shutdown` con 15 s, cierre de conexiones tomadas, luego poller, listener, admin y pools; timeouts 10/60/120 s y 5 s.
  - Cubre: HU-26 (CA-26.5, CA-26.6, CA-26.7), HU-32 (CA-32.3 `shutting down`)
  - Archivos: `internal/app/{app.go,shutdown.go}`, tests de integración
  - Hecho cuando: integración: request de 10 s termina bien, conexión nueva rechazada, admin responde durante el drenaje; a los 15 s se corta (RNF-06).
  - Depende de: Fase 4
  - Nota: `app/shutdown.go`: `publicServer` (lectura 10 s, escritura 60 s, inactividad 120 s) y `adminServer` (lectura 5 s) con constantes nuevas en `config`; `drain` marca `admin.Deps.ShuttingDown` (`/readyz` → 503 `shutting down`), hace `Shutdown` del público con `config.ShutdownGrace` (cierra el listener: conexión nueva rechazada) y, si vence, `Close`; las conexiones tomadas (`Hijacked.Track`, ahora exportado) tienen lo que queda del plazo y después `CloseAll`. El resto sale por los `defer` en orden RN-19: seguidores de salud y tabla → poller → trazas → `admin.Shutdown` (5 s) → pools. Poller, listener y snapshot corren sobre un contexto propio (`WithoutCancel`), así no se cortan con la señal antes del drenaje. `run` recibe `options{adminAddr, grace}` (S-01). Integración con la app entera: request de 10 s que termina bien con admin respondiendo y el público rechazando, y corte a 1 s de plazo; unitarios de `drain` con hijack. Atajo `ponytail:` en `drain`: espera las conexiones tomadas mirando `Len` cada 50 ms en vez de un aviso de `Hijacked`.


- [x] **T-48** — Prometheus y reglas de alerta · M · [P]
  - Qué: `deploy/prometheus/{prometheus.yml,alerts.yml,alerts_test.yml}` con las 10 alertas de fuente §11.3; Prometheus v3 en el compose (9091, token de lectura como secreto, 15 s); `make rules` y paso `promtool` en CI.
  - Cubre: HU-30 (CA-30.1 a CA-30.4), HU-33 (CA-33.2, parte de Prometheus)
  - Archivos: `deploy/prometheus/*`, `compose.yaml`, `Makefile`, `.github/workflows/ci.yml`
  - Hecho cuando: `make rules` pasa `check rules` y `test rules` (cada alerta dispara a su duración y no un intervalo antes); el target aparece `up` en la UI.
  - Depende de: Fase 4
  - Nota: `deploy/prometheus/`: `prometheus.yml` (15 s de raspado y evaluación, job `gateway`, `credentials_file` = secreto de compose `prometheus_token` desde `ADMIN_READONLY_TOKEN`), `alerts.yml` (las 10 de fuente §11.3, grupo cada 15 s) y `alerts_test.yml` (16 casos: cada alerta dispara a su duración y no 15 s antes, más casos bajo el umbral). Compose: `prom/prometheus:v3.15.0` (la última v3) en `127.0.0.1:9091`, y `ADMIN_READONLY_TOKEN` pasa a ser obligatorio en el compose (y en `.env.example`/README). `make rules`: `promtool check config` (valida también las reglas) y `test rules` en la misma imagen; job `rules` en CI. e2e: Prometheus ve el target `up` y carga las 10 reglas cada 15 s. Supuestos: latencia p99 > X = más del 1 % de las requests sobre el bucket `le="X"` (exacto en los bordes; `histogram_quantile` nunca pasa de 5000, así que `CriticalLatencyP99` no dispararía), con `le=~"X(\\.0+)?"` porque Prometheus 3 guarda `le="1000.0"` (verificado en el compose); `CircuitBreakerOpenLong` con estado ≠ 0 (abierto o semiabierto, que alterna en una caída larga); errores de upstream = `gateway_upstream_errors_total` / `gateway_requests_total` por servicio; `CanaryHighErrorRate` = 5xx / requests por servicio con `max(gateway_circuit_breaker_state) == 0`; `HighRateLimitRejections` suma los 429 de todas las instancias; un solo target (`gateway`): el `gateway-2` del perfil `multi` no se raspa (si no, `GatewayDown` dispararía sin el perfil). En esta nube `TestCA_33_1` (HTTPS a example.com) falla porque los contenedores no tienen salida a internet; el resto del e2e pasa. Sin atajos `ponytail:`.


## Fase 6 · Deseables

Cada una agrega su propia migración. Las dependencias entre ellas son solo por el orden de las migraciones y por los campos compartidos en `catalog`.

- [ ] **T-49** — Enrutamiento por host · M
  - Qué: migración con `routes.host`; validación (sin puerto ni `*`) en API y en `x-gateway-host`; filtro por host en `Lookup` y preferencia por host específico.
  - Cubre: HU-35 (CA-35.1 a CA-35.4)
  - Archivos: `internal/platform/db/migrations/00002_route_host.sql`, `internal/catalog/*`, `internal/routing/table.go`, tests
  - Hecho cuando: tests por CA en `routing` y validación en API (400) y registro (502).
  - Depende de: Fase 5

- [ ] **T-50** — Canary por header o cookie · M
  - Qué: migración con `canary_match`; validación en API y `x-gateway-canary-match`; selección según RN-02 (desde C-05, entre las rutas del mismo patrón).
  - Cubre: HU-34 (CA-34.1 a CA-34.5)
  - Archivos: `migrations/00003_canary_match.sql`, `internal/catalog/*`, `internal/routing/weight.go`, tests
  - Hecho cuando: tests por CA.
  - Depende de: T-49

- [ ] **T-51** — Listas de IPs por ruta · M
  - Qué: migración con `ip_allow`/`ip_deny` (`cidr[]`); validación con `netip.ParsePrefix`; etapa IPFilter entre RouteMatch y Auth.
  - Cubre: HU-39 (CA-39.1 a CA-39.5)
  - Archivos: `migrations/00004_route_ip_lists.sql`, `internal/catalog/*`, `internal/gateway/ipfilter.go`, tests
  - Hecho cuando: tests por CA, incluida IP detrás de proxy confiable.
  - Depende de: T-50

- [ ] **T-52** — Caché de respuestas · M
  - Qué: migración con `cache_enabled`; caché en Redis dentro de Proxy según CA-36.1–36.4 (clave con `Vary`, tope 1 MB), `X-Cache`, falla abierta.
  - Cubre: HU-36 (CA-36.1 a CA-36.7)
  - Archivos: `migrations/00005_route_cache.sql`, `internal/gateway/cache.go`, tests (miniredis)
  - Hecho cuando: tests por CA con `FastForward` para el vencimiento.
  - Depende de: T-51

- [ ] **T-53** — Compresión de respuestas · S · [P]
  - Qué: gzip (stdlib) y br (`andybalholm/brotli`) según `Accept-Encoding`, tipos y tamaño; excluye ya comprimidas, SSE, gRPC y WebSocket.
  - Cubre: HU-37 (CA-37.1 a CA-37.4)
  - Archivos: `internal/gateway/compress.go`, tests
  - Hecho cuando: tests por CA, incluida la igualdad byte a byte tras descomprimir; imagen < 20 MB.
  - Depende de: Fase 5

- [ ] **T-54** — Schemas OpenAPI en el descubrimiento · M
  - Qué: migración con `services.validate_requests` y `routes.request_schema`; con `kin-openapi`, guardar el schema de cada operación con `$ref` internos resueltos, WARN por `$ref` externos, 502 por `$ref` interno inexistente.
  - Cubre: HU-40 (CA-40.1, CA-40.2, CA-40.5)
  - Archivos: `migrations/00006_request_validation.sql`, `internal/catalog/{openapi.go,schema.go}`, tests
  - Hecho cuando: tests con specs de prueba para cada caso de `$ref`.
  - Depende de: T-52

- [ ] **T-55** — Etapa de validación de requests · M
  - Qué: etapa entre RateLimit y Filters: parámetros de path/query/header y body `application/json`; 400 `invalid request: <detalle>`; body intacto para el upstream.
  - Cubre: HU-40 (CA-40.3, CA-40.4, CA-40.5, CA-40.6, CA-40.7)
  - Archivos: `internal/gateway/validate.go`, tests
  - Hecho cuando: tests por CA, incluido el orden (sin credencial → 401 antes que 400).
  - Depende de: T-54

- [ ] **T-56** — TLS y mTLS hacia upstreams · M
  - Qué: migración con `services.tls_profile`; carga de `TLS_PROFILES_DIR/<perfil>/{ca,cert,key}.pem`, `Transport` por perfil, 400 por perfil inexistente, sin opción para saltar verificación.
  - Cubre: HU-38 (CA-38.1 a CA-38.5)
  - Archivos: `migrations/00007_service_tls_profile.sql`, `internal/gateway/tls.go`, `internal/catalog/register.go`, tests con certificados generados en el test
  - Hecho cuando: tests por CA; búsqueda de la clave privada en logs, base y auditoría sin resultados.
  - Depende de: T-54

- [ ] **T-57** — h2c y HTTP/2 hacia upstreams · M
  - Qué: `http.Protocols` con h2c en el puerto público; migración con `services.http2`; h2 por ALPN o h2c según el servicio.
  - Cubre: HU-41 (CA-41.1, CA-41.2)
  - Archivos: `migrations/00008_service_http2.sql`, `internal/gateway/{server.go,transport.go}`, tests
  - Hecho cuando: tests con cliente h2c y upstreams h2 (TLS) y h2c.
  - Depende de: T-56

- [ ] **T-58** — gRPC a través del gateway · M
  - Qué: conservar `TE`/`Trailer` y trailers `grpc-*`; cortes en formato gRPC (RN-22) en `httpx.Error`; streams exentos de deadline y timeout de escritura; status HTTP equivalente en logs y métricas. E2e en el compose.
  - Cubre: HU-41 (CA-41.3 a CA-41.6)
  - Archivos: `internal/gateway/grpc.go`, `internal/platform/httpx/error.go`, `examples/echo` (servicio gRPC de prueba), tests y `test/e2e/grpc_test.go`
  - Hecho cuando: tests de unario y los tres tipos de streaming con tiempos reducidos a 1 s; mapeo de cada código de RN-22.
  - Depende de: T-57

## Fase 7 · Pulido

Sin interfaz gráfica: accesibilidad y estados vacíos de UI no aplican (RNF-13); los listados vacíos `[]` ya están en sus tareas.

- [ ] **T-59** — Revisión de seguridad · S · [P]
  - Qué: checklist de la skill `seguridad` contra RNF-07/RNF-08 (secretos, tiempo constante, query y credenciales fuera de logs/métricas/auditoría, 9090 solo interno, SSRF de `register` documentado); `gosec` y `govulncheck` sin hallazgos abiertos.
  - Cubre: — (RNF-07, RNF-08)
  - Archivos: lo que surja; `docs/04-tareas.md` (nota)
  - Hecho cuando: checklist completo y hallazgos corregidos o registrados como `B-xx`.
  - Depende de: Fase 6

- [ ] **T-60** — Rendimiento · S · [P]
  - Qué: prueba de carga k6 contra `echo` (p99 agregado < 5 ms a 1 000 req/s, informativa); repetir benchmark RNF-01 y CA-25.3; revisar memoria con bodies de reintento.
  - Cubre: — (RNF-01, §14)
  - Archivos: `test/load/k6.js`, `README.md` (resultados)
  - Hecho cuando: resultados anotados; si algo no cumple, tarea o `/cambio` propuesto.
  - Depende de: Fase 6

- [ ] **T-61** — Trazabilidad de criterios · S · [P]
  - Qué: script (`make trace`) que lista los CA del núcleo de `02-spec.md` y verifica que exista un `TestCA_xx_y` por cada uno.
  - Cubre: — (RNF-11)
  - Archivos: `scripts/catrace.go`, `Makefile`
  - Hecho cuando: `make trace` pasa sin CA faltantes.
  - Depende de: Fase 6

- [ ] **T-62** — Simplificación · S
  - Qué: skill `simplificar`: duplicación, código muerto, abstracciones de más y atajos `ponytail:` revisados, sin cambiar comportamiento.
  - Cubre: —
  - Archivos: lo que surja
  - Hecho cuando: suites unitaria, integración y e2e en verde; diff revisado.
  - Depende de: T-59, T-60, T-61

- [ ] **T-63** — Documentación · S
  - Qué: README completo (arranque, variables, endpoints, roles, compose, perfil `multi`, alertas, `host.docker.internal`), comentarios del porqué donde falten y CHANGELOG inicial.
  - Cubre: — (CA-33.3 revisado)
  - Archivos: `README.md`, `CHANGELOG.md`
  - Hecho cuando: siguiendo el README desde cero se levanta el compose y se hace una request 200.
  - Depende de: T-62

## Correcciones
Bugs `B-xx` registrados por `/arreglar`.

- [x] **B-01** — Config: no filtrar secretos y cerrar la validación de CA-27.2 · S · causa: `Load` envolvía el error de godotenv (que cita el resto del archivo) y los validadores de `parse` no acotaban rangos (deadline, NaN, puerto de Redis, /0, `PORT` = admin, host vacío) ni incluían `JWT_SECRET` en `distinct` · test: `internal/config/config_test.go`
  - Supuestos: tope de `REQUEST_DEADLINE_MS` = 3 600 000 (1 h; la spec no fija uno). H-08 se resuelve con aviso de comillas simples en `.env.example` + test de que se conservan literales.
  - Qué: error genérico ante un `.env` mal formado (H-01); cota de `REQUEST_DEADLINE_MS` (H-02); `NaN` en el sampler (H-03); host y puerto de `REDIS_ADDR` (H-04); aviso o lectura sin expansión de `$` (H-08); `JWT_SECRET` en el chequeo de distintos (H-10); rechazar `TRUSTED_PROXIES` /0 (H-13); tokens con espacios o caracteres de control, `PORT == 9090`, `u.Hostname()` (H-14).
  - Cubre: CA-27.2, CA-27.3, S-10 · `docs/05-verificacion.md`
  - Archivos: `internal/config/config.go`, `config_test.go`, `.env.example`
  - Hecho cuando: un test por cada hallazgo; test de que un `.env` roto con secreto no lo incluye en el error.
  - Depende de: T-02

- [x] **B-02** — Tests de `Load`, del flag `-healthcheck` y de la imagen · S · causa: `Load` leía `os.LookupEnv` sin forma de inyectarlo, `run` tenía la URL del healthcheck fija (no se podía probar el flag) y `make build` solo medía el tamaño · test: `internal/config/config_test.go`, `cmd/gateway/main_test.go`, `Makefile` (`build`)
  - Qué: `Load` con lookup inyectable para aislar los tests del entorno (H-05); URL inyectable en `run` y tests del flag con servidor sano y caído (H-06); chequeo de certificados CA, `USER 65532` y `-healthcheck` ≠ 0 en `make build`/CI (H-07).
  - Cubre: CA-27.5, CA-33.1 (parte de la imagen) · `docs/05-verificacion.md`
  - Archivos: `internal/config/config.go`, `config_test.go`, `cmd/gateway/main.go`, `main_test.go`, `Makefile`
  - Hecho cuando: `PORT=7001 go test ./internal/config/` pasa; quitar la rama `-healthcheck` hace fallar un test; quitar el `COPY` de certificados hace fallar `make build`.
  - Depende de: T-02, T-03

- [x] **B-03** — Ignorar variantes de `.env` y claves · S
  - Nota: patrones agregados en ambos archivos; `git check-ignore` los ignora, `.env.example` sigue versionado y es el único `.env*` que llega al contexto de Docker.
  - Qué: `.env.*`, `!.env.example`, `*.pem`, `*.key`, `*.p12` en `.gitignore` y `.dockerignore` (H-11).
  - Cubre: RNF-07 · `docs/05-verificacion.md`
  - Archivos: `.gitignore`, `.dockerignore`
  - Hecho cuando: `git check-ignore .env.local key.pem` los ignora y `.env.example` sigue versionado.
  - Depende de: T-01

- [x] **B-04** — Variable de entorno vacía tapa el valor de `.env` · S · causa: `load` usaba el `ok` de `os.LookupEnv`, que es `true` para una variable vacía, así que no miraba `.env`; después `parse` tomaba el vacío como "sin valor" y aplicaba el default · test: `internal/config/config_test.go` (`TestCA_27_5_EmptyRealVariableFallsBackToDotEnv`)
  - Nota: consecuencia buscada: una variable real vacía ya no sirve para "apagar" un valor de `.env` (por ejemplo, `REGISTER_TOKEN=`); para eso se borra la línea del `.env`.
  - Qué: en `load`, una variable real con valor vacío cuenta como no definida: se sigue buscando en `.env` y, si tampoco está, rige el default. Hoy `os.LookupEnv` la da por definida y después `r.get` la trata como vacía (`export PORT=` + `PORT=7000` en `.env` → 8080). Hallazgo 1 de `/ponytail-review` de la Fase 0.
  - Cubre: CA-27.5, CA-27.6
  - Archivos: `internal/config/config.go`, `config_test.go`
  - Hecho cuando: caso nuevo en `TestCA_27_5_*`: real `PORT=""` + `.env` `PORT=7000` → 7000; real `JWT_SECRET=""` + `.env` con secreto → arranca; real vacía sin `.env` → default.
  - Depende de: T-02

- [x] **B-05** — Tests de config que no prueban lo que dicen · S · causa: `assertRejected` busca el centinela y el nombre en errores distintos del `errors.Join`; faltan casos de caracteres vs bytes, de `.env.example` completo y de bordes · test: `internal/config/config_test.go`
  - Nota: `assertRejected` ahora exige que el join tenga un solo error, con `errors.Is` y prefijo `VAR:`; `rejectedFor` cubre CA-27.9 con dos faltantes. El caso "falta JWT" pasa a nombrar `JWT_SECRET or JWT_JWKS_URL` (el prefijo real del mensaje). Mutaciones comprobadas: `len(v)` hace fallar `TestCA_27_3_TokensCountCharacters`; `webURL` con otro nombre hace fallar `TestCA_27_2_InvalidFormat` y `TestCA_27_8_*`. Un `//nolint:gosec` (G101) en valores falsos de `TestCA_27_2_ErrorsDoNotEchoValues`.
  - Qué: helper que exija un único error con `errors.Is` y prefijo `VAR:`, casos de JWKS de CA-27.2 sobre `jwksEnv()` (H-01); token de 16 `€` → `ErrTooShort` (H-06); CA-27.7 registra con `validEnv()` y `jwksEnv()` y comprueba ejemplo → `parse` (H-07); errores sin valores, bordes válidos, `Masked()`, opcionales vacías, `JWT_SECRET` inválido ignorado con JWKS (H-16) y renombre con id de CA (H-18).
  - Cubre: CA-27.2, CA-27.3, CA-27.4, CA-27.6, CA-27.7, RNF-11 · `docs/05-verificacion.md`
  - Archivos: `internal/config/config_test.go`
  - Hecho cuando: cambiar `len([]rune(v))` por `len(v)` hace fallar un test; un `httpsURL` que informe con otro nombre hace fallar `TestCA_27_2_*`; sin cambios en `config.go`.
  - Depende de: T-02

- [x] **B-06** — Config: `%#v` imprime los secretos · S · causa: T-68 implementó `String()` y `LogValue()`, pero `%#v` usa `GoString` · test: `internal/config/config_test.go` (`TestConfig_DoesNotLeakSecrets`)
  - Nota: `GoString()` delega en `String()`; caso `%#v` en el test de fugas. Sin `GoString`, el test falla por los 3 tokens, `REDIS_PASS` y la contraseña del DSN.
  - Qué: `func (c Config) GoString() string { return c.String() }` y `%#v` en el test de fugas (H-01 de `05-verificacion.md`, hallazgo 1 de `/ponytail-review` de T-65 a T-69). `json.Marshal` queda fuera: hoy nadie serializa `Config`.
  - Cubre: RNF-07
  - Archivos: `internal/config/config.go`, `config_test.go`
  - Hecho cuando: `fmt.Sprintf("%#v", cfg)` no contiene ningún secreto ni la contraseña del DSN; sin `GoString`, el test falla.
  - Depende de: T-68

- [x] **B-07** — Config: el DSN redactado conserva `sslpassword` · S · causa: `redacted()` solo borra `password` de la query, y pgx también acepta `sslpassword` · test: `internal/config/config_test.go` (`TestConfig_DoesNotLeakSecrets`)
  - Qué: `q.Del("sslpassword")` junto a `q.Del("password")` y un caso `?sslpassword=…` en el test de fugas (parte de H-03 de `05-verificacion.md`, hallazgo 2 de `/ponytail-review` de T-65 a T-69).
  - Cubre: RNF-07
  - Archivos: `internal/config/config.go`, `config_test.go`
  - Hecho cuando: `String()` de `postgres://h/db?sslpassword=x` no contiene `x`; sin la línea nueva, el test falla.
  - Depende de: T-68

- [x] **B-08** — Config: la redacción tiene fugas según el verbo, el DSN y las URLs · S · causa: `String()` solo lo usa fmt con `v s x X q`; `redacted()` confía en `url.Parse` para cualquier DSN y no toca `JWT_JWKS_URL` ni el endpoint OTLP · test: `internal/config/config_test.go` (`TestConfig_DoesNotLeakSecrets`, `TestConfig_RedactsCredentialsInEveryURLShape`, `TestCA_27_2_InvalidFormat`)
  - Nota: `Format` reemplaza a `GoString`; `MarshalJSON` sobre `redacted()`. El DSN redactado es `esquema://host/path` (+ `?[REDACTED]` si había userinfo, query o fragmento); si el path tiene `/` o `@`, o la query/fragmento tiene `@` (contraseña sin escapar que `url.Parse` partió), se oculta entero. `parse` exige `postgres(ql)://` con host cuando el DSN tiene forma de URL (`:` antes de `=` o blanco). `parseWebURL` rechaza userinfo (afecta también a `CORS_ORIGINS`). Mutaciones de cada pieza → rojo. Supuesto: un DSN `postgres:///db?host=/socket` queda rechazado (sin host); el despliegue usa TCP.
  - Qué: `Format(f fmt.State, verb rune)` sobre `redacted()` en lugar de `GoString`, y `MarshalJSON` (H-01); el DSN redactado muestra solo esquema, host y base, todo lo demás `[REDACTED]`, y `parse` rechaza un DSN con forma de URL que no sea `postgres://` o `postgresql://` con host (H-03); `parseWebURL` rechaza userinfo y `redacted()` oculta la query de `JWT_JWKS_URL` y del endpoint OTLP (H-06, nota de T-28). H-01, H-03 y H-06 de `05-verificacion.md` (cuarta verificación).
  - Cubre: RNF-07, CA-27.2
  - Archivos: `internal/config/config.go`, `config_test.go`, `.env.example` (si cambia algún ejemplo)
  - Hecho cuando: el test de fugas recorre `%d`, `%t`, `%#v` y `json.Marshal`, y los DSN `gateway:pw@postgres:5432/gateway`, `postgres:/u:pw@h/db`, `postgres://u:12/pw@h/db`, `?sslinline=true&sslkey=pw`; ninguno filtra; `parse` rechaza las URLs con userinfo y los dos primeros DSN.
  - Depende de: B-07

- [x] **B-09** — Tests de config que dejan pasar mutaciones · S · causa: el test de fugas busca `JWT_SECRET` como texto (el `[]byte` sale como números o base64) y ningún test compara los valores no-default con su campo · test: `internal/config/config_test.go` (`TestConfig_DoesNotLeakSecrets`, `TestCA_27_6_NonDefaultValuesReachConfig`, `TestCA_27_5_LoadReadsProcessEnv`, casos nuevos en `InvalidFormat`, `ValidBoundsAccepted` y `RedactsCredentialsInEveryURLShape`)
  - Nota: las 6 mutaciones del "Hecho cuando" dan rojo (corridas en una copia); sin cambios en `config.go`. Se suma `REDIS_ADDR=redis:65536`, porque `:65536` ya cae por el host vacío y no ejercita el tope del puerto.
  - Qué: afirmar `string(cfg.redacted().JWTSecret) == "[REDACTED]"` (H-02); `TestCA_27_6_NonDefaultValuesReachConfig` compara el `Config` completo con todas las variables seteadas, con JWKS, issuer y audience en un subcaso (H-04); DSN `key=value` en el test de fugas, ratio `-0.1`/`-Inf`, OTLP `http://otel-collector:4318` aceptado, `REDIS_ADDR=:65536` y `TestCA_27_5_LoadReadsProcessEnv` con `t.Setenv` (H-05, parte de H-14). H-02, H-04 y H-05 de `05-verificacion.md` (cuarta verificación).
  - Cubre: CA-27.2, CA-27.5, CA-27.6, CA-27.9, RNF-07, RNF-11
  - Archivos: `internal/config/config_test.go`
  - Hecho cuando: cada una de estas mutaciones hace fallar un test: borrar la redacción de `JWTSecret`, `JWTIssuer: r.get("JWT_AUDIENCE")`, la rama `key=value` sin ocultar, quitar `f >= 0` del ratio, OTLP solo `https` y `Load` sin `os.LookupEnv`; sin cambios en `config.go`.
  - Depende de: B-08

- [x] **B-10** — La ruta se elegía con el path escapado y el upstream lo decodificaba (`/api/v1/orders/%61dmin` caía en `/api/v1/orders`) · causa: `routing.Normalize` limpiaba el path sin decodificar y la tabla lo comparaba contra `path_pattern`, guardado decodificado; el proxy mandaba ese `RawPath` al upstream, que lo lee como `admin` (H-01 de la quinta verificación, RN-25) · arreglo: `Normalize` rechaza `%2F`/`%2E`, decodifica (escape inválido → 400) y limpia; tabla y proxy usan el path decodificado y `net/url` lo re-escapa · test: `internal/gateway/gateway_test.go` (`TestCA_01_1_EscapedCharactersRouteLikeTheirDecodedForm`), `internal/routing/table_test.go` (`TestCA_01_8_…`)

- [x] **B-11** — `register` aceptaba credenciales en `upstream_url` (`http://user:pass@svc`) y quedaban en `audit_log.after` y en `routes` · causa: `validate` exigía esquema y host pero no rechazaba el userinfo, como sí hace `config.parseWebURL` desde B-08 (H-02 de la quinta verificación, RNF-07, CA-23.1) · arreglo: `u.User != nil` → 400 `invalid upstream_url` · test: `internal/catalog/register_test.go` (`TestCA_16_4_InvalidFields`)

- [x] **B-12** — Si el cliente cortaba después del commit de `register`, la tabla quedaba vieja · causa: `Reload` usaba `r.Context()`, que se cancela con el cliente; el cambio ya estaba guardado y, sin listener ni recarga cada 30 s todavía, nada reparaba la tabla (H-03 de la quinta verificación, CA-25.2, CA-16.8) · arreglo: recarga con `context.WithoutCancel` y tope propio de 5 s (supuesto: la arquitectura no fija ese tiempo) · test: `internal/admin/admin_test.go` (`TestCA_25_2_ReloadSurvivesClientCancel`)

- [x] **B-13** — `%2F`/`%2E` esquivaban el 400 si el path traía un carácter crudo (`/api/v1/public%2F..%2Fadmin{` llegaba al upstream como `/api/v1/admin%7B`) · causa: `routeMatch` pasaba `r.URL.EscapedPath()` a `Normalize`; con `{`, `"`, `|`… `EscapedPath` descarta `RawPath` y re-escapa el path ya decodificado, así que el `%2F` original llegaba como `/` (H-25 de la sexta verificación, CA-01.8) · arreglo: chequear el path tal como llegó, `cmp.Or(r.URL.RawPath, r.URL.EscapedPath())` · test: `internal/gateway/gateway_test.go` (`TestRouteMatchErrors`)

- [x] **B-14** — Nada impedía que `routing` (Lookup y Reloader, camino caliente) consultara la base · causa: la regla `depguard` del camino caliente solo cubría `internal/gateway/**`; `routing` estaba solo en la regla de dominio, que no prohíbe `platform/db` ni `pgx` (H-02 de la sexta verificación, RNF-01) · arreglo: regla `hot-path-routing` en `.golangci.yml` que prohíbe `platform/db` y `pgx` en `routing` sin `_test` (`catalog` sigue permitido por sus tipos y el `Loader`) · test: mutación (import de `platform/db` y `pgx` en `internal/routing/table.go`) → `golangci-lint run --enable-only depguard ./internal/routing/...` en rojo

- [x] **B-15** — Una clave de `paths` sin `/` en el `openapi.json` cruzaba el límite de segmento del prefijo (`/api` + `x` = `/apix`) · causa: `discover` concatenaba `public_prefix` + clave sin exigir el `/` inicial que pide OpenAPI, así que un servicio podía crear rutas fuera de su prefijo (parte bug de H-01 de la sexta verificación, CA-17.1) · arreglo: clave sin `/` → 502 `registration failed: invalid path "<clave>"` (CA-17.5) · test: `internal/catalog/discovery_test.go` (`TestCA_17_5_DownloadFailures`, caso `path without slash`)

- [x] **B-16** — El upstream recibía los reservados codificados como literales (`/files/a%3Bb` → `/files/a;b`, `%2B` → `+`, `%40` → `@`), que según RFC 3986 no son equivalentes · causa: desde B-10 `Normalize` devolvía solo el path decodificado y el proxy lo re-escapaba con `net/url`, que deja literales los sub-delims; al decodificar se perdía qué venía escapado (H-26 de la sexta verificación, regresión de B-10, RN-25) · arreglo: `Normalize` devuelve además la forma escapada canónica (RFC 3986 §6.2.2: decodifica los no reservados, hex en mayúsculas, escapa los bytes crudos que no son de path); se enruta con la decodificada y el proxy manda la escapada como `RawPath`; el strip de prefijo corta por cantidad de segmentos · test: `internal/gateway/gateway_test.go` (`TestRN_25_UpstreamKeepsReservedEscapes`), `internal/routing/table_test.go` (`TestCA_01_8_…`)

- [x] **B-17** — El proxy reenviaba cualquier `Upgrade` (`h2c` incluido): un cliente sin token podía abrir un túnel HTTP/2 al upstream por una ruta pública y pedir cualquier path o método, salteando el ruteo y, desde la Fase 3, auth y rate limit · causa: `ReverseProxy` borra los hop-by-hop pero vuelve a poner `Connection: Upgrade` y `Upgrade: <tipo>` para cualquier tipo, y el `Rewrite` no filtraba (H-01 de la séptima verificación, CA-04.5) · arreglo: en `Rewrite`, si `Upgrade` no es `websocket` (sin distinguir mayúsculas, HU-05) se borran `Upgrade` y `Connection` y la request sigue como HTTP/1.1 común · test: `internal/gateway/gateway_test.go` (`TestCA_04_5_OnlyWebSocketUpgradeReachesUpstream`)
- [x] **B-18** — Si la recarga posterior a una escritura de admin vencía su tope de 5 s, la fila de auditoría quedaba en `ok` en vez de `error` · causa: `written` le pasaba a `MarkAuditError` el mismo contexto de la recarga, ya vencido, y la transacción del update no llegaba a abrirse (H-04 de la séptima verificación, CA-23.1, S-04) · arreglo: `MarkAuditError` corre con su propio contexto sin cancelación y el mismo tope de 5 s · test: `internal/admin/admin_test.go` (`TestCA_23_1_ReloadTimeoutStillMarksAuditError`; los fakes ahora respetan el contexto como la base real)
- [x] **B-19** — Un `DELETE` de ruta podía dejar un prefijo anidado prohibido (RN-27) y bloquear con 409 toda escritura posterior de los dos servicios · causa: `DeleteRoute` no corría `checkPrefixConflicts` (supuesto de T-16: CA-18.10 solo nombraba alta y edición), así que borrar la última ruta profunda de un lado del canary dejaba la del otro dentro de su prefijo (H-01 de la novena verificación) · arreglo: `DeleteRoute` bloquea el servicio (mismo orden que `UpdateRoute`) y corre el chequeo tras `bumpVersion`; admin ya lo traduce a 409 · test: `internal/catalog/conflict_integration_test.go` (`TestRN_27_DeleteThatLeavesNestedPrefixChangesNothing`)
- [x] **B-20** — Un re-`register` sin `public_prefix` conservaba el prefijo guardado (CA-16.5) pero descubría las rutas sin él: quedaba una ruta `/` que atrapaba el tráfico sin ruta, o 409 si había otros servicios · causa: `Register` pasaba a `discover` solo el prefijo del body, antes de la transacción, sin mirar el guardado (H-01 de la décima verificación) · arreglo: `discover` devuelve los paths del spec y `insertDiscovered` les aplica (`withPrefix`) el `public_prefix` efectivo que devuelve el upsert, dentro de la misma transacción · test: `internal/catalog/register_integration_test.go` (`TestCA_16_5_ReRegisterWithoutPrefixDiscoversUnderStoredPrefix`)

- [x] **B-21** — Una query en `upstream_url` (p. ej. `?api_key=`) llegaba a `services`, `routes`, `audit_log.after` y al `GET /gateway/routes` del token readonly, contra RNF-07 · causa: `RegisterInput.validate` rechazaba userinfo pero no query ni fragmento (H-12 de la undécima verificación, Alto); las rutas no aceptan `upstream_url` propio (lo copian del servicio), así que no hay otro punto de entrada · arreglo: `validate` también rechaza `upstream_url` con `?` o `#` (incluidos vacíos, que `url.Parse` descarta) → 400 `invalid upstream_url`; lo opaco ya se rechazaba por `Host` vacío · test: `internal/catalog/register_test.go` (`TestCA_16_4_InvalidFields`: `?api_key=x`, `?`, `#f`, `#`, `http:opaque`) y `internal/catalog/register_integration_test.go` (`TestRNF_07_UpstreamQueryChangesNothing`: sin fila en `services` ni `audit_log`)
- [x] **B-22** — Tests de integración que a veces se conectaban a Postgres mientras arrancaba (`57P03 the database system is starting up`, `TestCA_26_3_ConfigStateHasSingleRow` en el CI del PR #1) · causa: `testcontainers.WithWaitStrategy(wait.ForListeningPort(…))` **reemplaza** la espera de `tcpostgres.BasicWaitStrategies()` (log "ready to accept connections" ×2, porque la imagen se reinicia tras el init), así que solo se esperaba el puerto, que Docker publica antes de que Postgres termine de arrancar · arreglo: se quita esa línea en `dbtest.Start` y en `startPostgres`; `BasicWaitStrategies` ya espera el log y después el puerto · test: la suite de integración completa con `-count=1`
- [x] **B-23** — Un body de cliente que supera `MAX_BODY_BYTES`, se corta o llega lento cuenta como fallo del upstream: 5 POST anónimos abren el circuito y el servicio queda en 503 durante el cooldown · causa: el error de `MaxBytesReader`/`io.ReadAll` sale del transport como cualquier error de red, así que `outcome` da `Failure`, `report` expulsa la instancia y `failReason` cuenta `connection` (H-31 de la duodécima verificación, CA-14.5) · arreglo: `transport` envuelve `req.Body` en `clientBody`, que guarda el primer error de lectura; con ese error el pedido es `Abandoned`, no se reporta al ejector ni a `gateway_upstream_errors_total` y se devuelve el error del cliente (el `MaxBytesError` sigue dando 413) · test: `internal/gateway/breaker_test.go` (`TestCA_14_5_ClientBodyErrorIsNotAFailure`: 5 POST chunked sobre el límite, body cortado y body cortado mientras se guarda para reintentar → breaker `Closed`, instancia sin expulsar, sin métrica)
- [x] **B-24** — Canary: con otro prefijo del mismo largo intercalado, el grupo se parte y una versión recibe 0 % · causa: `NewTable` ordena solo por largo del prefijo y `groupEnds` supone que las rutas con el mismo prefijo quedan contiguas; `LoadActive` hace `json_agg` sin `ORDER BY` (H-32 de la duodécima verificación, CA-02.1) · arreglo: desempatar el orden por prefijo · test: `internal/routing/weight_test.go` (`TestCA_02_1_GroupSurvivesInterleavedPrefix`)
- [x] **B-25** — `X_User_ID` y `X_User_Scopes` pasan el filtro de identidad y llegan al upstream, que en WSGI, PHP o Rack los lee como `HTTP_X_USER_ID` · causa: `filters.go` borra solo los nombres canónicos (H-33 de la duodécima verificación, RN-09, CA-11.1) · arreglo: borrar todo header que, en minúsculas y con `_` cambiado por `-`, sea `x-user-id` o `x-user-scopes` · test: `internal/gateway/filters_test.go` (`TestCA_11_1_UnderscoreIdentityVariantsRemoved`: `X_User_ID`, `x_user_scopes`, `X-User_ID` en rutas `none` y autenticadas)
- [x] **B-26** — `health_path` no se valida: con `@host:puerto/ruta` el poller hace GET a cualquier host interno y manda la URL de la instancia como `Basic` · causa: `RegisterInput.validate` no mira `health_path` y el poller lo concatena a la URL (H-36 de la duodécima verificación) · arreglo: `validate` exige `/` inicial y rechaza `@ ? # \` y caracteres de control → 400 `invalid health_path`; el poller arma la URL con `url.JoinPath`, que deja el host de la instancia por construcción (cubre filas guardadas antes). No hay PATCH de servicios: `health_path` solo entra por `register` · test: `internal/catalog/register_test.go` (`TestCA_16_4_InvalidFields`), `internal/health/poller_test.go` (`TestCA_15_1_HealthPathCannotChangeHost`)
- [x] **B-27** — Un body de cliente que gotea, o un handshake WebSocket con body cortado o lento, abre el breaker y expulsa la instancia; un body cortado responde 502 con ERROR · causa: el timer del intento (5 s) y el plazo de la request vencen antes que el `ReadTimeout` (10 s), con el transport esperando el próximo byte del cliente, así que `clientBody` no ve ningún error; el camino WebSocket salía antes de envolver el body; el `ErrorHandler` no distinguía el error del cliente (H-48, H-49 y H-52 de la decimotercera verificación, CA-14.5) · arreglo: `clientBody` marca si hay un `Read` en curso, y el timer del intento y el del plazo (ahora `WithCancelCause` + `AfterFunc`) culpan al cliente antes de cancelar si el transport está esperando su body; el body se envuelve antes del camino WebSocket; `errClientBody` → 400 `invalid request body`, o 408 `request timeout` si se estancó o pasó el `ReadTimeout`, con WARN · supuestos: 400 y 408 (la spec no fija el status; 408 como `client_body_timeout` de nginx); un upstream que deja de leer bloquea la escritura, no el `Read`, así que sigue contando como fallo · test: `internal/gateway/breaker_test.go` (`TestCA_14_5_SlowClientBodyIsNotAFailure` con `synctest`: goteo contra el timeout y contra el plazo, WebSocket con goteo y con corte, y los dos controles: upstream que no contesta y que no lee → breaker `Open`; `TestCA_14_5_ClientBodyErrorIsNotAFailure` ahora afirma 400) · corrección posterior (CI del PR 8): `stall` solo culpaba al cliente con un `Read` en curso, y si el plazo vencía entre dos lecturas de un body que gotea daba 504 o 502 (1 de cada ~30 corridas); ahora también lo culpa si el body no terminó y la última lectura fue hace menos de `readGap` (10 ms). Un upstream que deja de leer sigue contando como falla. Test: `TestCA_14_5_StallBetweenTwoReadsBlamesTheClient`; 900 corridas de los tests de goteo sin fallas
- [x] **B-28** — `X-User-ID` y `X-User-Scopes` declarados como trailers de un body chunked llegan al upstream · causa: `applyFilters` limpia solo `Out.Header` (H-51 de la decimotercera verificación, RN-09, CA-11.1); con un servidor real llegan los nombres sin valor, porque `Request.Clone` copia el mapa antes de leer el body · arreglo: en `Rewrite`, borrar de `Out.Trailer` lo que cumpla `isIdentityHeader` · test: `internal/gateway/filters_test.go` (`TestCA_11_1_IdentityTrailersRemoved`, por TCP contra un gateway real; `X-Other` sigue llegando)
- [x] **B-31** — Un `POSTGRES_DSN` con parámetros de pgxpool (`pool_max_conns`, `pool_min_conns`…) hace fallar el arranque: `migrations failed: … unrecognized configuration parameter "pool_max_conns"` · causa: `db.Migrate` abría la conexión con `sql.Open("pgx", dsn)`, que manda los parámetros desconocidos a Postgres como parámetros de sesión; solo `pgxpool.ParseConfig` los entiende (encontrado en T-82) · reproducido: con `pool_max_conns=1&pool_min_conns=1` en el DSN, `run` terminaba con `FATAL: unrecognized configuration parameter "pool_min_conns"` · arreglo: `internal/platform/db/migrate.go` parsea el DSN con `pgxpool.ParseConfig` y abre con `stdlib.OpenDB(*pc.ConnConfig)` · test: `internal/app/app_integration_test.go` (`TestB_31_DSNWithPoolParamsStarts`: arranca, GET con API key → 200 y `gateway_db_pool_max_conns 12`); mata también la mutación de `NewWithConfig` (H-63: con `pgxpool.New(dsn)` da 500). De paso, `apiKeyRoute` sale de `TestCA_09_5` para compartirlo
- [x] **B-29** — Dos primeros `register` concurrentes del mismo `name` con distinto `upstream_url` se aceptan los dos y el segundo pisa la URL, aun con el token `register` · causa: el `SELECT … FOR UPDATE` del servicio corre antes de `bumpVersion` y no bloquea una fila que todavía no existe; los dos leen `before == nil` y el upsert (`ON CONFLICT DO UPDATE`) del segundo pisa al primero, con `before = null` en la auditoría (H-59 de la decimocuarta verificación, CA-16.10, RN-28) · arreglo: si el `SELECT … FOR UPDATE` no encontró la fila, se repite después de `bumpVersion`; con READ COMMITTED esa lectura ve el alta que se commiteó mientras esperaba el lock de `config_state`, y aplica los límites de RN-28 y el `before` correcto en la auditoría. Se descartó tomar `config_state` primero: invertía el orden de locks (servicio → `config_state`) que usan las escrituras de rutas y podía causar deadlocks · test: `internal/catalog/register_limits_integration_test.go` (`TestCA_16_10_ConcurrentFirstRegistersCannotMoveTheService`: 20 pares de altas concurrentes con una barrera; antes pasaban las dos en el primer intento, ahora una da `ErrForbidden` y queda la URL aceptada)
- [x] **B-30** — Un cliente anónimo acapara el probe de half-open con un body que gotea: mientras tanto el resto recibe 503 y, al terminar `Abandoned`, el breaker no se cierra · causa: el slot de half-open se toma en `Allow` antes de leer el body, y B-27 hace que el goteo termine `Abandoned` (H-62 de la decimocuarta verificación, CA-14.3, CA-14.5) · reproducido: con el POST goteando, el GET recibía 503 · arreglo: `Breakers.AllowPending(id, params, pending)`; mientras el body del probe no llegó a EOF (`clientBody.pending`), la request siguiente puede relevarlo como probe en vez de recibir 503. El resultado del probe viejo cuenta si llega primero, y su `Abandoned` ya no libera el lugar del nuevo (`probe` identifica al vigente). Supuesto: mientras un probe espera su body, otro puede llegar al upstream; dura solo lo que tarda el body · test: `internal/gateway/breaker_test.go` (`TestCA_14_3_TricklingBodyDoesNotHoldTheProbe`, `synctest`: GET 200 con el POST goteando y breaker `Closed`), `internal/resilience/breaker_test.go` (`TestCA_14_3_ProbeWithAPendingBodyCanBeTakenOver`). De paso, `bodyUpstream` (fake de los tests) acepta un GET sin body
- [x] **B-32** — En semiabierto, todas las requests con body llegan al upstream en vez de un solo probe y 503 para el resto · causa: el relevo de B-30 usaba `pending() = !ended`, que también es true mientras el transport no leyó el body (dial colgado, upstream que no lee), y cualquier request, con body o sin él, podía relevar al probe, así que los relevos se encadenaban sin tope (H-69 de la decimoquinta verificación, CA-14.2) · reproducido: contra un upstream colgado, 50 de 50 POST llegaban al upstream · arreglo: el probe se puede relevar solo si el transport está esperando el body del cliente (`clientBody.waiting()`, el mismo criterio de B-27), y solo lo releva una request sin body, que a su vez no se puede relevar: como máximo dos en vuelo. Cambia el supuesto de B-30: un POST que llega mientras el probe espera su body recibe 503 · test: `internal/gateway/breaker_test.go` (`TestCA_14_2_HalfOpenLetsOneRequestWithBodyThrough`, `synctest`: 49 POST y 1 GET contra un upstream colgado → 1 llamada y 49 × 503), `internal/resilience/breaker_test.go` (`TestCA_14_2_OnlyARequestWithoutBodyTakesThePendingProbeOver`: 50 con body → 503, la primera sin body releva y la segunda no). Revertir cada mitad del arreglo deja rojo su test; `TestCA_14_*` 50 veces con `-race` sin fallas
- [x] **B-33** — En semiabierto pasan probes sin tope encadenando un relevo y un `Abandoned` · causa: el relevo de B-30/B-32 daba un segundo permiso mientras el primer probe seguía en el upstream, y el breaker solo recordaba al último (`b.probe`); cuando ese segundo terminaba `Abandoned` (su cliente se fue), ponía `probing = false` y liberaba un lugar que seguía ocupado. Repetido, cualquier cliente anónimo metía N POST en un servicio que se estaba recuperando (H-79 de la decimosexta verificación, CA-14.2) · reproducido: `TestCA_14_2_AbandonedRequestDoesNotFreeAProbeStillInFlight` (20 rondas de POST colgado + GET abandonado → 20 POST y 20 GET en el upstream) · arreglo: se saca el relevo (`AllowPending`, `pending`, `probe`) y el breaker cuenta los probes en vuelo (`probes`) con tope fijo `maxProbes = 1`, el de CA-14.2; cada permiso de semiabierto libera solo su lugar, con su propio `done`, que el transport llama cuando terminó la request al upstream, con cualquier outcome; un permiso de otra generación no descuenta. Cambia el supuesto de B-30: un probe cuyo cliente gotea retiene el lugar hasta que termina (como mucho el `ReadTimeout` de 10 s o el plazo de la request) y las demás reciben 503, como dice CA-14.2 (queda anotado en H-86 f); `clientBody.waiting` sigue solo para B-27 · test: `internal/gateway/breaker_test.go` (`TestCA_14_2_AbandonedRequestDoesNotFreeAProbeStillInFlight`: 1 POST al upstream, 0 GET y 39 × 503; `TestCA_14_2_TricklingProbeHoldsItsSlotUntilItEnds`, que reemplaza a `TestCA_14_3_TricklingBodyDoesNotHoldTheProbe` de B-30: el GET recibe 503 y el circuito cierra con el POST), `internal/resilience/breaker_test.go` (`TestCA_14_2_ProbeHoldsItsSlotUntilItsOwnOutcome`, que reemplaza a los tests del relevo de B-30 y B-32: 50 × `ErrOpen`, un permiso viejo que termina `Abandoned` no libera, el `Abandoned` del probe sí). Mutaciones en rojo: tope 2, descontar con un permiso de otra generación, `Abandoned` que no libera y no contar el probe; reiniciar `probes` en `to()` es un mutante equivalente con tope 1. `TestCA_14_2*` 50 veces con `-race` sin fallas
- [x] **B-34** — El re-registro da 500 con dos rutas descubiertas de la misma forma guardadas antes de C-08 · causa: `syncDiscovered` se queda con la de UUID menor y manda la otra a `gone`, pero el `DELETE` de `gone` va al final del batch, después del `UPDATE` que le pone a la sobreviviente el patrón del spec, y choca con `UNIQUE (service_id, path_pattern, allowed_methods)` según el orden de los UUID; además, cuál queda (con su `weight` y sus `pinned_fields`) es al azar (H-80 de la decimosexta verificación, CA-17.7) · reproducido: `scratchpad/v16/rev/zz_legacy_integration_test.go` (`/svc/r/{id}` y `/svc/r/{oid}` GET, spec con `/r/{oid}`: `SQLSTATE 23505` con el id `ffff…`, `nil` con `0000…`) · arreglo: `syncDiscovered` agrupa las descubiertas por métodos y forma, de la más vieja a la más nueva (`ORDER BY created_at, id`); por cada operación del spec conserva la de patrón idéntico o, si no hay, la más vieja, y manda las demás a `gone`; el `DELETE` va primero en el batch, antes de los `UPDATE`/`INSERT` · test: `internal/catalog/ambiguity_integration_test.go` (`TestCA_17_7_DuplicatesStoredBeforeC08KeepOneRoute`, con los ids `0000…` y `ffff…` insertados por SQL: se conserva la de patrón idéntico aunque tenga el id mayor, y si ninguna coincide la más vieja; en los dos casos, una sola ruta con su `rate_limit_rpm` fijado. En rojo antes del arreglo: `SQLSTATE 23505` y la de id menor sin el campo fijado)
- [x] **B-35** — Un cliente anónimo mantiene en 503 un servicio en semiabierto encadenando POST con body lento · causa: desde B-33 el probe retiene su lugar hasta que termina; si su body no llega, termina `Abandoned` (408), el circuito no cierra y el siguiente POST vuelve a tomar el lugar, así que todas las rutas del servicio, GET incluidos, quedan en 503 mientras el cliente quiera, con unas 12 requests por minuto (H-87 de la decimoséptima verificación, CA-14.2; reemplaza a H-86 f) · reproducido: `scratchpad/v17/rev/chain_test.go` de la decimoséptima (300 de 300 GET en 503 durante 5 minutos simulados, 60 POST con 408) · arreglo: fuera de Closed, el transport lee entero, antes de pedir permiso al breaker, un body de largo conocido ≤ 1 MB (`retryBodyMaxBytes`, D-23), así que el cliente lento espera sin tomar el lugar (lo acota el `ReadTimeout`). Un body que no se puede leer así (chunked o > 1 MB) pide permiso con `Breakers.AllowStreaming`, que nunca da el probe: fuera de Closed recibe 503 sin tomar el lugar, aunque no haya ningún probe en vuelo; el circuito lo cierra la próxima request sin body o con body leído. En Closed no cambia nada (el body sigue en streaming) · test: `internal/resilience/breaker_test.go` (`TestCA_14_2_StreamingRequestNeverProbes`), `internal/gateway/breaker_test.go` (`TestCA_14_2_SlowClientBodiesDoNotHoldTheProbe`: con un POST chunked y otro de largo conocido esperando su body, el GET toma el probe y cierra el circuito, el chunked recibe 503 y el otro llega entero; en rojo antes del arreglo. `TestCA_14_2_ProbeWithABodyReadFirst`. `TestCA_14_2_AbandonedRequestDoesNotFreeAProbeStillInFlight` se reescribe con un GET como probe, porque un POST con body colgado ya no puede tomarlo; `TestCA_14_2_HalfOpenLetsOneRequestWithBodyThrough` usa bodies de largo conocido; sale `TestCA_14_2_TricklingProbeHoldsItsSlotUntilItEnds`, que fijaba el comportamiento de H-87). Con la simulación de la decimoséptima: 300 de 300 GET con 200 y el circuito cerrado · nota (C-10): T-91 reemplaza este arreglo (pre-read y `AllowStreaming`) por la tabla de HU-14, por H-95 y H-96 de la decimoctava verificación
- [x] **B-36** — `post` en minúsculas con `?_method=DELETE` saltea CA-07.6 · causa: `methodOverride` compara `r.Method != http.MethodPost` exacto, pero la ruta acepta el método con `EqualFold` (`routing/weight.go:55`) y el proxy lo reenvía tal cual; Symfony/Laravel hacen `strtoupper` y ejecutan el DELETE sin token si el servidor acepta métodos en minúsculas (H-88 de la decimoséptima verificación, CA-07.6) · reproducido: contra el compose, `post /echo/m/1?_method=DELETE` → 200 y el `echo` recibe `method: post`, `query: _method=DELETE` · arreglo: `methodOverride` compara el método con `strings.EqualFold`, igual que la ruta (`routematch.go`) · test: `internal/gateway/gateway_test.go` (`TestCA_07_6_MethodOverrideIs400`, casos `post` y `Post` → 400; en rojo antes del arreglo)
- [x] **B-37** — Regresión de T-90 en CA-17.9: con una ruta manual `[HEAD]`, el re-registro omite la `get` del spec con la misma ruta (y al revés), y esa request da 404 · causa: `syncDiscovered` usa `shareMethod`, que desde C-09 pliega HEAD a GET; CA-17.9 no cambió con C-09 (H-90 de la decimoséptima verificación; también H-94 b) · reproducido: `scratchpad/v17/rev/sync_integration_test.go` de la decimoséptima (WARN `operation GET /h clashes with manual route HEAD /api/h` y solo `HEAD /api/h`; en `9cb2302` se creaban las dos) · arreglo: `shareMethod` recibe `headIsGet`; RN-29 (`checkAmbiguity`) pliega HEAD a GET y `syncDiscovered` compara estricto, como CA-17.9. Con eso, un `head` con otra auth junto a una GET manual ya no se omite como choque y RN-29 lo rechaza con 409, como pide CA-16.14 (H-94 b) · test: `internal/catalog/ambiguity_integration_test.go` (`TestCA_17_9_HeadAndGetAreDifferentMethods`: manual `[HEAD]` + `get` y manual `[GET]` + `head` con la misma auth crean las dos rutas sin WARN; `head` `none` junto a la GET manual `jwt` → 409 sin cambios; en rojo antes del arreglo), `internal/catalog/conflict_test.go` (`TestRN_29_HeadCountsAsGet`: estricto fuera de RN-29)
- [x] **B-38** — Con el plazo agotado en el pipeline, el intento sale igual y su 504 abre circuitos de servicios sanos · causa: si auth o rate limit tardan más que `REQUEST_DEADLINE_MS`, `remaining` da ≤ 0 y `time.AfterFunc` dispara en otra goroutine, así que `deadlineHit` todavía da `false` y el primer intento sale; con un upstream instantáneo el cliente recibe 200 con el plazo vencido, y si tarda 1 ms, 504 que `outcome` cuenta como `Failure` (H-101 de la decimonovena verificación, CA-13.6) · reproducido: `scratchpad/v19/conf/zero_test.go` (pipeline de 1,1 s y plazo de 1 s: 200 de 200 intentos al upstream, 196 con 200) y `scratchpad/v19/revisor/pre_test.go` (5 requests abren el circuito con el upstream sano; en semiabierto, el probe lo reabre) · arreglo: `RoundTrip` comprueba el tiempo restante de forma sincrónica después del permiso del breaker y antes del primer intento (y del presupuesto de reintentos): con restante ≤ 0, `done(resilience.Abandoned)` (libera el lugar del probe, T12), `gateway_upstream_errors_total{reason="deadline"}` y 504 sin llamar al upstream (C-12). Entre reintentos sigue el chequeo de `deadlineHit`: ahí ya hubo un intento fallido del upstream, que C-12 cuenta como falla (lo termina de ajustar T-94) · test: `internal/gateway/breaker_table_test.go` (`TestCA_13_6_NoAttemptWhenNothingIsLeft`: con un pipeline de 1,1 s y plazo de 1 s, 5 requests dan 504 sin intentos y el circuito sigue cerrado; en semiabierto, el lugar se libera. En rojo antes del arreglo: 200). Huecos de T-91 (H-105): `TestC10_T13_OutcomeOfAnEarlierStateIsIgnored/granted_while_closed,_fails_once_open` (`internal/resilience/table_test.go`) mata la mutación M1 y `TestC10_T07_ProbeStreamsAKnownBodyEvenWithRetries` (gateway) mata M2
- [x] **B-39** — Después del 503 de T6/T9 el handler sigue leyendo el body hasta el `ReadTimeout` · causa: el `Flush` manda el 503, pero el `defer outreq.Body.Close()` de `ReverseProxy` llega al `Close` del body del servidor, que descarta hasta 256 KiB leyendo hasta el EOF aunque la respuesta lleve `Connection: close`; la goroutine y la conexión quedan retenidas, la línea `request` y `gateway_request_duration` registran 10 s y el apagado ordenado las espera. La misma causa demora 10 s el 502 de un probe con body pendiente contra un upstream que rechaza la conexión, y lo deja sin resultado en vez de falla (H-102 de la decimonovena verificación, CA-14.1, CA-28.1) · reproducido: compose (503 en 0,00 s y `latency_ms` 10000; probe chunked contra `echo:9`: 502 a los 10,0 s y estado 2) y `scratchpad/v19/revisor/drain_test.go` · causa: tres `Close` que drenaban el body sin terminar: el `defer outreq.Body.Close()` de `ReverseProxy` (toma el body original, antes de que el transport lo envuelva), el `Close` de `http.Transport` dentro de `RoundTrip` ante un dial fallido, y el descarte de net/http antes de escribir los headers de una respuesta de error sin `Connection: close`. Además, con el `Flush` el 503 salía chunked y su terminador recién llegaba a los 10 s, así que el cliente tampoco tenía la respuesta entera · arreglo: `newProxy` envuelve el body en un `earlyCloseBody` antes de `ReverseProxy`; su `Close` cierra en segundo plano si el body no terminó (si terminó, como siempre). El `ErrorHandler` pone `Connection: close` en cualquier respuesta de error con el body sin terminar (`bodyPending`, que también ve el `clientBody` del transport); sale el `Flush` del 503. El servidor todavía descarta el body después de responder, antes de cerrar la conexión (acotado por el `ReadTimeout`); no se usó `Hijack` porque descarta lo que quedó en el buffer de la respuesta y obliga a escribirla a mano. D-26 corregida como detalle · test: `internal/gateway/breaker_table_test.go`: `TestC10_T06_RealServerAnswersWithoutWaitingForTheBody` (ahora lee el 503 entero y espera que el handler vuelva en < 1 s; en rojo antes: el 503 no terminaba), `TestC10_T11_RefusedConnectionFailsTheProbeWithoutWaitingForTheBody` (probe chunked sin terminar contra un puerto cerrado: 502 al instante y Open; en rojo antes: sin respuesta en 2 s) y `TestC10_T06_NoBodyKeepsTheConnection` (mata la mutación M3 y la de `bodyPending` siempre verdadero). Compose: 503 completo en 0,00 s con `latency_ms` 0 y probe chunked contra `echo:9` con 502 al instante y el circuito reabierto

- [x] **B-40** — Con body, la conexión al upstream no tenía timeout por intento: 1 solo intento, 504 a los 15 s, sin falla para el breaker ni reporte a la expulsión pasiva (H-109 y H-113 de la vigésima verificación, CA-13.1, CA-03.2, CA-03.4, CA-13.7, RN-11) · causa: desde T-94, `timeout_ms` arrancaba recién cuando el transport leía el EOF del body, y el transport conecta antes de leerlo; con una instancia que no acepta la conexión, solo el plazo cortaba el intento, sin resultado y con el contexto ya cancelado para `report` · reproducido: `TestCA_13_1_ConnectTimeoutIsRetriedWithABody/PUT` (504 a los 3 s con 1 conexión) y `TestCA_03_4_ConnectTimeoutRetriesOnTheOtherInstance` (504 en vez de 200 de la instancia sana) · arreglo (decidido por el usuario): `timeout_ms` arranca al empezar el intento, con o sin body; con body, `sentBody` lo pausa en la primera lectura (el transport lee el body solo una vez conectado) y lo vuelve a arrancar en el EOF, también en el `GetBody` de un reenvío. Un timeout de conexión es un error del intento como cualquier otro: reintento, `Failure` y error de la instancia. No se usó `httptrace.GotConn` para la pausa porque los upstreams falsos de los tests no lo disparan y la primera lectura del body ya lo implica. Se actualiza `TestCA_14_5_SlowClientBodyIsNotAFailure`: el transport que nunca empieza el body ahora es una conexión que no llega (502 y abre), y el caso de S-41 pasa a un upstream que lee el primer byte y deja de leer (`stallingUpstream`, 504 sin resultado). CA-13.7, S-41, D-08, D-27 y el README corregidos como detalle · test: `internal/gateway/realnet_test.go`, con el pool real de RNF-10 contra sockets reales: `TestCA_13_1_ConnectTimeoutIsRetriedWithABody` (GET y PUT contra un listener que nunca contesta el handshake TLS: 3 conexiones, 502, la instancia expulsada y el circuito abierto), `TestCA_03_4_ConnectTimeoutRetriesOnTheOtherInstance` (el PUT llega entero a la instancia sana), `TestCA_13_7_BodyResentOnANewConnectionHasItsOwnTimeout` (M12 de H-112: conexión vieja que se cierra a los 250 ms y reenvío con `Idempotency-Key` que contesta a los 250 ms con `timeout_ms` 400: 200 en 2 conexiones; con M12, 3) y `TestCA_14_5_DeadlineInTheBackoffAfterA503Fails` (M3 de H-112). Mutaciones en rojo: M3, M12, sin la pausa y sin el arranque al empezar el intento

- [x] **B-41** — Si los headers llegaban cuando vencía `timeout_ms`, la respuesta se usaba con el intento ya cancelado: 200 con el body cortado, logueado como 200 y contado como éxito (H-110 de la vigésima verificación, CA-13.7, CA-14.5, CA-28.1) · causa: el callback del timer no miraba si `stop` ya había pasado y marcaba `fired` antes de cancelar sin que `attempt` lo mirara con `err == nil`; si disparaba mientras `RoundTrip` devolvía los headers, la respuesta seguía con su contexto cancelado · reproducido: `TestCA_13_7_HeadersAtTheTimeoutAreNeverCut` (70 de 1200 respuestas cortadas) · arreglo: `fire` no cancela si `stop` llegó primero, y marca `fired` bajo el lock antes de cancelar; si `stop` encuentra que disparó, el intento es timeout aunque hayan llegado los headers (se cierra la respuesta y sigue como cualquier timeout: reintento, falla y error de la instancia) · test: `internal/gateway/realnet_test.go`, con el pool real contra `httptest.Server`: `TestCA_13_7_HeadersAtTheTimeoutAreNeverCut` (1200 requests, 8 en paralelo, con headers entre 15 y 25 ms y `timeout_ms` 20: cada una es 200 entera o 502, y hay de las dos), `TestCA_13_7_BodyEndingAfterTheHeadersStartsNoTimeout` (M11 de H-112: el upstream responde antes de leer un body que termina a los 300 ms, con full duplex como gRPC, y manda la respuesta 200 ms después: 200 entera con `timeout_ms` 100) y `TestCA_13_7_RealTransportTimesTheHeadersFromTheEndOfTheBody` (H-112: con `Content-Length` y chunked, el transport real lee el body hasta el EOF y un upstream colgado da 502 a los `timeout_ms`, no al plazo). Con el arreglo, M11 sola es equivalente (el timer que arranca después de los headers no cancela nada); sin las dos guardas, el test de M11 da rojo. Sin la guarda de `fire`, el de la carrera da rojo

- [x] **B-42** — Un error local del transport contaba como falla del upstream: un claim con un carácter de control abría el circuito y expulsaba instancias sanas (H-111 de la vigésima verificación, CA-11.2, RN-09, RN-11, CA-03.2) · causa: `InjectUserHeaders` ponía `sub` y los scopes sin `validHeader`; `http.Transport` rechazaba el header antes de pedir conexión, y `outcome` (`err != nil` → `Failure`) y `report` lo contaban contra el servicio y la instancia · reproducido: `TestCA_11_1_IdentityThatCannotBeAHeaderIs401` (502 en vez de 401) y `TestRN_11_TransportErrorsBeforeConnectingHaveNoResult/invalid_header` (circuito abierto e instancia expulsada) · arreglo: `authenticate` responde 401 `invalid token` sin llamar al upstream si la ruta tiene `InjectUserHeaders` y la identidad no puede ir en un header (`sendable`). En `attempt`, un error del transport antes de `GetConn` (de `httptrace`) que no sea del cliente ni de un contexto se envuelve en `errLocal`: no se reintenta, no se cuenta en métricas ni se reporta a la expulsión pasiva, y `outcome` da `Abandoned`. Supuestos: 401 `invalid token` (la spec no fijaba el status; anotado en CA-11.2 como detalle) y el 502 de siempre para `errLocal`. `fakeUpstream` llama a `GetConn` como lo hace net/http. CA-11.2 y D-27 corregidos como detalle · test: `internal/gateway/realnet_test.go`, con el pool real contra `httptest.Server`: `TestCA_11_1_IdentityThatCannotBeAHeaderIs401` (JWT HS256 real con `\n` en `sub`, `\r` en `scopes` y `\x00` en `scope`: 401 ×10 cada uno, 0 requests al upstream, circuito cerrado e instancia en rotación; con tab, 200), `TestRN_11_TransportErrorsBeforeConnectingHaveNoResult` (por tabla: conexión rechazada y timeout de conexión abren y expulsan; header inválido, ni una cosa ni la otra) y `TestCA_13_6_NoAttemptWithExactlyNothingLeft` (M7 y M23 de H-112: con `Options.Now` y un rate limiter que gasta justo el plazo, 50 requests dan 504 sin abrir ninguna conexión al upstream y con `reason="deadline"` 50; con M7 se abren de 4 a 12 conexiones). Mutaciones en rojo: M7, M23, sin `sendable`, sin `errLocal` y sin `errLocal` en `outcome`

- [x] **B-43** — Con `Expect: 100-continue`, un upstream sano fallaba: la espera del `100 Continue` contaba en `timeout_ms` (H-118 de la vigesimoprimera verificación, regresión de B-40; CA-13.7, CA-14.5, RN-11, S-41, CA-03.2; con H-125 y el `reason` de H-126) · causa: `Rewrite` reenviaba `Expect`, el transport mandaba los headers y esperaba el 100 hasta `ExpectContinueTimeout` (1 s) antes de leer el body, y desde B-40 el timer corre desde el inicio del intento hasta la primera lectura del body; un upstream que no manda 100 (RFC 9110 lo permite) daba timeout en cada intento. Aparte, `failReason` daba `timeout` también a un timeout de conexión · reproducido: `TestCA_13_7_ExpectContinueWaitIsNotTheUpstreamsFailure/no_100` (502 a 1,06 s) y `TestCA_13_1_ConnectTimeoutIsRetriedWithABody` (`reason="timeout"` 3 en vez de `connection`) · arreglo: `Rewrite` quita `Expect` (el servidor del gateway ya le contesta el 100 al cliente cuando el transport lee el body). En `attempt`, si el timer disparó sin `GotConn` (de `httptrace`), el error se envuelve en `errConnect` y `failReason` da `connection` (decidido por el usuario); `fakeUpstream` llama a `GotConn` como net/http, así que en los tests con fakes el timeout sigue siendo de headers. CA-29.4 y el paso 5 de la arquitectura corregidos como detalle · test: `internal/gateway/realnet_test.go`, con el pool real contra sockets reales: `TestCA_13_7_ExpectContinueWaitIsNotTheUpstreamsFailure` (el cliente pasa por el servidor público real con `Expect`; contra un upstream que no manda 100 y contra un `httptest.Server` que lo manda al leer el body: 6 × 200 en menos de 1 s, 6 requests en el upstream, circuito cerrado, instancia en rotación y sin `gateway_upstream_errors_total`), `TestCA_11_2_NoInjectUserHeadersAcceptsAnyIdentity` (A3 de H-125), `TestRN_11_LocalErrorWithRetriesIsNotRetried` (M1 de H-125: un intento, sin errores ni reintentos en las métricas), y en `TestCA_13_1_ConnectTimeoutIsRetriedWithABody` y `TestCA_13_7_RealTransportTimesTheHeadersFromTheEndOfTheBody` el `reason` de cada caso (H-126). Mutaciones en rojo: sin quitar `Expect`, sin `errConnect`, sin `connection` en `failReason`, A3 y M1. Con `-race -count=10`, estables

- [x] **B-44** — Un `target` largo hacía fallar el `INSERT` de auditoría: la escritura quedaba sin fila (H-38 de verificaciones anteriores, RN-14, CA-23.1) · causa: `audit_log.target` tiene un índice btree (`audit_log_target_idx`) que rechaza valores de más de ~2,7 kB después de comprimir, y `target` sale del path (`{id}`, `{name}`) sin tope · reproducido: `TestCA_23_1_LongTargetIsCutAndAudited` (0 filas para un 401 y un 403 con un `target` de 3000 caracteres) · arreglo (decidido por el usuario): `audit.Write`, el único punto de inserción (también el de `Store.Write` para los rechazos), recorta `target` a 128 caracteres (runas, sin cortar un UTF-8) y agrega `…` al final cuando corta (`clipTarget`). Supuesto: la marca es el sufijo `…`, sin columna nueva ni migración. Consecuencia: el filtro `target` de `GET /gateway/audit` (CA-23.3) encuentra esas filas por el valor recortado, no por el original · test: `internal/admin/audit_integration_test.go` (`TestCA_23_1_LongTargetIsCutAndAudited`, Postgres real: `DELETE /gateway/services/<3000 caracteres hex aleatorios>` sin token (401) y con el token readonly (403) deja una fila `denied` con los primeros 128 y `…`; con 3000 `a` no reproducía porque Postgres los comprime bajo el límite) e `internal/audit/write_test.go` (`TestCA_23_1_TargetIsCutTo128Characters`: corto, 128 exactos sin marca, 129, multibyte y el borde con multibyte, siempre UTF-8 válido). Sin el recorte, el de integración da rojo

- [x] **B-45** — Las escrituras de administración que fallaban con 404, 409, 413 o 5xx no dejaban fila de auditoría (H-38 de verificaciones anteriores, CA-23.1, RN-14) · causa: `trackWrite` solo auditaba 400, 401 y 403 (D-15 antes de la decisión de H-38); en los demás errores la transacción de la escritura no llegaba a commitear (o no existía) y nadie insertaba la fila · reproducido: `TestCA_23_1_FailedWritesAreAudited` (0 filas para 404 de ruta, 404 de servicio, 409 por ambigüedad, 413 y 502 de discovery) · arreglo (decidido por el usuario, opción 1): `trackWrite` audita toda escritura con status ≥ 400, 4xx como `denied` y 5xx como `error`. El 500 `table rebuild failed` de S-04 ya tiene su fila (la que `MarkError` pasa a `error`): `written` lo avisa por el contexto (`setAudited`, como `setTarget`) y no se inserta otra. Los logs no cambian (WARN para 400, 401 y 403; los demás errores ya loguean su causa), salvo el mensaje del `INSERT` fallido, que pasa a `audit of a failed write failed`. Las API keys no responden error después de commitear (la invalidación de la caché no falla la request), así que no hay otro caso de doble fila. D-15 ya estaba corregido; README actualizado · test: `internal/admin/audit_integration_test.go`, Postgres real: `TestCA_23_1_FailedWritesAreAudited` (por tabla: los cinco casos dejan una fila con `actor`, `action`, `target` y `result` que corresponden) y `TestCA_18_9_RebuildFailureHasOneAuditRow` (una sola fila para el 500 de S-04). `TestCA_23_2_RejectedWritesAreAudited` ya no espera que un 404 quede sin auditar. Mutaciones en rojo: sin `setAudited` y con los 5xx como `denied`

- [x] **B-46** — Un `target` con NUL o UTF-8 inválido hacía fallar el `INSERT` de auditoría: se podían probar tokens en el 9090 sin dejar filas (H-127 de la vigesimosegunda verificación, RN-14, CA-23.1, CA-23.2; con los tests de H-137 y H-138; en la v1.0, decidido por el usuario) · causa: B-44 acotaba el largo, pero Postgres no acepta `0x00` ni bytes UTF-8 inválidos en `text` (SQLSTATE 22021), y el `target` sale de `PathValue`, ya decodificado (`%00`, `%FF`), o del `name` del JSON. Con `ADMIN_TOKEN`, la consulta del catálogo fallaba igual: 500 en vez de 404 · reproducido: `TestCA_23_1_UnstorableTargetIsAudited` (0 filas para 401 con `%00` y `%FF`, 403 con `%C3%28` y 400 de `register` con `"a\u0000b"`; 500 para admin con `%00`; `\n` guardado crudo) · arreglo: `clipTarget` cambia cada control (C0, C1, NUL incluido) y cada byte inválido por U+FFFD (`strings.Map`, que ya convierte los bytes inválidos) antes de recortar; `serviceWrite` responde 404 sin consultar la base si el nombre no es UTF-8 válido o tiene NUL (los ids de rutas y API keys ya se validaban como UUID). README y D-15 corregidos como detalle · test: `internal/admin/audit_integration_test.go` (Postgres real: `TestCA_23_1_UnstorableTargetIsAudited`, siete casos con una fila cada uno y el `target` saneado, incluido un 404 de admin con 3000 `ñ` de H-140; `TestCA_18_9_RebuildFailureHasOneAuditRow` ahora mira `result = error`, H-137), `internal/admin/audit_test.go` (`TestCA_23_1_ServerErrorsAreAuditedAsError`, unitario con un `Auditor` falso: 500 de base en una ruta y en un servicio, 503 `routes not loaded` → una fila `error`; el 500 de S-04 y un 201 → ninguna; mata `>= 500` → `>= 502`, H-138) e `internal/audit/write_test.go` (NUL, inválido, controles y el recorte después de sanear)

- [x] **B-47** — Con `timeout_ms` mayor a 10 s, un handshake TLS colgado se cortaba a los 10 s y contaba como `reason="timeout"` (H-131 de la vigesimosegunda verificación, CA-13.7, CA-29.4; con los fakes de H-139; en la v1.0, decidido por el usuario) · causa: `newTransport` heredaba de `DefaultTransport` el `TLSHandshakeTimeout` de 10 s y el dial de 30 s, que cortaban antes que `timeout_ms` (admite hasta 300 000), y B-43 solo marcaba `errConnect` cuando disparaba el timer propio: el timeout de net/http (un `net.Error` con `Timeout()`) salía como `timeout` · reproducido: `TestCA_29_4_HandshakePastTenSecondsIsAConnectionError` (502 a los 10,01 s en vez de 10,5) y el caso `tlsTimeout` de `TestCA_29_4_UpstreamErrorReasons` (`timeout` en vez de `connection`) · arreglo: el pool usa un `net.Dialer` sin timeout (con el keep-alive de 30 s de siempre) y `TLSHandshakeTimeout = 0`: manda `timeout_ms`. (Corregido en B-49: el plazo de la request no acotaba el dial ni el handshake, porque net/http los hace con `context.WithoutCancel`; ahora su tope es ese plazo.) En `attempt`, cualquier error del transport después de `GetConn` y sin `GotConn` (con la request todavía viva) se envuelve en `errConnect`. Los upstreams falsos llaman a `traceConn` (`GetConn` y `GotConn`) como net/http, o solo a `askConn` los que modelan un host que no acepta la conexión (`hungUpstream`, `bodyUpstream` sin leer, `fakeUpstream{noConn}`) (H-139). D-08 corregido como detalle · test: `internal/gateway/realnet_test.go` (`TestCA_29_4_HandshakePastTenSecondsIsAConnectionError`, pool real contra un listener que nunca contesta el handshake, `timeout_ms` 10500: 502 a los ~10,5 s con `reason="connection"`; tarda eso en tiempo real y corre con `t.Parallel`) y `internal/gateway/breaker_test.go` (`TestCA_29_4_UpstreamErrorReasons`: `timeout_ms` vencido sin conexión y el timeout propio del transport → `connection`; los de headers siguen como `timeout`). Mutaciones en rojo: sin la clasificación y con el `TLSHandshakeTimeout` de 10 s. Sin test: quitar el timeout de 30 s del dial (pediría un test de más de 30 s)

- [x] **B-48** — Las grafías con `_` de los headers de reenvío del cliente (`X_Forwarded_Proto`, `X_Forwarded_For`, `X_Forwarded_Host`) llegaban intactas al upstream (H-128 de la vigesimosegunda verificación, S-06, CA-04.5, CA-04.6; con el test de `X-Forwarded-Host` de H-139; en la v1.0, decidido por el usuario) · causa: `ReverseProxy` en modo `Rewrite` solo borra los nombres canónicos y `setForwarded` solo pisa esos; WSGI, PHP y Rack leen la grafía con `_` como la misma variable `HTTP_X_FORWARDED_*` y suelen dejarla ganar, así que un cliente no confiable volvía a fijar `https` o su IP. Es la misma clase que B-25 cerró para `X-User-ID` · reproducido: `TestS_06_UnderscoreSpellingsOfForwardingHeadersAreDropped` (las cuatro grafías llegaban al upstream, con y sin `TRUSTED_PROXIES`) · arreglo: `setForwarded` borra, antes de fijar los suyos, toda clave que con `equalFoldDash` coincida con `Forwarded`, `X-Forwarded-For`, `-Host` o `-Proto`; la grafía con `_` no se respeta tampoco desde un proxy confiable (solo el nombre canónico, como hasta ahora). S-06 y la arquitectura corregidas como detalle. H-129 (`X-Forwarded-Prefix`, `X-Real-IP` y demás) y H-130 (XFF desde un peer no confiable) siguen para `/cambio` · test: `internal/gateway/gateway_test.go`, con el transport real contra `httptest.Server`: `TestS_06_UnderscoreSpellingsOfForwardingHeadersAreDropped` (con y sin proxy confiable: ninguna grafía con `_` llega y los tres canónicos quedan como los fija el gateway) y `TestCA_04_5_ForwardedHeadersAndNoHopByHop`, que ahora manda `X-Forwarded-Host: evil.example` y espera un solo valor, el `Host` recibido (H-139)

- [x] **B-49** — Desde B-47, el dial y el handshake TLS de un intento cortado quedan vivos sin límite: un upstream que acepta TCP y no contesta retiene sockets y goroutines del gateway para siempre · S · causa: B-47 quitó del pool el `Timeout` del dial y el `TLSHandshakeTimeout` suponiendo que el contexto de la request los corta, pero `net/http` hace el dial con `context.WithoutCancel` (`transport.go:1596` de go1.27) y solo `CloseIdleConnections` lo cancela; `timeout_ms` y el plazo cortan el intento a tiempo (502), y el dial sigue. Con un SYN descartado, el tope es el del kernel (~127 s) (H-141 de la vigesimotercera verificación, Alto, decidido por el usuario; RNF-10, CA-13.7, CA-29.4; con los tests de H-149 y H-150; en la v1.0) · reproducido: compose con un upstream `https://` que acepta y no contesta, 100 requests con `timeout_ms` 200: el proceso del gateway pasa de 15 a 116 descriptores y no baja; `TestV23_HangingHandshakeLeak`, `TestReviewerHandshakeLeak` y `TestPoC23_TLSHandshakeRetention` (`scratchpad/v23/`: 30 sockets y 93 goroutines vivos a los 14 s; con los timeouts de antes de B-47, vuelven a la base a los 10 s) · arreglo: `newTransport(limit)` recibe el plazo de la request (`REQUEST_DEADLINE_MS`, desde `newRoundTripper` con el mismo default que el pipeline) y lo usa como `net.Dialer.Timeout` y `TLSHandshakeTimeout`: ningún `timeout_ms` válido queda cortado y el dial abandonado termina a más tardar en ese plazo (corregido en B-51: no valía para WebSocket, exento del plazo, y el dial y el TLS sumaban hasta 2 × plazo) · test: `internal/gateway/realnet_test.go` (`TestRNF_10_AbandonedHandshakesAreReleased`: 30 requests contra un upstream que acepta y no contesta, con plazo de 1 s; goroutines, descriptores y sockets del upstream suben y vuelven a la base), `internal/gateway/realnet_linux_test.go` (`TestCA_13_7_DialGetsAllOfTimeoutMS`, listener con backlog 0 que descarta los SYN: 502 a los ~1,5 s como `connection`; `TestRNF_10_PoolDialIsCappedAtTheDeadline`: el dial del pool sin contexto cancelable termina en el plazo), `internal/gateway/gateway_test.go` (`TestRNF_10_UpstreamPool`: `TLSHandshakeTimeout` = plazo) e `internal/admin/audit_integration_test.go` (`TestCA_23_1_UnstorableTargetIsAudited`: 404 de admin con `x%FFy` y con `x%C3%28/deactivate`, H-149). Mutaciones en rojo: sin el tope (fugas: 90 goroutines y 60 descriptores retenidos; dial: 2 min 14 s), `Dialer.Timeout` de 50 ms (P04), `TLSHandshakeTimeout` de 10 s (P03) (el unitario no fijaba `Dialer.Timeout`: P02 solo lo mataba el test del dial, en Linux; lo cubre B-51) y sin la guarda de UTF-8 de `serviceWrite` (C01). En el sandbox, `make build` necesita la CA del proxy: se verificó con un Dockerfile temporal fuera del repo (imagen de 6,9 MB)
  - Qué (decidido por el usuario): el pool usa como tope del dial (`net.Dialer.Timeout`) y de `TLSHandshakeTimeout` el plazo de la request, `REQUEST_DEADLINE_MS` (`Options.RequestDeadline`, 15 s por defecto): es lo máximo que puede vivir una request, así que ningún `timeout_ms` válido queda cortado (CA-13.7 y CA-29.4 siguen como están) y el dial de un intento abandonado termina a más tardar en ese plazo. No es el `timeout_ms` de cada ruta. `newTransport` recibe el plazo (desde `newRoundTripper`, con el mismo default que el pipeline).
  - Docs: corregir la nota de B-47 ("el plazo de la request sigue acotando todo") y D-08 en `03-arquitectura.md` (el pool tiene como tope de dial y de handshake `REQUEST_DEADLINE_MS`), como corrección de detalle con su historial.
  - Tests (con el pool real contra sockets reales, sin fakes):
    - **Test permanente de fugas** (`TestRNF_10_AbandonedHandshakesAreReleased`, decidido por el usuario): upstream `https://` que acepta TCP y nunca contesta (como `hangingTLS`); `RequestDeadline` corto (por ejemplo 1 s) y `timeout_ms` 100; N requests concurrentes (por ejemplo 30, con `cb_max_failures` alto para que lleguen todas). Mide goroutines (`runtime.NumGoroutine`) y descriptores abiertos del proceso (`/proc/self/fd` en Linux; con `t.Skip` donde no exista) antes, justo después (deben haber subido: prueba que el escenario se armó) y después del tope + margen (deben volver a la base, con tolerancia chica). También cuenta los sockets del lado del upstream que siguen abiertos (deben llegar a 0). Sin el tope, rojo.
    - H-150: `TestCA_13_7_DialGetsAllOfTimeoutMS`, un dial que tarda (listener con backlog 0 que descarta los SYN, `//go:build linux`, `t.Skip` si el kernel no los descarta): con `timeout_ms` 1500 y el plazo mayor, 502 a los ~1,5 s con `reason="connection"`; muere con un `Dialer.Timeout` menor (P04). Base: `scratchpad/v23/tests/prop/dial_prop_test.go`.
    - H-150: un unitario que fije que `newTransport(d)` tiene `TLSHandshakeTimeout == d` y un dialer con `Timeout == d` (mata P02, P03 y P04 sin tiempo real).
    - H-149: en `TestCA_23_1_UnstorableTargetIsAudited`, los casos 404 de admin con `DELETE /gateway/services/x%FFy` y `POST /gateway/services/x%C3%28/deactivate` (Postgres real; base: `scratchpad/v23/tests/prop/audit_integration_test.go`). Mata C01.
  - Cubre: RNF-10, CA-13.7, CA-29.4, CA-23.1 · `docs/05-verificacion.md` (H-141, H-149, H-150)
  - Archivos: `internal/gateway/proxy.go`, `internal/gateway/server.go`, tests en `internal/gateway/` y `internal/admin/audit_integration_test.go`; `docs/03-arquitectura.md`
  - Hecho cuando: los tests de arriba en verde y rojos sin el arreglo (el de fugas sin el tope; el de dial con P04; el unitario con P02, P03 y P04; el de H-149 con C01), y tests, lint y build en verde.

- [x] **B-50** — La stdlib go1.27.2 tiene GO-2026-6809 (`crypto/x509` no desconfía de intermedios comprometidos) y el código llega a `Certificate.Verify` en todo cliente TLS: upstreams `https`, JWKS, discovery y OTLP (H-152 de la vigesimocuarta verificación, Alto, decidido por el usuario; en la v1.0) · S
  - Qué: go1.27.3 en `go.mod` (directiva `go`), en la imagen base del `Dockerfile` (`golang:1.27.3@sha256:…`, con el digest de la imagen oficial) y en `.claude/nube/setup.sh` (`GOTOOLCHAIN` y la imagen que se precarga). El CI toma la versión de `go.mod` (`go-version-file`).
  - Docs: historial de `03-arquitectura.md` (versión de Go), como detalle. `setup.sh` se pega a mano en la configuración del entorno de la nube: avisarle al usuario que lo actualice.
  - Cubre: RNF de seguridad de dependencias (CI con `govulncheck`) · `docs/05-verificacion.md` (H-152)
  - Archivos: `go.mod`, `Dockerfile`, `.claude/nube/setup.sh`, `docs/03-arquitectura.md`
  - Hecho cuando: `govulncheck ./...` sin vulnerabilidades, `make build` en verde (imagen < 20 MB) y tests, lint y build en verde.
  - Nota: causa: la toolchain y la imagen base fijaban go1.27.2, publicada antes del aviso. Reproducido: `govulncheck ./...` con go1.27.2 da GO-2026-6809 (traza `internal/obs/otlp.go:51` → `x509.Certificate.Verify`); con go1.27.3, "No vulnerabilities found". Digest del índice multiarquitectura de `golang:1.27.3` tomado con `docker buildx imagetools inspect`. Sin test propio: lo cubre el `govulncheck` del CI. `make build` con go1.27.3: imagen de 18 516 480 bytes (copia vendorizada, por la CA del proxy del sandbox). Hay que volver a pegar `.claude/nube/setup.sh` en la configuración del entorno de la nube.

- [x] **B-51** — Desde B-49, el pool corta el dial y el handshake TLS en `REQUEST_DEADLINE_MS`, y WebSocket está exento del plazo (RN-26): una ruta WebSocket con `timeout_ms` mayor que el plazo da 502 al vencer el plazo, no al vencer `timeout_ms` (H-153 de la vigesimocuarta verificación, Alto, ❌ CA-13.7; con H-154 y H-155; en la v1.0, decidido por el usuario, opción b) · M
  - Causa: B-49 eligió como tope el plazo suponiendo que siempre corta antes que `timeout_ms`, y eso solo vale en HTTP. Además, el dial y el TLS tienen topes separados en serie: una conexión abandonada vive hasta 2 × plazo (H-154).
  - Reproducido: compose con `REQUEST_DEADLINE_MS` 3000 y una ruta WebSocket con `timeout_ms` 6000 contra un upstream que acepta TCP y no contesta → 502 a los 3,00 s. `TestReviewerWSHandshakeCappedAtDeadline` (`scratchpad/v24/revisor/`), `scratchpad/v24/tests/probe/` y `TestPoC_DialPlusTLSIsTwiceTheLimit` (`scratchpad/v24/seguridad/`: 6,03 s con un límite de 4 s).
  - Qué (decidido por el usuario):
    - Tope por intento igual a su `timeout_ms` (el de la ruta, 5 s si es ≤ 0), en HTTP y en WebSocket. El intento guarda ese límite en el contexto de la request: los valores sobreviven al `context.WithoutCancel` de net/http.
    - Un solo contexto para el dial y el handshake: un `DialTLSContext` (y el `DialContext` para `http://`) propio lee el límite y hace el dial y `HandshakeContext` bajo un único `context.WithTimeout(context.WithoutCancel(ctx), límite)`. Devuelve un `*tls.Conn` para que net/http siga negociando h2 por ALPN, con el `ServerName` y la configuración de `TLSClientConfig`. Así cierra H-154.
    - Sin límite en el contexto (por ejemplo, otro llamador del pool), un tope por defecto: el plazo de la request, como hoy.
    - `TLSHandshakeTimeout` y `Dialer.Timeout` del pool quedan como respaldo o se quitan, según lo que haga falta con el dial propio.
    - Las conexiones idle del pool no cambian: el límite solo afecta a las conexiones nuevas.
  - Docs: corregir el comentario de `newTransport`, D-08 en `03-arquitectura.md` (tope por intento = `timeout_ms`, un solo contexto) y la nota de B-49 ("ningún `timeout_ms` válido queda cortado", "el unitario mata P02 a P04"), como corrección de detalle con su historial.
  - Tests (con el pool real contra sockets reales):
    - H-153: `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`: ruta WebSocket con `timeout_ms` 2500 y `RequestDeadline` 1 s contra `hangingTLS` → 502 a los ~2,5 s, no a 1 s (base: `scratchpad/v24/tests/probe/zz_probe_test.go`).
    - H-154: un connect tardío seguido de un TLS colgado termina dentro del límite (no 2 ×). Base: `TestPoC_DialPlusTLSIsTwiceTheLimit`.
    - H-155: un unitario que no dependa de Linux ni de tiempo real: el dialer (o la función que arma el contexto del dial) usa el límite del intento, y el valor por defecto, con un límite > 30 s y otro > 10 s para matar M05 y M08 (`scratchpad/v24/tests/mut/`).
    - Siguen como guarda: `TestRNF_10_AbandonedHandshakesAreReleased` (el de fugas de B-49), `TestCA_13_7_DialGetsAllOfTimeoutMS`, `TestRNF_10_PoolDialIsCappedAtTheDeadline` (ajustado al tope nuevo) y `TestCA_29_4_HandshakePastTenSecondsIsAConnectionError`.
  - Cubre: CA-13.7, CA-29.4, CA-05.4, RN-26, RNF-10 · `docs/05-verificacion.md` (H-153, H-154, H-155)
  - Archivos: `internal/gateway/proxy.go`, `internal/gateway/transport.go`, `internal/gateway/websocket.go`, `internal/gateway/server.go`, tests en `internal/gateway/`; `docs/03-arquitectura.md`
  - Hecho cuando: los tests nuevos en verde y en rojo con el código de B-49 (el de WebSocket y el de 2 ×) y con M05 y M08 (el unitario); el de fugas sigue en verde; tests, lint y build en verde.
  - Depende de: B-49
  - Nota: arreglo en `proxy.go`: `withConnectLimit` (`attempt` deja `timeout_ms` y si es WebSocket; en HTTP, `min(timeout_ms, plazo que queda)`) y `connectContext` (un solo `context.WithTimeout` para el dial y el TLS, o el plazo como respaldo). `DialContext` y un `DialTLSContext` propio lo usan; el TLS clona `TLSClientConfig` (net/http ya sumó `h2`), pone el `ServerName` y, para WebSocket, quita `NextProtos` como hace net/http con `onlyH1`, que no aplica a un dial propio. `TLSHandshakeTimeout` = plazo queda solo para el camino por proxy HTTP (H-159, v1.1). Supuesto: en HTTP el límite es `min(timeout_ms, plazo que queda)`, porque el intento no vive más que el plazo y así un dial abandonado no dura hasta 300 s. Reproducido: `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline` (502 a 1,00 s con B-49) y `TestRNF_10_LateConnectAndHangingHandshakeShareTheLimit` (3,0 s = dial de ~1 s + 2 s de TLS). `TestRNF_10_AbandonedHandshakesAreReleased` sigue como guarda; su precondición pasa a contar las conexiones aceptadas por el upstream, porque los handshakes ahora terminan con el intento. Tests: `internal/gateway/gateway_test.go` (`TestRNF_10_ConnectLimitIsTheAttempts`, unitario sin tiempo real ni Linux: el deadline del contexto, también por encima del respaldo, y un límite vencido que corta los dos dials; `TestCA_05_5_WebSocketDialStaysOnHTTP1`: contra un upstream h2, el dial de WebSocket negocia HTTP/1.1), `realnet_test.go` y `realnet_linux_test.go` (`droppingListener` devuelve además `release`). Mutaciones en rojo: sin tope (unitario, fugas y dial), tope del intento ignorado (unitario y WebSocket), `min(límite, 30 s)` (unitario), sin quitar `NextProtos` (h2) y `attempt` sin límite. Sin atajos `ponytail:`. Compose (`REQUEST_DEADLINE_MS` 3000, upstream que acepta y no contesta): WebSocket con `timeout_ms` 6000 → 502 a los 6,00 s (antes 3,00); 100 requests con `timeout_ms` 200 → los descriptores quedan en la base (16 → 16).

- [ ] **B-52** — Con `timeout_ms` mayor que lo que queda de `REQUEST_DEADLINE_MS`, el tope de conexión de B-51 (`min(timeout_ms, restante)`) vence en el mismo instante que el plazo y a veces le gana: 502 `upstream unavailable`, `reason="connection"`, falla del breaker y error de la instancia, en vez de 504 `gateway timeout` sin resultado (H-161 de la vigesimoquinta verificación, Alto, ❌ CA-13.6; con los tests de H-162 y H-163; en la v1.0, decidido por el usuario, opción a) · M
  - Causa: dos timers con el mismo vencimiento (el plazo de la request y el `context.WithTimeout` del dial) y la clasificación del resultado depende de cuál dispara primero. Ya pasaba antes de B-51, pero rara vez; el `min` de B-51 hizo que coincidan siempre.
  - Reproducido: compose con `REQUEST_DEADLINE_MS` 3000, ruta con `timeout_ms` 6000 y `retry_count` 0 contra un upstream que acepta TCP y no contesta: de 100 requests concurrentes, 31 dan 502 (`connect timeout: context deadline exceeded`), dos veces. `TestV25_DeadlineVsConnectLimitRace` (`scratchpad/v25/race/`, 200 concurrentes con plazo 300 ms): 13 a 51 × 502 en `84f9cf4`; 0 a 13 en `93d8de4`.
  - Qué (decidido por el usuario, opción a):
    - Si el plazo de la request ya venció cuando falla el intento, el resultado se clasifica como plazo, cualquiera sea el error: 504 `gateway timeout` (o 408 si todavía esperaba el body, CA-13.6), `reason="deadline"`, y para el breaker sigue HU-14 (sin resultado, salvo que un intento anterior de la misma request ya haya fallado por el upstream, C-12). No cuenta como error de la instancia (CA-03.2).
    - "Vencido" se decide por el plazo de la request (su cancelación con causa `DeadlineExceeded`, o `now()` contra el vencimiento), no por el tipo de error, así no depende de qué timer dispara primero.
    - No cambia el tope de conexión de B-51 ni WebSocket (exento del plazo, RN-26). Fuera de ese caso, un timeout de conexión sigue siendo error de conexión (CA-13.7, CA-29.4).
  - Tests (con el pool real contra sockets reales, donde haga falta):
    - H-161: `TestCA_13_6_DeadlineWinsOverConnectLimit`: 200 requests concurrentes con `timeout_ms` 6000 y plazo 300 ms contra `muteTLS` → todas 504, 0 fallas del breaker, `gateway_upstream_errors_total{reason="deadline"}` = 200 y sin `reason="connection"`; y un caso con `retry_count` donde el último intento vence con el plazo (504, falla por el intento anterior). Base: `scratchpad/v25/race/zz_race_test.go`.
    - H-162: unitario sin red ni tiempo real que capture el contexto que `attempt()` le pasa al pool (un RoundTripper de borde que guarde `out.Context()`) y compruebe el deadline de `connectContext`: WebSocket con `timeout_ms` > plazo (tope = `timeout_ms`), HTTP con `timeout_ms` < restante (tope = `timeout_ms`) y HTTP con `timeout_ms` > restante (tope = restante). Tiene que matar M1 (`limit := time.Hour`) y M5 (sin el `min`) de `scratchpad/v25/mut/`, y M6 (`min` también en WebSocket) sigue en rojo.
    - H-163: WebSocket de punta a punta contra un upstream TLS con h2 (`EnableHTTP2`, `NextProtos` `h2, http/1.1`) → 101 y eco, más un request HTTP al mismo upstream con `ProtoMajor == 2`. Tiene que matar M3 (`withConnectLimit(ctx, limit, false)`) y M4 (`ws := true`). Base: `TestReviewerWSOverH2CapableUpstream` (`scratchpad/v25/revisor/`).
    - Siguen como guarda: `TestCA_13_7_*`, `TestRNF_10_*`, `TestCA_29_4_*` y `TestCA_05_5_*`.
  - Docs: si cambia cómo se clasifica el resultado, D-08 o la sección de resiliencia de `03-arquitectura.md` como corrección de detalle con su historial; la nota de B-51 ("tope del intento ignorado" solo moría en `proxy.go`).
  - Cubre: CA-13.6, CA-13.7, CA-14.5, RN-11, CA-29.4, CA-05.5, RNF-10 · `docs/05-verificacion.md` (H-161, H-162, H-163)
  - Archivos: `internal/gateway/transport.go`, tests en `internal/gateway/`; `docs/03-arquitectura.md`
  - Hecho cuando: `TestCA_13_6_DeadlineWinsOverConnectLimit` en verde y en rojo con el código de `84f9cf4`; M1, M3, M4, M5 y M6 en rojo con `go test -overlay`; tests, lint y build en verde.
  - Depende de: B-51

## Fase 8 · Refinamiento
Hallazgos de la undécima verificación que no bloquean y los ⚠️ que quedan en la matriz de `docs/05-verificacion.md`.

**Requisito de la fase (condiciones de entrega):** hasta que se cumplan, cualquier entrega se hace con estas restricciones, anotadas en `docs/06-entrega.md`:
- El gateway no se expone a internet hasta que estén hechas T-25 (Auth) y T-38/T-47 (timeouts) (H-07, H-09).
- No se cambia el `public_prefix` de un servicio ya registrado hasta T-21 (CA-17.10): las rutas viejas pierden el strip (H-27).
- Duodécima verificación: las dos condiciones de arriba ya se cumplen (T-21, T-25, T-38, T-47). Se suma una: el gateway no se expone a internet hasta B-23 y B-25 (H-31, H-33). B-23 y B-25 quedaron hechas el 2026-10-18.
- Decimotercera verificación: B-25 confirmada; B-23 no cerraba el body que gotea ni el WebSocket (H-48, H-49), que cierra B-27 (2026-10-18). Falta que la próxima `/verificar` lo confirme. Se suma otra condición: no declarar rutas con distinto `auth_type`, `auth_scopes` o `rate_limit_rpm` bajo el mismo prefijo estático hasta T-83 (C-05, H-50); T-83 quedó hecha el 2026-10-19, falta que la próxima `/verificar` lo confirme.
- Decimocuarta verificación: B-27 y T-83 (caso de H-50) confirmadas contra el compose; se levanta la condición de exponer a internet. La condición de C-05 queda así: no declarar bajo el mismo prefijo estático rutas con distinto `auth_type`, `auth_scopes` o `rate_limit_rpm` cuyos patrones solo difieran después de una `}` o en la `/` final, hasta T-84 (H-57, H-61). Se suma otra: no usar `{` a mitad de segmento (`/v{n}`) en rutas protegidas mientras haya clientes con `REGISTER_TOKEN` que no sean de total confianza, hasta T-85 (H-58).
- Decimoquinta verificación: T-84 y T-85 confirmadas contra el compose; se levantan las dos condiciones de la decimocuarta. Se suman dos, hasta T-88 y T-89 (C-08): no declarar, bajo el mismo prefijo estático, una ruta con texto entre dos `{…}` (`{a}.{b}`) o con `//` en el `path_pattern` junto a otra con distinto `auth_type` o `auth_scopes` (H-68, H-72); y no exponer a internet servicios con muchas rutas bajo un mismo prefijo sin un tope de largo de request delante, como el proxy o el balanceador (H-71).
- Decimosexta verificación: T-88 y T-89 confirmadas contra el compose; se levantan las dos condiciones de la decimoquinta. Se suma una, hasta T-90 (C-09, H-81; en la v1.0, decidido por el usuario): no declarar en un mismo patrón una ruta `HEAD` con distinta auth que la `GET`, ni rutas por método con distinta auth delante de upstreams que aceptan override de método. H-82, H-83 y H-84 a H-86 quedan para la v1.1. T-90 quedó hecha el 2026-10-19; falta que la próxima `/verificar` lo confirme contra el compose.
- Decimoséptima verificación: T-90 confirmada contra el compose; se levanta la condición de HEAD de la decimosexta, pero los pares `jwt` `[GET]` + `none` `[HEAD]` del mismo patrón guardados antes de C-09 se revisan a mano (H-94 a). Sigue la de los upstreams que aceptan override de método (S-39), ahora también para `post` en minúsculas (hasta B-36) y para nombres que PHP pliega a `_method` (H-89, pendiente de decisión). Se suma: hasta B-35, un servicio con el circuito abierto se puede mantener en 503 desde un solo cliente si tiene alguna ruta que acepte POST sin auth. B-34, B-35, B-36 y B-37 entran en la v1.0; H-91 a H-94 a/b, en la v1.1.
- Decimoctava verificación: B-34 a B-37 confirmadas (B-36 y B-37 contra el compose); se levantan las condiciones de `post` en minúsculas y del semiabierto retenido por POST lentos. H-89 queda como riesgo aceptado en S-39 (decidido por el usuario): la condición de los upstreams con override de método activo sigue y lo cubre. Se suma, hasta T-91 (C-10, H-95 y H-96): un servicio que solo recibe bodies chunked o de más de 1 MB no sale de Open sin una request sin body (por ejemplo, un `GET` a mano). Antes de re-registrar, revisar a mano las duplicadas de antes de C-08 con `pinned_fields` (H-97). H-97, H-98 y H-99 van a la v1.1.
- Decimonovena verificación: T-91 y T-93 confirmadas contra el compose; se levanta la condición del servicio que solo recibe bodies en streaming. Se suma, hasta T-94 (C-12, H-100): rate limit en las rutas `none` con body de los servicios críticos y `timeout_ms` holgado respecto de la latencia del upstream. Siguen las de H-94 a, S-39 (H-89) y H-97. B-38 (H-101) y B-39 (H-102) van a la v1.0. Los Bajos (H-103, H-104, H-106, H-107 en el código, H-108) y el resto de H-105 van a la v1.1.
- Vigésima verificación: B-38, B-39 y T-94 confirmadas contra el compose; se levanta la condición de la decimonovena (rate limit en las rutas `none` con body y `timeout_ms` holgado). Se suma, hasta B-40 (H-109): `health_fail_threshold` bajo en los servicios con POST/PUT críticos, porque el health poller es lo único que saca de rotación una instancia que no acepta conexiones. Siguen las de H-94 a, S-39 (H-89) y H-97. B-40 (H-109, H-113), B-41 (H-110) y B-42 (H-111) van a la v1.0, con los tests de H-112 (M3, M7, M11, M12, M23 y el transport real). Los Bajos (H-114 a H-117 y el resto de H-112: M22, la aserción del ejector en `breaker_test.go:347`, los 3 intentos de `TestC12_HangingUpstreamOpensWithTheDefaults`, la línea `request` en el camino de B-39 y la red real de `TestC10_T11_RefusedConnection…`) van a la v1.1.
- Vigesimoprimera verificación: B-40, B-41 y B-42 confirmadas (B-40 y B-42 contra el compose); se levanta la condición de la vigésima (`health_fail_threshold` bajo). Se suma, hasta B-43 (H-118): no exponer a internet rutas con body y `timeout_ms` < 1000 delante de upstreams que no mandan `100 Continue`, salvo que un proxy delante del gateway quite `Expect`. Siguen las de H-94 a, S-39 (H-89) y H-97. B-43 (H-118, H-125 y el `reason` de H-126) va a la v1.0; H-119 a H-124 y el resto de H-126 van a la v1.1. H-38 (decidido por el usuario): B-44 (recorte de `target`) y B-45 (auditar toda escritura con status ≥ 400) van a la v1.0; T-95 (retención de `audit_log`, 90 días por defecto) va a la v1.1, bloqueada hasta un `/cambio` de RN-14.
- Vigesimosegunda verificación: B-43, B-44 y B-45 confirmadas contra el compose; se levanta la condición de la vigesimoprimera (`Expect` con `timeout_ms` < 1000). B-46 (H-127, con H-137 y H-138), B-47 (H-131, con los fakes de H-139) y B-48 (H-128, con el test de `X-Forwarded-Host` de H-139) van a la v1.0, decidido por el usuario, y quedaron hechas el 2026-10-20; falta que la próxima `/verificar` lo confirme. Hasta H-129 y H-130 (`/cambio` de CA-04.5): un proxy delante del gateway que descarte los `X-Forwarded-*` no estándar y `X-Real-IP` del cliente, o upstreams que no los lean. El 9090 solo desde la red de administración (H-135). H-132 a H-136 y H-140 van a la v1.1. C-13 (H-129, H-130) va a la v1.0 como T-96, hecha el 2026-10-20: se levanta la condición del proxy que descarte los `X-Forwarded-*` no estándar y `X-Real-IP`; falta que la próxima `/verificar` lo confirme contra el compose. En cualquier entrega a Kubernetes, `TRUSTED_PROXIES` lleva el CIDR del Ingress o del balanceador: si no, el rate limit por IP y los upstreams ven a todos los clientes con la misma IP (S-06).
- Vigesimotercera verificación: B-46, B-47, B-48 y T-96 confirmadas contra el compose; se levanta la condición del proxy que descarte los `X-Forwarded-*` no estándar y `X-Real-IP` de la lista de CA-04.8. B-49 (H-141, Alto, con los tests de H-149 y H-150) va a la v1.0, decidido por el usuario. B-49 quedó hecha el 2026-10-20 (se levanta el monitoreo de `process_open_fds` y `go_goroutines` como condición); falta que la próxima `/verificar` lo confirme. Hasta el `/cambio` de H-142: upstreams que no lean los headers de reenvío fuera de la lista de CA-04.8, o un proxy que los descarte. Por el criterio del usuario, H-142 a H-148, H-151 y todos los Medios y Bajos anteriores (H-46 y H-75 a incluidos) van a la v1.1.
- Vigesimocuarta verificación: B-49 confirmada contra el compose (los descriptores vuelven a la base al vencer el plazo); se levanta la condición de monitorear `process_open_fds` y `go_goroutines` por H-141 (se sigue recomendando por H-156 y H-157). B-50 (H-152, go1.27.3) y B-51 (H-153, con H-154 y H-155; tope por intento = `timeout_ms`) van a la v1.0, decididas por el usuario. Se suma, hasta B-51: ninguna ruta WebSocket con `timeout_ms` mayor que `REQUEST_DEADLINE_MS`. B-50 y B-51 quedaron hechas el 2026-10-21; falta que la próxima `/verificar` lo confirme. H-156 a H-160 van a la v1.1.
- Vigesimoquinta verificación: B-50 y B-51 confirmadas (B-51 contra el compose: WebSocket con `timeout_ms` 6000 y plazo 3000 da 502 a los 6,00 s); se levanta la condición de la vigesimocuarta (WebSocket con `timeout_ms` mayor que el plazo). B-52 (H-161, Alto, ❌ CA-13.6, opción a; con los tests de H-162 y H-163) va a la v1.0, decidido por el usuario. Se suman, para cualquier entrega: en Kubernetes, sin `HTTP_PROXY`/`HTTPS_PROXY` en el pod del gateway, o con los upstreams en `NO_PROXY` (H-159); monitorear `process_open_fds` y `go_goroutines` con alerta (H-156, H-157, H-164), y rutas WebSocket con `timeout_ms` corto (H-164). H-164 a H-167 y los demás Medios y Bajos van a la v1.1.

- [x] **T-75** — Tests que dejan pasar mutaciones de B-19 y B-20 · M · [P]
  - Qué (H-04):
    - B-20: re-register sin `public_prefix` después de borrar una ruta y con una operación nueva en el spec (espera la ruta recreada y la nueva bajo el prefijo guardado, cubre CA-18.6); re-register con un prefijo nuevo (rutas nuevas bajo el enviado, sin asertar sobre las viejas hasta T-21); discovery sin prefijo de punta a punta; un segundo servicio presente al re-registrar (sin 409).
    - S-35 en las 4 escrituras: `FOR UPDATE` de `config_state` desde otra sesión y espera visible en `pg_stat_activity`.
    - `DeleteRoute`: sin el lock del servicio; 409 del `DELETE` por HTTP (fila `delete conflict` en `TestCA_18_RouteWriteErrors`); borrar la última ruta de un servicio; caso unitario "lado corto sin la profunda".
    - De la novena: roles sobre `/gateway/routes` (token `register` → 403), copia de campos no enviados en PATCH, contenido de `before`/`after`, métodos no alfabéticos, `TestCA_25_2` sin `Sleep`.
  - Cubre: CA-16.5, CA-17.1, CA-18.4, CA-18.6, CA-18.10, CA-23.1, CA-24.x, CA-25.2, RN-27 (S-35)
  - Archivos: `internal/catalog/*_test.go`, `internal/admin/*_test.go`, `internal/routing/reloader_test.go`
  - Hecho cuando: las mutaciones de §3 de la décima y la undécima verificación ("el re-register no descubre", "usar el prefijo guardado", S-35 antes de `bumpVersion`, `DeleteRoute` sin lock) dan rojo con `go test -overlay`; suite completa en verde.
  - Depende de: B-20
  - Nota: mutaciones con `-overlay` (`scratchpad/mut75/`): "no descubre" y "prefijo enviado" ya daban rojo; S-35 antes de `bumpVersion` (en create, delete y register) y `DeleteRoute` sin lock sobrevivían. `locks_integration_test.go`: otra sesión toma `config_state` y, en esa misma transacción, agrega una ruta anidada de otro servicio. Cada una de las 4 escrituras espera (se ve en `pg_stat_activity`) y, como chequea después del lock, responde 409. `DeleteRoute` espera el lock del servicio. Además: re-register sin prefijo que recrea una ruta borrada y suma una operación nueva con otro servicio presente, discovery sin prefijo, borrar la última ruta del servicio, contenido de `before` y `after` en la auditoría, `register` y `readonly` → 403 en `POST` y `PATCH` de rutas, y 409 del `DELETE` por HTTP. Ya estaban cubiertos: la copia de campos no enviados en PATCH, los métodos no alfabéticos, `TestCA_25_2` sin `Sleep` y el caso "lado corto sin la profunda". Sin cambios de código de producción (el build de T-79 sigue valiendo). Sin atajos `ponytail:`.

- [x] **T-76** — `public_prefix: "/"` no borra el prefijo · S · [P]
  - Qué (H-28): decidir y anotar el supuesto: rechazar `"/"` en `validate` (400 `invalid public_prefix`) o guardarlo como `NULL` (`NULLIF($4, '')`), para que "sin prefijo" tenga una sola representación.
  - Cubre: CA-16.4, CA-16.5
  - Archivos: `internal/catalog/register.go`, `register_test.go`
  - Hecho cuando: test del caso `"/"` en alta y en re-register; ninguna fila con `public_prefix = ''`.
  - Depende de: —
  - Nota: supuesto elegido: `"/"` se guarda como `NULL` (`NULLIF` en el alta; `CASE WHEN $4 IS NULL THEN guardado ELSE NULLIF($4, '') END` en el re-registro), así que mandar `"/"` también quita un prefijo guardado; omitirlo lo conserva. Sin migración: no hay datos reales y las filas viejas con `''` ya se leen como "sin prefijo" (`COALESCE`). Test: `TestCA_16_4_RootPrefixMeansNoPrefix` (alta, re-registro y ninguna fila con `''`). Sin atajos `ponytail:`.

- [x] **T-77** — Límites del rol `register` · M · C-06
  - Qué (H-29): `catalog.Register` recibe si el actor es `admin` (el handler de admin ya lo conoce). Con el token `register`, en la transacción y antes de RN-27: `upstream_url` distinto del guardado → 403 `forbidden: upstream_url change needs admin`; servicio con `deactivated_by = manual` → 403 `forbidden: service deactivated by an admin`; servicios con los que se superpone (las superposiciones que acepta RN-27, con la misma comparación) antes y después del registro, y uno nuevo → 403 `forbidden: canary with service "<nombre>" needs admin`. Nuevo `catalog.ErrForbidden`, que admin traduce a 403 y audita (D-15). Con `ADMIN_TOKEN`, sin cambios. Actualizar el README donde explica el canary de fuente §9.5 (el primer registro de la v2 lo hace un admin).
  - Cubre: CA-16.5, CA-16.9, CA-16.10, CA-16.11, CA-16.12, RN-07, RN-27, RN-28
  - Archivos: `internal/catalog/register.go` y su chequeo de RN-27, `internal/admin/register.go` (o donde se llama a `Register`), `README.md`, tests de integración de `catalog` y `admin`
  - Hecho cuando: integración con base real: un test por CA nuevo, con `register` (403, sin cambios en `services`/`routes` y fila `denied` en `audit_log`) y con `ADMIN_TOKEN` (pasa). El intruso de H-29 (`intruder` con el `public_prefix` de `echo`) da 403 con `register`. La v2 de un canary registrada primero por admin se re-registra con `register` sin 403. Un servicio desactivado por `health` se reactiva con `register`.
  - Depende de: —
  - Nota: `catalog.Register` usa el actor que ya recibía: si no es `admin` (`adminActor`), aplica RN-28. (1) `checkUpstreamURL` compara el `upstream_url` **antes de descargar el spec**, para que una URL que se va a rechazar nunca reciba el GET (lo encontró la prueba manual: con la descarga primero, `register` hacía SSRF a la URL nueva); la transacción lo vuelve a comparar con la fila bloqueada. (2) `deactivated_by = manual` → 403. (3) Superposición: `bumpVersion` pasó a correr justo después del lock del servicio (mismo orden de locks), así que los servicios con prefijo idéntico se leen antes y después del upsert y la sincronización con `config_state` bloqueada; uno nuevo → 403. Alcanza con el prefijo idéntico: un anidado que RN-27 acepta implica uno idéntico. `loadPrefixes` se comparte con RN-27 (`conflictWith`), así que hay una sola lectura después de sincronizar. `catalog.ErrForbidden` → 403 en `admin.written`; el envoltorio audita la fila `denied`. Los tests que con la spec nueva hacen cosas de admin (URL nueva, reactivar `manual`, canary entre servicios, `TestCA_17_6` con URL nueva) registran ahora con `admin`. README: límites de `REGISTER_TOKEN` y cómo abrir un canary. Mutaciones (6) en rojo; contra el compose: intruso 403, URL nueva 403 sin GET, `manual` 403 (y `/echo/hello` 404 hasta que admin lo reactiva), canary abierto por admin y re-registro de la v2 con `register` 201, rechazos en `/gateway/audit` como `denied`. Sin atajos `ponytail:`.

- [x] **T-78** — Tope de operaciones por spec e inserción en lote · S · [P]
  - Qué (H-30): tope de operaciones por `openapi.json` (supuesto: 1 000, constante con nombre) → 502 `registration failed: too many operations`; `insertDiscovered` con un solo `INSERT … SELECT … unnest($2::text[], $3::text[]) ON CONFLICT DO NOTHING`.
  - Cubre: CA-17.1, CA-17.5
  - Archivos: `internal/catalog/discovery.go`, `register.go`, `discovery_test.go`, `register_integration_test.go`
  - Hecho cuando: test del spec con 1 001 operaciones → 502 sin cambios en la base; los tests de discovery e integración de T-09/T-10 siguen en verde.
  - Depende de: —
  - Nota: `maxOperations` = 1000 en `discover`; corta apenas se pasa. En vez de un `INSERT … unnest(…)` se usa un `pgx.Batch` con los updates, los inserts y un solo `DELETE … = ANY($1)`: es un solo viaje a la base y cada insert conserva su `RETURNING` para detectar el choque con una ruta manual (CA-17.9). `unnest` pedía arrays 2D rectangulares para `auth_scopes` y `allowed_methods`. Tests: `TestCA_17_5_TooManyOperations` (1 000 pasa, 1 001 da 502), `TestCA_17_5_TooManyOperationsChangesNothing` y `TestCA_17_1_ManyOperationsInOneRegister` (600 rutas con sus campos). Sin atajos `ponytail:`.

- [x] **T-79** — Partes propias de CA-18.1 y CA-18.2 · S · [P]
  - Qué (H-02, H-03, H-17): enteros fuera de `int4` y `\x00` → 400 en vez de 500, con tope de `retry_count` y `timeout_ms`; `host`, `canary_match`, `ip_*` y `cache_enabled` → 400 `field "<campo>" is not supported yet` hasta T-49; el 400 por tipo nombra el campo (`*json.UnmarshalTypeError`).
  - Cubre: CA-18.1, CA-18.2
  - Archivos: `internal/catalog/routes.go`, `register.go`, `internal/admin/routes.go`, tests
  - Hecho cuando: un test por cada caso; CA-18.1 y CA-18.2 quedan ✅ salvo lo de T-49+.
  - Depende de: —
  - Nota: `catalog.DecodeRoute` aplica el body campo por campo (el error de tipo nombra el campo) y rechaza `host`, `canary_match`, `ip_allow`, `ip_deny` y `cache_enabled` con 400 `field "<campo>" is not supported yet`, en `POST` (admin decodifica a un mapa) y en `PATCH` (antes de "not editable"). Topes: `rate_limit_rpm` ≤ `MaxInt32`, `timeout_ms` ≤ 300 000 y `retry_count` ≤ 10 (supuestos, constantes `maxTimeoutMS` y `maxRetryCount`); en `register`, `cb_max_failures` y `health_fail_threshold` ≤ `MaxInt32`. NUL → 400 en `service_name`, `path_pattern`, `auth_scopes` y `filters` (nombre y `\u0000` en los args), y en `name`, `version`, `api_version` y `public_prefix` de `register`. `admin.decode` responde `invalid <campo>` ante un `*json.UnmarshalTypeError` con campo, para todos los bodies. `TestCA_18_2_PatchValidatesTheResult` ahora espera `invalid weight`. Sin atajos `ponytail:`.

- [ ] **T-80** — Cerrar los ⚠️ de la matriz de verificación · S
  - Qué: confirmar, al terminar cada tarea dueña, que su parte del CA tiene test y que la matriz queda en ✅: CA-18.6 (T-75, T-21), CA-18.9 (T-22), CA-25.6 (T-33), CA-26.1 (T-29, T-41), CA-32.3 (T-47), CA-33.2 (T-48), RNF-07 (B-21), CA-18.1/18.2 (T-79, T-49+).
  - Cubre: los CA listados
  - Archivos: `docs/05-verificacion.md`
  - Hecho cuando: una `/verificar` sin ⚠️ propios en esos CA.
  - Depende de: T-75, T-79, B-21 y las tareas dueñas nombradas

- [x] **T-81** — Pool de Postgres y `last_used_at` en lote · M
  - Qué (H-41): `MaxConns` explícito (constante en `config`, sumando las 2 conexiones de `LISTEN`); `Touch` deja de lanzar un `UPDATE` por request: los usos se juntan en memoria y se escriben cada 10 a 30 s con un solo `UPDATE … FROM unnest(…)` (como decía la arquitectura); `Lookup` rechaza sin ir a la base las claves que no cumplen `^gw_[0-9a-f]{64}$`.
  - Cubre: CA-09.5, CA-32.3, RNF-04
  - Archivos: `internal/app/app.go`, `internal/apikeys/lookup.go`, `internal/auth/apikey.go`, `internal/config/config.go`, tests
  - Hecho cuando: test con reloj inyectable de que N usos dan un solo `UPDATE` por ventana; test de que una clave mal formada no llega al store; prueba de carga contra `--profile multi` (k6 o vegeta, rutas `apikey`) con `/readyz` en 200 y `pool.Stat()` sin esperas, anotada en la nota de la tarea.
  - Depende de: —
  - Nota: `config.PostgresQueryConns` (10) + `PostgresListenConns` (2) → `MaxConns` 12 con `app.poolConfig`, que pisa el `pool_max_conns` del DSN; supuesto: con `max_connections` 100 entran 8 réplicas. `Touch` guarda el último uso por clave en un mapa; `Store.RunTouches` (goroutine de `app`, se detiene después del drenaje y antes de cerrar el pool) escribe cada `config.LastUsedFlushInterval` (15 s) con un `UPDATE … FROM unnest($1::uuid[], $2::timestamptz[])` que no pisa un uso más nuevo, con timeout de 2 s, y una vez más al apagar; si falla, se loguea y se pierde (es informativo). `apikeys.WellFormed` (`gw_` + 64 hex en minúscula) hace que el provider responda 401 `invalid API key` sin ir a Redis ni a la base; los tests de `auth` y `gateway` usan ahora claves con ese formato. Carga con k6 1.3.0 contra `--profile multi`: 1 500 req/s durante 40 s a una ruta `apikey` (3 de cada 4 con clave válida, alternando instancias): 60 001 requests, 0 fallas, p99 29,6 ms; 8 `UPDATE` en `api_keys` (`n_tup_upd`) para unos 45 000 usos; `/readyz` 45 de 45 en 200 en las dos; como máximo 11 conexiones por instancia, todas `idle`. `pool.Stat()` no está expuesto, así que "sin esperas" se midió por esas señales. Sin atajos `ponytail:`.

- [x] **T-82** — Tests que dejan pasar mutaciones de las Fases 2 a 5 · M · [P]
  - Qué (H-40): un test que mate cada mutación de §5 de la duodécima verificación: `lastFailure` del probe fallido (CA-14.3), `Ceil`→`Round` en `Retry-After` (CA-12.2), la IP como cliente con usuario autenticado (CA-12.4), pesos 0 y 100 (CA-19.1), 500 no sano en el poller (CA-15.1), `ShutdownGrace` 15 s y `HealthCheckTimeout` 5 s, status 400 en el nivel de log (CA-28.3), gauge semiabierto = 2 (CA-29.5), breaker abierto entre reintentos (CA-13.x). Además: CA-05.3 con auth, CORS y rate limit sobre un upgrade; CA-15.1 con el cliente de `defaults()`; `TestCA_14_2` y CA-03.7 de integración sin `Sleep`; CA-15.6, 19.3, 24.3 y 24.4 con su id en el nombre.
  - Cubre: CA-03.7, CA-05.3, CA-12.2, CA-12.4, CA-13.x, CA-14.2, CA-14.3, CA-15.1, CA-15.6, CA-19.1, CA-19.3, CA-24.3, CA-24.4, CA-26.6, CA-28.3, CA-29.5
  - Archivos: `*_test.go` de `resilience`, `gateway`, `health`, `catalog`, `admin`, `app`, `config`
  - Además (H-53 y H-22 de la decimotercera, H-63 de la decimocuarta):
    - H-53: mutaciones M1 a M3 de B-24/B-25 (§4 de la decimotercera); test de B-25 que falle si la request no llega al upstream; falso positivo de B-23 (upstream que contesta 503 sin leer el body); casos "cut" que afirmen el status; `count` del poller con un `health_path` que `JoinPath` normaliza; reloj inyectable en el test de B-23.
    - H-22: `TestCA_25_3` sin reloj real (contar ticks o bajar el umbral): falló con la máquina cargada en la decimotercera y en la decimocuarta.
    - H-63: mutación m3 de `route.go:75` (literal antes de `{` en `matches`); cableado de `RunTouches` y de `pgxpool.NewWithConfig` en `app` (integración: usar una clave, apagar y leer `last_used_at`); re-chequeo de `upstream_url` dentro de la transacción (`register.go:194`); rama 408 por `net.Error` con `Timeout()`; goteo con body guardado para reintentos; 403 con fila `denied` por HTTP para CA-16.11 y CA-16.12; superposición anidada con el token `register`; test de B-28 con timeout y afirmando valores; `touch_test.go` con el intervalo de 10 a 30 s fijo.
  - Hecho cuando: las 9 mutaciones dan rojo con `go test -overlay`, igual que M1 a M3 de la decimotercera y m3 de la decimocuarta; `TestCA_25_3` pasa 20 de 20 con `-race` y la máquina cargada; suite completa en verde.
  - Depende de: —
  - Nota: las 9 mutaciones de H-40 y M3 de H-53 sobrevivían; ahora dan rojo con `-overlay` (`scratchpad/mut.py`, `scratchpad/mut82/`). M1 y M2 de H-53 y m3 ya morían por T-84. Tests nuevos: cooldown desde el probe fallido, `Retry-After` 49,2 s → 50, usuario autenticado como cliente, pesos 0 y 100, 500 en el poller, cliente propio del poller (5 s y sin redirects), `ShutdownGrace`/`HealthCheckTimeout`, 400 → WARN, gauge 2 en half-open, sin reintento con el breaker abierto y `X-User-Name` que sigue llegando. CA-05.3 con CORS, auth y rate limit sobre un upgrade. `TestCA_14_2` con `synctest.Wait` y el de integración de CA-03.7 con `snap.Refresh` en vez de `Sleep`. Ids en los nombres de CA-15.6, 19.3, 24.3 y 24.4. H-53: falso positivo de B-23 (503 sin leer el body abre el breaker), el doble del umbral en el test de B-23 y la llegada al upstream en el de B-25; los casos "cut" ya afirmaban el status. H-22: `TestCA_25_3` hace 1 000 recargas fijas (1 por ms) con los lectores hasta que terminan; antes contaba ticks con reloj real. H-63: cableado de `RunTouches` (integración de `app`: el uso llega a la base al apagar), re-chequeo de URL dentro de la transacción (`secondBegin`), 408 por un `net.Error` con `Timeout`, 403 auditados por HTTP de CA-16.11 y CA-16.12, anidado aceptado con `register` → 403, test de B-28 con timeout y status, y `touch_test` con el intervalo entre 10 y 30 s y el plazo exacto de 2 s. Quedan fuera: el goteo con body guardado (falla hoy: es H-66 b, va con T-87), el `count` del poller con un `health_path` normalizado (lo vuelve imposible H-54, en T-87) y la mutación de `NewWithConfig` (la cubrirá el test de B-31). Sin atajos `ponytail:`.

- [x] **T-83** — Coincidencia por patrón y método después del patrón · M · C-05
  - Qué (H-50): `routing.Route` precalcula la forma del patrón (segmentos después del prefijo, `{…}` sin nombre). `matches` compara ese resto por segmentos sin asignar memoria (CA-01.10, S-36); `Lookup` elige, sin mirar el método, el prefijo más largo y después el patrón más específico; recién ahí filtra por método y, si ninguna ruta de esa forma lo acepta, 404 (CA-01.3, CA-01.11). El grupo de `groupEnds`/`pick` pasa a ser prefijo + forma del patrón (CA-02.1). Ajustar los tests de T-08 y T-15 que dependan del método antes del prefijo.
  - Cubre: CA-01.3, CA-01.5, CA-01.9, CA-01.10, CA-01.11, CA-02.1, RN-01, RN-02
  - Archivos: `internal/routing/{route.go,table.go,weight.go}`, `*_test.go`, `table_bench_test.go`; un test de `internal/gateway` para CA-01.9 de punta a punta
  - Hecho cuando: un test por CA nuevo o cambiado. CA-01.9: 1 000 GET sin token → 1 000 × 401, con las dos rutas en las dos posiciones de la tabla. Casos de CA-01.10: `{` en medio de segmento, path con segmentos de más, `/x/` sin segmento, desempate literal vs `{…}`, `/x/{id}` = `/x/{userId}` en el reparto. `BenchmarkLookup1000` con 0 allocs y p99 de RNF-01 < 1 ms. Las mutaciones M1 y M2 de la decimotercera verificación (H-53) en rojo.
  - Depende de: —
  - Nota: `routing.Route` precalcula `segs` (literal, o `{…}` con el texto previo), `trailing` y `shape` (patrón sin los nombres de los `{…}`). `matches(path)` camina segmentos con `strings.Cut`, sin asignar memoria, y de un `{` en adelante lo que queda del segmento se ignora. `NewTable` ordena con `moreSpecific` (prefijo más largo → más segmentos → barra final → literal antes que `{…}`, y literal más largo → forma) y `groupEnds` agrupa por forma. `Lookup` toma la primera ruta cuyo patrón coincide y `pick` sortea entre las de su forma que aceptan el método; si ninguna lo acepta, devuelve `nil` y es 404. Medido: `BenchmarkLookup1000` 4,3 µs/op, 0 allocs; las 11 mutaciones probadas con `-overlay` (incluidas M1 y M2 de H-53) dan rojo. Contra el compose con 2 instancias: 100 de 100 GET sin token a una ruta `jwt` bajo `/echo/items/{id}/secret` dan 401 y un POST, 404. La condición de entrega de H-50 queda cumplida. Sin atajos `ponytail:` nuevos; sigue el de `Lookup` (búsqueda lineal). T-84 (C-07) rehízo parte de `route.go`: ya no hay `trailing` y la forma sale de `catalog.PatternShape`.

- [x] **T-84** — Literal después de `}`, `/` final y desempate · M · C-07
  - Qué (H-57, H-61): en `routing`, cada segmento con `{…}` guarda el literal antes de la primera `{` y el posterior a la última `}`; coincide si el segmento del path empieza con uno, termina con el otro y tiene al menos un carácter entre los dos (`HasPrefix` + `HasSuffix` + largo, sin asignar memoria). La forma incluye ese texto. La `/` final del `path_pattern` (salvo `/`) no cuenta para el prefijo estático, la coincidencia ni la forma. Orden de la tabla: prefijo más largo → más segmentos → literal sobre `{…}` → entre dos `{…}`, más caracteres literales → forma en orden de bytes (S-37). En `catalog`, `path_pattern` con llaves sin cerrar o sin abrir → 400 `invalid path_pattern` (alta y PATCH) y 502 en el discovery (CA-17.5); CA-18.3 compara sin la `/` final ni los nombres de `{…}`. T-83 queda `[x]`: esta tarea rehace parte de `route.go`.
  - Cubre: CA-01.10, CA-01.12, CA-01.13, CA-02.1, CA-17.5, CA-18.2, CA-18.3, RN-01, S-36, S-37
  - Archivos: `internal/routing/{route.go,table.go,weight.go}` y tests, `internal/gateway/auth_test.go`, `internal/catalog/{routes.go,discovery.go}` y tests
  - Hecho cuando: CA-01.12 (1 000 GET anónimos a `/r/42` → 1 000 × 401, en las dos posiciones de la tabla; `/r/42.pdf` usa `/r/{id}.pdf`) y CA-01.13 (con y sin barra → 401) de punta a punta en `gateway`; casos de tabla de CA-01.10 con sufijo, varias `{…}` en un segmento, el desempate por literales y S-37; `BenchmarkLookup1000` sigue con 0 allocs; la mutación m3 de la decimocuarta en rojo.
  - Depende de: —
  - Nota: `catalog/pattern.go` concentra `TrimPatternSlash`, `PatternShape` (la forma, que usan `routing` para el grupo de peso y `catalog` para CA-18.3) y `validBraces`. `routing.parsePattern` devuelve prefijo y segmentos sin la `/` final; cada segmento con `{…}` guarda `lit`, `suf` y `lits` y coincide con largo > `lit`+`suf` + `HasPrefix` + `HasSuffix`. El campo `trailing` desaparece. `moreSpecific`: prefijo → segmentos → literal sobre `{…}` y más literales → forma en bytes. CA-18.3 lo comprueba `checkSamePattern` después de `bumpVersion` (S-35), porque el índice único no ve la `/` final ni los nombres. Cambio de comportamiento por C-07: `/v{n}/items` ya no coincide con `/v/items` (el `{…}` pide al menos un carácter), y se ajustó ese caso de test. `BenchmarkLookup1000`: 4,2 µs/op, 0 allocs. Mutaciones (`HasPrefix`, `HasSuffix`, largo, literales, `TrimPatternSlash`, orden de formas y `checkSamePattern`) en rojo, incluida la m3 de la decimocuarta. Sin atajos `ponytail:` nuevos.

- [x] **T-85** — RN-27 con `{` a mitad de segmento · S · C-07
  - Qué (H-58): en `catalog/conflict.go`, `nested` también da anidado cuando el prefijo más corto termina dentro de un segmento con `{` (no termina en `/`) y es prefijo textual del otro; la `/` final del patrón se quita antes de comparar. Las excepciones de RN-27 (idéntico, anidado del mismo spec) siguen igual y la misma comparación vale para `overlapping` (RN-28).
  - Cubre: RN-27, CA-16.9, CA-18.10
  - Archivos: `internal/catalog/conflict.go`, `conflict_test.go`, `conflict_integration_test.go`
  - Hecho cuando: test de tabla de `nested` (`/api/v` contra `/api/v1/orders` anidado; `/api/v` contra `/api/users` no; `/x/` contra `/x`); integración: con `/echo/v{n}/orders` en un servicio, `register` de otro con `public_prefix: /echo/v1/orders` → 409 con admin y con `register`; lo mismo en `POST /gateway/routes`.
  - Depende de: —
  - Nota: `prefixKey(pattern)` es lo que compara RN-27: prefijo estático sin la `/` final y con una `{` al final si termina dentro de un segmento con `{…}` (`/api/v{n}` → `/api/v{`). `inside(p, q)`: en límite de segmento o, si `p` es abierto, cuando `q` sigue con al menos un carácter en ese segmento (así `/api/v` y `/api/v/{id}` no chocan con `/api/v{n}`). `conflicting` usa `inside` en los dos sentidos en vez de comparar largos. `loadPrefixes` trae `path_pattern` y calcula la clave en Go (antes `split_part` en SQL). `overlapping` (RN-28) usa las mismas claves. De paso: `TestCA_17_5_DownloadFailures` usaba el puerto de un server cerrado, que el kernel podía reasignar a otro server del mismo test (dio `err = nil` una vez); ahora usa `127.0.0.1:1`. Mutaciones (rama abierta, chequeo de `/`, `TrimPatternSlash`, marca `{`) en rojo. Sin atajos `ponytail:`.

- [x] **T-86** — Límites del rol `register`: pares y campos · M · C-07
  - Qué (H-60): `overlapping` devuelve pares (servicio, prefijo) y CA-16.12 compara pares antes y después. Con el token `register` y un servicio existente, `public_prefix`, `health_path`, `health_fail_threshold`, `cb_max_failures` o `cb_cooldown_seconds` enviados con un valor distinto del guardado → 403 `forbidden: <campo> change needs admin` (antes de descargar el spec, como `upstream_url`, y otra vez con la fila bloqueada). Para todos, `cb_cooldown_seconds` > 3600 → 400 (CA-16.4). README: qué puede cambiar `REGISTER_TOKEN`.
  - Cubre: CA-16.4, CA-16.12, CA-16.13, RN-28
  - Archivos: `internal/catalog/{register.go,conflict.go}`, `register_test.go`, `register_limits_integration_test.go`, `README.md`
  - Hecho cuando: integración: un test por campo con `register` (403, sin cambios, fila `denied`) y con admin (pasa); mismo valor u omitido con `register` → pasa; canary abierto por admin y la v2 sumando otro prefijo de la v1 con `register` → 403; cooldown 3601 → 400.
  - Depende de: B-29 (misma transacción)
  - Nota: `storedService` (con `storedColumns` y `limitedChange`) junta lo que `register` no puede cambiar. `checkLimits` (antes `checkUpstreamURL`) lo compara antes de descargar el spec, y `Register` lo vuelve a comparar con la fila bloqueada. El orden de los 403 es: `upstream_url`, después los campos en el orden de CA-16.13, después la desactivación `manual` y por último la superposición. `overlapping` devuelve pares `overlap{service, prefix}` ordenados. `maxCooldownSeconds` = 3600 en `validate`. Tests que hacían cosas de admin con `register` (mover `other` a `/echo` y `TestCA_17_10` con prefijo nuevo) pasan a esperar 403 o a usar admin. La fila `denied` por HTTP se prueba con `health_path` en `TestCA_23_1` de admin. README actualizado. Mutaciones (pares, tope, campos) en rojo. `TestCA_25_3` volvió a fallar una vez en integración (H-22, T-82). Sin atajos `ponytail:`.

- [x] **T-87** — Pulido y medición de las verificaciones 13 y 14 · M · [P]
  - Qué:
    - H-54: `validHealthPath` exige `url.PathUnescape` sin error y `path.Clean(s) == s`; anotar en CA-15.1 que el GET usa la URL normalizada.
    - H-55: `clientBody.Read` sin `err` en el heap; filtro de identidad que descarta por largo y compara sin `ReplaceAll`.
    - H-64: `context.WithTimeout` corto en el lookup de API key en Postgres; ordenar los `ids` del `UPDATE` en lote de `last_used_at`; exportar `pool.Stat()`. Medir con vegeta contra el compose (claves aleatorias `gw_<hex64>` y Redis detenido). Si cambiar el orden Auth/RateLimit hace falta, va por `/cambio`.
    - H-65: `BufferPool` con `sync.Pool` en el `ReverseProxy`; benchmark y test de RNF-01 con 1 000 rutas bajo el mismo prefijo; corregir el comentario "worst case" de `BenchmarkLookup1000`.
    - H-66: test de control de `stall` con un upstream que no contesta durante un upload que gotea; el `ReadAll` con reintento responde 408 y no 504 si se estancó el cliente; borrar todo `Out.Trailer` salvo en gRPC; acotar `MinConns` a `MaxConns`; pasar un `bool` de admin en vez de comparar `adminActor`; normalizar `upstream_url` en `validate`.
  - Cubre: CA-09.5, CA-11.1, CA-14.5, CA-15.1, CA-16.4, CA-32.3, RNF-01, RNF-04
  - Archivos: `internal/gateway`, `internal/apikeys`, `internal/auth`, `internal/catalog`, `internal/health`, `internal/app`, `internal/routing/table_bench_test.go`
  - Hecho cuando: un test por cada punto que cambie comportamiento; mediciones anotadas en la nota; suite completa en verde.
  - Depende de: —
  - Nota:
    - H-54: `validHealthPath` exige `url.PathUnescape` sin error y `path.Clean` igual al path (se admite la `/` final, que `JoinPath` conserva). Rechaza `/../x`, `/a/./h`, `//h` y `%zz`.
    - H-55: `clientBody.Read` pasa de 36 a 3 allocs por MB (el error se copia solo en la rama de error). `isIdentityHeader` compara por largo y byte a byte sin `ReplaceAll`: de 735 ns y 2 allocs a 249 ns y 0 allocs con 20 headers.
    - H-64: `apikeys.lookupTimeout` = 1 s en la consulta a Postgres (supuesto). Los `ids` del `UPDATE` en lote van ordenados. Métricas nuevas `gateway_db_pool_*`. Medido contra el compose con un generador propio (`scratchpad/load`, 50 conexiones, 20 s), todo sin 5xx y con `/readyz` en 200:

      | Escenario | req/s | p99 | Adquisiciones que esperaron |
      |---|---|---|---|
      | Claves aleatorias, Redis arriba | 3 595 | 34 ms | 43 213 |
      | Clave válida, Redis detenido | 2 714 | 44 ms | 42 445 |
      | Claves aleatorias, Redis detenido | 4 784 | 25 ms | 83 090 |

      Las 10 conexiones de consulta son el cuello: la mitad o más de las requests esperan una conexión. Con una base lenta, el timeout de 1 s es lo que acota la espera. Limitar por IP antes de Auth cambiaría el pipeline: queda como sugerencia, va por `/cambio`.
    - H-65: `ReverseProxy.BufferPool` con `sync.Pool`. El handler completo pasa de 46 KB a 13,6 KB por request y de ~40 µs a ~21 µs. `BenchmarkLookup1000SharedPrefix` da 63 µs y 0 allocs. `TestRNF_01` cubre las dos tablas y exige 0 allocs. En el CI (solo con `-race` y con carga) el caso de prefijo compartido llegó a 1,6 ms de p99: el detector de carreras lo hace 6 a 9 veces más lento (263 µs contra 41 µs de media). Bajo `-race` el presupuesto de ese test se escala ×10 (`raceSlowdown`, por tag de build); sin `-race` sigue siendo 1 ms, y RNF-01 se mide con el benchmark. CA-25.3, que pide el detector de carreras, mantiene su 1 ms. Se corrigió el comentario "worst case" (el peor caso es `/svc0`).
    - H-66: (a) test de control del supuesto de B-27; (b) el `ReadAll` con reintento responde 408 si el cliente se estancó, antes daba 504; (c) los trailers de request se descartan salvo en gRPC, donde igual se borran los de identidad; (d) `MinConns` acotado a `MaxConns`; (e) `admin` define `roleAdmin` con `catalog.AdminActor`; (f) `upstream_url` sin `/` final al guardar.
    - De paso: `TestCA_26_5_ShutdownLetsA10sRequestFinish` miraba el puerto público una sola vez, justo cuando `/readyz` ya daba 503 pero el listener todavía no cerraba (falló una vez). Ahora espera hasta 2 s.
    - Sin atajos `ponytail:`.

- [x] **T-88** — Rutas ambiguas con distinta auth y patrones limpios · L · C-08
  - Qué (H-68, H-70, H-72, H-75 b):
    - `catalog/pattern.go`: `contains(a, b)` y `overlaps(a, b)` por segmentos (RN-29), sobre los segmentos ya parseados de `routing`/`PatternShape`, sin regex.
    - `checkAmbiguity` junto a `checkPrefixConflicts` (misma transacción, después de `bumpVersion`, S-35): compara las rutas del servicio que se escribe con las de todos los servicios, activos o no; dos ambiguas o de la misma forma, con algún método en común y distinto `auth_type` o `auth_scopes` (como conjunto) → `ErrConflict` 409 `route is ambiguous with "<patrón>" of service "<nombre>"`. En POST/PATCH de rutas (CA-18.11) y en `Register` (CA-16.14), con cualquier token. DELETE no.
    - Discovery: cada operación se identifica por forma y métodos (CA-17.7: renombrar un `{…}` conserva `id` y `pinned_fields`); la que coincide con una manual por forma y algún método no se crea y deja WARN (CA-17.9); dos operaciones de la misma forma con métodos en común → 502 (CA-17.5).
    - 400 en `path_pattern` (CA-18.2), `public_prefix` (CA-16.4) y `health_path` (CA-15.1) con segmentos vacíos (`//`), `.` o `..`; `public_prefix` también con llaves. 502 en el discovery (CA-17.5).
    - README: qué es una ruta ambigua y cómo corregir un 409.
  - Cubre: RN-29, CA-01.10, CA-02.1, CA-15.1, CA-16.4, CA-16.14, CA-17.5, CA-17.7, CA-17.9, CA-18.2, CA-18.11
  - Archivos: `internal/catalog/{pattern.go,conflict.go,routes.go,register.go,sync.go,discovery.go}` y tests, `README.md`
  - Hecho cuando:
    - Tabla de `contains`/`overlaps`: `/users/me` en `/users/{id}`; `/r/{id}.pdf` en `/r/{id}`; `/x/{id}/orders` en `/x/{id}`; `/r/{a}.{b}` y `/r/{id}` ambiguos; `/users/me` y `/users/{id}/orders` ambiguos; `/v1{n}` en `/v{n}`; `/a.{x}` y `/{x}.b` se solapan; `/a{x}` y `/b{x}` no.
    - Integración: `/r/{id}` (`jwt`, GET) y crear `/r/{a}.{b}` (`none`, GET) → 409 sin cambios; con POST en vez de GET → 201; con la misma auth → 201; `/r/{id}.pdf` (`none`) → 201; el mismo caso por `register` con admin y con `register` → 409; entre dos servicios con prefijo idéntico → 409.
    - Integración del caso de H-70 (manual `/svc/r/{id}` `jwt` + spec `/r/{x}/` `none`): no se crea, WARN; renombrar `{id}` → `{x}` en el spec conserva `id` y `pinned_fields`; spec con `/x/{id}` y `/x/{oid}/` (GET los dos) → 502.
    - 400 por `//`, `.` y `..` en los tres campos.
    - Los tests de T-83/T-84 siguen en verde (sus ejemplos son contenidos) y los que armaban rutas ambiguas con distinta auth se ajustan.
    - Las mutaciones de `contains` (prefijo, sufijo, cantidad de segmentos) y de "algún método en común" dan rojo.
  - Depende de: —
  - Nota: `catalog/pattern.go` exporta `Segments`/`Segment` (con `Matches`), que `routing` usa para coincidir, y suma `cleanSegments`, `within`, `meets`, `contains` y `ambiguous` (incluye la misma forma, que reparte por peso). `checkAmbiguity` (en `conflict.go`) corre después de `checkPrefixConflicts` en POST/PATCH y en `Register`; la ruta que se escribe se compara primero, así el 409 nombra la otra. Con el OK del usuario se corrigió el desempate de CA-01.10: `lits` cuenta solo el texto antes de la primera `{` y después de la última `}`, para que la ruta contenida gane siempre (`/x/{z}a` contra `/x/{a}-{b}-{c}`); cambió un caso de S-37 en `table_test.go`. `syncDiscovered` carga todas las rutas del servicio: salta con WARN las operaciones con la forma de una manual y algún método en común, identifica las descubiertas por forma y métodos, actualiza su `path_pattern` (salvo que esté fijado) y borra las duplicadas de antes de C-08; el `ON CONFLICT DO NOTHING` del insert quedó inalcanzable y se sacó. `discover` ordena y detecta duplicados por forma y método. Ningún test anterior cambió de resultado. Mutaciones en rojo (11, con `-overlay`): `within` sin prefijo o sin sufijo, `contains` sin el largo, `meets` sin sufijo (hizo falta el caso `/f/{n}.json`–`/f/{n}.xml`), `shareMethod` siempre true, sin comparar scopes, `Register` sin el chequeo, sync por patrón literal en manuales y en la clave, duplicados literales en el discovery, y `route.go` anterior o contando solo `Lit`. `BenchmarkLookup1000`: 4,5 µs/op, 0 allocs. README: rutas ambiguas. Sin atajos `ponytail:`.

- [x] **T-89** — Topes de path y headers en el puerto público · S · [P] · C-08
  - Qué (H-71): constantes `MaxPathBytes` = 8 192 y `PublicMaxHeaderBytes` = 64 KiB en `config`, junto a `PublicReadTimeout`. Si el path crudo (sin la query) supera 8 192 bytes → 414 `uri too long` antes de `Normalize`, sin lookup ni upstream, con log y métrica como cualquier respuesta (CA-07.4). `http.Server.MaxHeaderBytes` del puerto público (CA-07.5, 431 de `net/http`).
  - Cubre: CA-07.4, CA-07.5, RNF-01
  - Archivos: `internal/config/config.go`, `internal/gateway/server.go` (o donde corre `Normalize`), `internal/app/shutdown.go`, tests, `internal/routing/table_bench_test.go`
  - Hecho cuando: test de 8 192 bytes → pasa y de 8 193 → 414 sin llamar al upstream; test de integración del servidor real con 65 KiB de headers → 431; `BenchmarkLookup1000SharedPrefix` con un path de 8 KiB < 1 ms; la mutación del `>` por `>=` da rojo.
  - Depende de: —
  - Nota: `config.MaxPathBytes` (8 192) y `config.PublicMaxHeaderBytes` (64 KiB). `routeMatch` mide el path tal como llegó (`RawPath` o `EscapedPath`, sin query) antes de `Normalize` y responde 414 `uri too long`; el log de acceso y `requests_total` lo cuentan como cualquier respuesta. `publicServer` fija `MaxHeaderBytes`. Medido: `net/http` lee hasta unos 8 KiB más antes del 431 (4 KiB de margen propio más el buffer de `bufio`; con 61 440 cortó en 69 408 bytes de valor), así que el corte no es exacto al byte: se aclaró en CA-07.5 y el test usa 60 KiB → 200 y 80 KiB → 431. `BenchmarkLookup1000SharedPrefixLongPath` (8 KiB que no coinciden con ninguna ruta): 361 µs/op y 0 allocs; `TestRNF_01` suma ese caso. Mutaciones (`>=` y sin `MaxHeaderBytes`) en rojo. Sin atajos `ponytail:`.
- [x] **T-90** — HEAD como GET en RN-29 y 400 ante override de método · S · C-09
  - Qué (H-81):
    - `catalog/conflict.go`: `shareMethod` trata `HEAD` como `GET` (RN-29).
    - `gateway`: después del 414 y antes de `Normalize`, 400 `method override not allowed` si hay `X-HTTP-Method-Override`, `X-HTTP-Method` o `X-Method-Override` (nombre en minúsculas y con `_` → `-`, como `isIdentityHeader`) o si un `POST` trae `_method` en la query (CA-07.6). Sin lookup ni upstream; log y métrica como cualquier respuesta.
  - Cubre: CA-07.6, RN-29, CA-16.14, CA-18.11
  - Archivos: `internal/catalog/conflict.go`, `internal/gateway/routematch.go` (o donde está el 414), tests
  - Hecho cuando: unitarios del 400 con las tres variantes, en mayúsculas, con `_`, con valor vacío, `POST /x?_method=DELETE` → 400 y `GET /x?_method=DELETE` → pasa, sin llamar al upstream y con `requests_total{status="400"}`; `shareMethod` con `HEAD` contra `GET`; integración: `/r/{id}` `jwt` `[GET]` + `/r/{id}` `none` `[HEAD]` → 409 por POST y por PATCH de `allowed_methods`, y `register` con un spec que trae `head` `none` junto a `get` `jwt` → 409 sin cambios; `[HEAD]` y `[GET]` con la misma auth → 201.
  - Depende de: —
  - Nota: `shareMethod` compara con `headAsGet`, que trata `HEAD` como `GET` (RN-29); lo usa también `syncDiscovered`, así que una operación `head` del spec que choca con una ruta manual `GET` del mismo patrón se omite con WARN (CA-17.9). `gateway/routematch.go`: `methodOverride(r)` corre después del 414 y antes de `Normalize` (un `/a%2Fb` con override da 400 de override, no `invalid path`); compara los nombres de header con `equalFoldDash` (sin asignar memoria) y, en un POST, recorre la query partida por `&` (nombre decodificado solo si trae `%` o `+`, comparado exacto). Supuesto: `;` no separa parámetros, porque `ReverseProxy` descarta una query con `;` y el upstream nunca la ve (comprobado: llega `/x`). README: secciones de HEAD y de override con el requisito de S-39. Mutaciones en rojo: sin HEAD = GET (unitario e integración), `_method` en cualquier método, sin exactitud, sin decodificar, sin plegar `_` y el chequeo después de `Normalize`. Sin atajos `ponytail:`.

- [x] **T-91** — Breaker según la tabla de estados de HU-14 · M · C-10
  - Qué (H-95, H-96):
    - `resilience/breaker.go`: `Allow` aplica la tabla T1 a T13 y devuelve si la request es probe; sale `AllowStreaming`; `maxProbes = 1` sigue constante.
    - `gateway/transport.go`: pedir permiso al breaker antes de envolver o leer el body (sin permiso, 503 inmediato, T6 y T9); sale el pre-read de B-35 (`readBody`); un probe hace un solo intento, con el body en streaming y sin guardarlo (D-23), sea cual sea `retry_count`.
    - Plazo: guardar la hora de llegada al entrar al pipeline público (`now` inyectable, en el contexto) y armar el timer de `REQUEST_DEADLINE_MS` con el tiempo restante (CA-13.6). Al vencer: 408 y `Abandoned` si todavía esperaba el body del cliente; 504 y `Failure` si no. WebSocket y gRPC siguen exentos (RN-26).
    - Tests: sale `TestCA_14_2_StreamingRequestNeverProbes` y se reescriben `TestCA_14_2_SlowClientBodiesDoNotHoldTheProbe`, `TestCA_14_2_ProbeWithABodyReadFirst` y `TestCA_14_2_HalfOpenLetsOneRequestWithBodyThrough` según la tabla.
  - Cubre: CA-13.6, CA-14.1, CA-14.2, CA-14.3, CA-14.4, CA-14.5, RN-10, RN-11
  - Archivos: `internal/resilience/breaker.go`, `internal/gateway/transport.go`, el handler del pipeline público (hora de llegada), tests
  - Hecho cuando:
    - Un test por fila de la tabla, con el id en el nombre (`TestC10_T01_…` a `TestC10_T13_…`), en `resilience` para las transiciones y en `gateway` para lo que ve el cliente:
      - T6 y T9 con un body bloqueado que nunca llega dan 503 sin leer el body ni llamar al upstream.
      - T7 y T8 con un probe chunked, con uno de 1 MB + 1 y con uno sin body.
      - T11 con 5xx, con error de red y con el plazo vencido y el body ya enviado (504).
      - T12 con el cliente que se va y con el plazo vencido esperando el body (408).
      - T13 con un resultado de otra generación.
    - Un probe con `retry_count = 2` y un 503 hace un solo intento, y `gateway_retries_total` no sube.
    - CA-13.6: el plazo cuenta desde la llegada; con el reloj inyectable, un pipeline que tarda X deja `REQUEST_DEADLINE_MS` − X al upstream.
    - La simulación de H-95 (`scratchpad/v18/rev/v18_test.go` de la decimoctava) da 200 y cierra con el primer POST chunked. La de H-96 da 503 sin esperar el body.
  - Depende de: —
  - Nota: `Breakers.Allow` devuelve `(probe, done, err)` y anota cada rama con su fila; sale `AllowStreaming`. El `transport` pide permiso antes de envolver el body, sale `readBody` y un probe hace un solo intento (`attempts(…, probe)`). La hora de llegada la pone `logging` (`reqState.arrived`, con `opts.Now`) y el timer usa `remaining`. Detalle (D-26): net/http lee el body sin leer antes de responder, para reusar la conexión, así que el 503 de T6/T9 lleva `Connection: close` y se manda con `Flush` (sin eso, un body chico que no llega retenía el 503 hasta el `ReadTimeout`; lo prueba `TestC10_T06_RealServerAnswersWithoutWaitingForTheBody` con un servidor real). Tests: `internal/resilience/table_test.go` (T01 a T13) e `internal/gateway/breaker_table_test.go` (T01 a T12, CA-13.6). Salen `TestCA_14_2_StreamingRequestNeverProbes`, `TestCA_14_2_SlowClientBodiesDoNotHoldTheProbe` y `TestCA_14_2_ProbeWithABodyReadFirst`. Mutaciones en rojo: probe con reintentos (T11), plazo desde el transport (CA-13.6), el pre-read de B-35 (T06, T07, T09) y el 503 sin cerrar la conexión. Simulaciones de la decimoctava: H-95, 120 de 120 POST con 200 y el circuito cerrado; H-96, 503 al instante. Compose: 503 al instante con un POST lento y con uno chunked sin terminar, el POST chunked cierra el circuito y un GET recibe 503 enseguida mientras el probe espera su body; ese probe sale con 408 a los 10 s, por el `ReadTimeout` del servidor, que vence antes que el plazo de 15 s (S-40 queda acotado por el menor de los dos). README actualizado. Sin atajos `ponytail:`.
- [ ] **T-92** — Tasa mínima de body para los probes · S · v1.1 · C-10
  - Qué (S-40): un probe cuyo body llega por debajo de una tasa mínima (por ejemplo 1 KB/s, medida en una ventana corta) se corta con 408 y libera su lugar sin resultado (T12), en vez de ocuparlo hasta `REQUEST_DEADLINE_MS`. Constante o variable de entorno, a decidir en la tarea (`/cambio` si suma configuración).
  - Cubre: CA-14.2, S-40
  - Archivos: `internal/gateway/transport.go` (o `clientBody`), tests
  - Hecho cuando: con `synctest`, un probe que gotea por debajo de la tasa libera el lugar antes del plazo y la request siguiente es probe; uno que llega a la tasa no se corta.
  - Depende de: T-91
- [x] **T-93** — 400 ante `X-Original-URL` y `X-Rewrite-URL` · S · C-11
  - Qué (H-94 c): el chequeo de CA-07.6 en `gateway/routematch.go` también rechaza `X-Original-URL` y `X-Rewrite-URL` (nombre con `equalFoldDash`, cualquier valor) con 400 `url override not allowed`; el override de método sigue con su mensaje. Puede devolver qué mensaje corresponde en vez de un `bool`.
  - Cubre: CA-07.7
  - Archivos: `internal/gateway/routematch.go`, `internal/gateway/gateway_test.go`
  - Hecho cuando: `TestCA_07_7_…` con los dos nombres, en mayúsculas, en minúsculas, con `_` y con valor vacío → 400 `url override not allowed`, sin llamar al upstream y con `requests_total{status="400"}`; `/a%2Fb` con `X-Original-URL` → 400 de override, no `invalid path`; una request sin esos headers pasa; los tests de CA-07.6 siguen en verde con su mensaje.
  - Depende de: —
  - Nota: `routeMatch` llama a `override(r)`, que devuelve el mensaje del 400 o `""`: primero `X-Original-URL`/`X-Rewrite-URL` (`urlOverrideHeaders`, con `equalFoldDash`) y después `methodOverride` (CA-07.6, sin cambios); con los dos a la vez gana `url override not allowed`. `TestCA_07_7_UrlOverrideIs400` (en rojo antes del arreglo) cubre los dos nombres, mayúsculas, minúsculas, `_`, valor vacío, antes de `Normalize` y los que no cuentan (`X-Original-URI`, `X-Forwarded-Prefix`, un nombre más largo). Compose: 400 con los dos headers, con `x_original_url` y con valor vacío; 200 con `X-Original-URI` y sin header. README actualizado. Sin atajos `ponytail:`.
- [x] **T-94** — Falla del breaker atribuible al upstream y `timeout_ms` desde el fin del body · M · C-12
  - Qué (H-100, H-101):
    - `gateway/transport.go`: `timeout_ms` cuenta desde que el body terminó de enviarse al upstream (el `clientBody` registra el EOF; sin body, desde `WroteHeaders`) hasta los headers de respuesta, como `ResponseHeaderTimeout`; deja de cubrir el envío del body y la lectura de la respuesta (CA-13.7, D-08).
    - `outcome`: `Failure` solo por 5xx final, error de conexión con el upstream, timeout de headers o handshake WebSocket fallido; el plazo vencido esperando los headers con el body enviado entero, solo si un intento anterior de la misma request ya falló por esas causas; en los demás casos `Abandoned` (plazo vencido mientras el cliente manda el body o antes de llamar al upstream) (RN-11, CA-14.5, D-27).
    - Reintentos (CA-13.1): el "timeout" que se reintenta es el de headers. El ejector pasivo cuenta los mismos fallos que el breaker.
  - Cubre: CA-13.1, CA-13.6, CA-13.7, CA-14.5, RN-11, S-41
  - Archivos: `internal/gateway/transport.go`, `internal/gateway/proxy.go` (si cambia el error), tests
  - Hecho cuando:
    - La PoC de H-100 (`scratchpad/v19/conf/poc_test.go`: upstream sano de 20 ms y body chunked que termina 5 ms antes de `timeout_ms`) da 200 y el circuito no abre; con el body terminando 5 ms antes del plazo, 504 sin resultado.
    - `TestC12_…` con synctest: upstream que no manda headers en `timeout_ms` desde el EOF → falla, aunque el body haya tardado más que `timeout_ms`; un upstream colgado con los valores por defecto (`retry_count` 2, 5 s, plazo 15 s) abre el circuito (el plazo vence en el tercer intento después de dos fallas); con un solo intento y el plazo vencido esperando los headers → sin resultado; error de conexión → falla; 5xx → falla; respuesta < 500 con un body de respuesta lento → éxito.
    - Siguen en verde CA-13.x, T1 a T13, CA-13.9, CA-13.10 y los de WebSocket y gRPC (RN-26).
  - Depende de: B-38
  - Nota: `attempt` arma `timeout_ms` con un `headerTimeout` que arranca cuando el transport lee el EOF del body (`sentBody`, también en el `GetBody` de un reenvío; sin body, al empezar el intento) y para al llegar los headers; la respuesta ya no la cubre (`cancelBody` solo cancela). No se usó `httptrace.WroteRequest` porque los upstreams falsos de los tests no lo disparan; `http.Transport` lee el body hasta el EOF aunque tenga `Content-Length`. `attempts` devuelve `errDeadline` envuelto con `errExhausted` cuando el plazo vence después de un intento fallido, y `outcome` da `Abandoned` al `errDeadline` solo. El ejector no cambia: no cuenta el intento que corta el plazo. Tests: `internal/gateway/upstream_fault_test.go` (`TestC12_…`: body que termina 5 ms antes de `timeout_ms` → 200 sin abrir; 5 ms antes del plazo → 504 sin resultado en cerrado y semiabierto; timeout desde el fin del body; upstream colgado con los valores por defecto → abre; un solo intento cortado por el plazo → sin resultado; respuesta más lenta que `timeout_ms` → llega entera). Se actualizan a C-12: T11 (el plazo pasa a T12 y entra el timeout de headers), `TestCA_14_5_SlowClientBodyIsNotAFailure` (el goteo más largo que `timeout_ms` da 200; el upstream que no lee el body da 504 sin resultado, S-41) y `TestCA_14_5_UpstreamHungDuringATrickleIsBlamedOnTheClient`, que pasa a `TestCA_14_5_UpstreamHungAfterATrickleFails` (502 y abre). La PoC de H-100 de la decimonovena da 200 y el circuito cerrado. Mutaciones en rojo: el plazo nunca falla y el timer desde el inicio del intento. Compose: POST chunked de 3 s con `timeout_ms` 1000 → 200 (antes 408). README actualizado. Sin atajos `ponytail:`.
- [ ] **T-95** — Retención configurable de `audit_log` · S · v1.1 · bloqueada hasta `/cambio`
  - Qué (decidido por el usuario): borrar las filas de `audit_log` más viejas que una retención configurable, por defecto 90 días (variable de entorno, validada al iniciar y en `.env.example`), con una tarea periódica en un solo nodo (lock de Postgres, como el poller) y por lotes. Bloqueada: RN-14 dice que la auditoría "no se borra nunca", así que antes hace falta un `/cambio` de RN-14 (y de CA-23.x y la configuración de CA-27.x si corresponde). Cubre también los 401 anónimos que llenan la tabla (H-38).
  - Cubre: RN-14 (después del `/cambio`), CA-27.x
  - Archivos: `internal/audit`, `internal/config`, `cmd/gateway`, `.env.example`, `README.md`, tests de integración
  - Hecho cuando: con `now` inyectable, una fila de 91 días se borra y una de 89 no; con dos instancias borra una sola; la variable inválida no deja arrancar.
  - Depende de: `/cambio` de RN-14
- [x] **T-96** — Headers de reenvío y de IP según CA-04.5 v2.3 y CA-04.8 · S · v1.0 · C-13
  - Qué (H-129, H-130): en `setForwarded` (`gateway/proxy.go`), con el mismo recorrido de B-48 (`equalFoldDash`, toda grafía):
    - Siempre borra los del cliente: `Forwarded`, `X-Forwarded-Host`, `-Proto`, `X-Real-IP` y `X-Forwarded-Prefix`. Desde un peer que no está en `TRUSTED_PROXIES`, también `X-Forwarded-For`, `X-Forwarded-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP`; desde un proxy confiable, esos se conservan (solo el nombre canónico).
    - Fija `X-Forwarded-For` (desde un proxy confiable, la cadena recibida + el peer; si no, solo el peer), `X-Real-IP` = `httpx.ClientIP(pr.In, trusted)` y `X-Forwarded-Prefix` = `public_prefix` si la ruta tiene `strip_prefix` y el path empezaba con él (lo que ya calcula `upstreamPath`); si no, no lo manda.
  - Docs: README (sección de `TRUSTED_PROXIES` o de headers de reenvío) con la nota de Kubernetes de S-06; `.env.example`, comentario de `TRUSTED_PROXIES` con la misma nota.
  - Tests (con el transport real contra `httptest.Server`):
    - Peer no confiable: `X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Prefix`, `-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP` del cliente, en canónico, minúsculas y con `_`: llegan solo el peer en XFF y en `X-Real-IP`, ningún otro de esos y un solo valor de cada uno de los que fija el gateway.
    - Proxy confiable: la cadena de XFF se conserva con el peer agregado; `X-Real-IP` es la IP de CA-12.7 (la primera no confiable desde la derecha); `-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP` canónicos se conservan y sus grafías con `_` no.
    - `X-Forwarded-Prefix` con `strip_prefix` y un path bajo el prefijo → `public_prefix`; con `strip_prefix = false`, o un path que no empieza con él, o sin prefijo → ausente; el del cliente nunca llega.
    - `X-Real-IP` coincide con la clave del rate limit (CA-12.7) en los dos casos.
    - Se adaptan `TestCA_04_5_ForwardedHeadersAndNoHopByHop` (desde un peer no confiable, XFF = solo el peer) y el caso `X-Forwarded-Prefix` de `TestCA_07_7_…` (sigue sin dar 400; el header que llega es el del gateway).
  - Cubre: CA-04.5, CA-04.8, S-06, CA-12.7 · `docs/05-verificacion.md` (H-129, H-130)
  - Archivos: `internal/gateway/proxy.go`, `internal/gateway/gateway_test.go`, `README.md`, `.env.example`
  - Hecho cuando: los tests de arriba en verde, rojos sin el cambio, y tests, lint y build en verde.
  - Depende de: B-48
  - Nota: `setForwarded` recibe el prefijo quitado (`cutPublicPrefix`, compartido con `upstreamPath`) y reparte los nombres en dos listas: `gatewayHeaders` (`Forwarded`, `X-Forwarded-For/-Host/-Proto`, `X-Real-Ip`, `X-Forwarded-Prefix`: siempre se borran del cliente y fija el gateway) y `proxyHeaders` (`-Port`, `-Ssl`, `-Scheme`, `-Server`, `True-Client-Ip`: se conservan solo desde un proxy confiable y solo con el nombre canónico). La cadena de XFF se conserva desde un proxy confiable; `X-Real-IP` sale de `httpx.ClientIP`, la misma función del rate limit. El caso `X-Forwarded-Prefix` de `TestCA_07_7_…` no cambió (sigue sin dar 400; solo mira el status); `TestCA_04_5_ForwardedHeadersAndNoHopByHop` pasa a esperar solo el peer en XFF. Tests en `internal/gateway/forwarded_test.go` (transport real contra `httptest.Server` y Redis en memoria para la clave del rate limit): `TestCA_04_8_UntrustedPeerCannotSpeakForwardedHeaders`, `TestCA_04_8_TrustedProxyKeepsItsChainAndItsHeaders`, `TestCA_04_5_ForwardedPrefixIsWhatStripPrefixRemoved` y `TestCA_04_5_RealIPIsTheRateLimitClient`. Mutaciones en rojo (9): cadena siempre, sin `X-Real-IP`, `X-Real-IP` del peer, sin prefijo, prefijo siempre, `proxyHeaders` siempre conservados, siempre borrados, conservando las grafías con `_` y sin `X-Real-Ip` en la lista. Probado en el compose con `echo`, sin y con `TRUSTED_PROXIES`. Una grafía en minúsculas con guiones no es un caso: el servidor la canonicaliza al llegar. Sin atajos `ponytail:`

## Cobertura de criterios de aceptación

| CA | Tareas |
|---|---|
| CA-01.1 – CA-01.8 | T-08 (CA-01.6 también T-11; CA-01.8 también T-72; CA-01.3 y CA-01.5 también T-83) |
| CA-01.9 – CA-01.11 | T-83 (CA-01.10 también T-84) |
| CA-01.12, CA-01.13 | T-84 |
| CA-02.1 – CA-02.5 | T-15 (CA-02.1 también T-83 y T-84) |
| CA-03.1, 03.3, 03.4, 03.5 | T-38 |
| CA-03.2 | T-37, T-38, B-40, B-42, B-43 |
| CA-03.6, 03.7 | T-42 |
| CA-04.1 – CA-04.7 | T-12 (CA-04.5 y CA-04.6 también B-48; CA-04.5 también T-96) |
| CA-04.8 | T-96 |
| CA-05.1 – CA-05.6 | T-43 (CA-05.4 también B-51; CA-05.5 también B-52) |
| CA-06.1 – CA-06.6 | T-24 |
| CA-07.1 – CA-07.3 | T-24 |
| CA-07.4, CA-07.5 | T-89 |
| CA-07.6 | T-90 |
| CA-07.7 | T-93 (C-11) |
| CA-08.1, 08.4, 08.5, 08.6 | T-27 |
| CA-08.2, 08.3, 08.7 | T-28 (CA-08.5 con JWKS también T-28) |
| CA-09.1 – CA-09.9 | T-31 |
| CA-10.1 – CA-10.5 | T-25 |
| CA-11.1 – CA-11.4 | T-26 (CA-11.2 también B-42 y B-43) |
| CA-12.1, 12.2, 12.3 | T-34 |
| CA-12.5 | T-34, T-35 |
| CA-12.4, 12.6, 12.7, 12.8 | T-35 |
| CA-13.1 – CA-13.5, 13.9, 13.10 | T-39 (CA-13.1 también T-94 y B-40) |
| CA-13.6 | T-39, T-91 (C-10), B-38, T-94 (C-12), B-42, B-52 |
| CA-13.7 | T-38, T-94 (C-12), B-40, B-41, B-43, B-47, B-49, B-51 |
| CA-13.8 | T-37, T-39 |
| CA-14.1 | T-36, T-40, T-91, B-39 |
| CA-14.2, 14.3, 14.4 | T-36, T-91 (C-10) |
| CA-14.6 | T-36 |
| CA-14.5 | T-40, T-91, T-94 (C-12), B-40, B-41, B-42, B-43, B-52 |
| CA-14.7 | T-40 |
| CA-15.1, 15.2, 15.5, 15.7, 15.8 | T-41 |
| CA-15.3, 15.4, 15.6 | T-42 |
| CA-16.1 – CA-16.6 | T-09 |
| CA-16.7 | T-10 |
| CA-16.8 | T-13 |
| CA-16.9 | T-73 (también T-85) |
| CA-16.10 – CA-16.12 | T-77 (CA-16.12 también T-86) |
| CA-16.13 | T-86 |
| CA-16.14 | T-88, T-90 |
| CA-17.1, 17.4, 17.5 | T-10 |
| CA-17.2, 17.3, 17.6 | T-20 |
| CA-17.7 – CA-17.11 | T-21 (CA-17.7 y CA-17.9 también T-88) |
| CA-18.1, 18.2, 18.6, 18.7, 18.8, 18.9 | T-16 (CA-18.1/18.2 también T-79; CA-18.6 también T-75) |
| CA-18.3 | T-16, T-17 |
| CA-18.4, 18.5 | T-17 |
| CA-18.10 | T-16, T-17 |
| CA-18.11 | T-88, T-90 |
| CA-19.1 – CA-19.4 | T-18 |
| CA-19.5 | T-22 |
| CA-20.1 – CA-20.4 | T-19 |
| CA-21.1 – CA-21.4 | T-30 |
| CA-22.1 – CA-22.4 | T-32 |
| CA-23.1 | T-09, T-44, B-44, B-45, B-46, B-49 |
| CA-23.2 – CA-23.5 | T-44 |
| CA-24.1 – CA-24.7 | T-13 |
| CA-25.1 | T-13, T-14 |
| CA-25.2, 25.3, 25.6 | T-11 |
| CA-25.4 | T-22, T-23 |
| CA-25.5 | T-22 |
| CA-26.1 | T-14 |
| CA-26.2 | T-29 |
| CA-26.3, 26.4 | T-06 |
| CA-26.5, 26.6, 26.7 | T-47 |
| CA-27.1 – CA-27.7 | T-02 |
| CA-27.8, CA-27.9 | T-64 |
| CA-28.1, 28.2, 28.3, 28.6 | T-45 |
| CA-28.4 | T-07 |
| CA-28.5 | T-43, T-45 |
| CA-29.1, 29.2, 29.3, 29.6 | T-33 |
| CA-29.4 | T-40, B-43, B-47, B-49, B-51, B-52 |
| CA-29.5 | T-40, T-42 |
| CA-30.1 – CA-30.4 | T-48 |
| CA-31.1 – CA-31.4 | T-46 |
| CA-32.1, 32.2 | T-13 |
| CA-32.3 | T-13, T-47 |
| CA-32.4 | T-29 |
| CA-33.1 | T-03, T-14 |
| CA-33.2 | T-14, T-48 |
| CA-33.3 | T-14 |
| CA-33.4 | T-23 |
| CA-34.1 – CA-34.5 | T-50 |
| CA-35.1 – CA-35.4 | T-49 |
| CA-36.1 – CA-36.7 | T-52 |
| CA-37.1 – CA-37.4 | T-53 |
| CA-38.1 – CA-38.5 | T-56 |
| CA-39.1 – CA-39.5 | T-51 |
| CA-40.1, 40.2 | T-54 |
| CA-40.5 | T-54, T-55 |
| CA-40.3, 40.4, 40.6, 40.7 | T-55 |
| CA-41.1, 41.2 | T-57 |
| CA-41.3 – CA-41.6 | T-58 |

RNF: 01 → T-08, T-22, T-60 · 02/03 → T-22 · 04 → T-29, T-31, T-35 · 05 → T-03, T-04 · 06 → T-47 · 07/08 → T-59 · 09 → T-04 · 10 → T-12 · 11 → T-61 · 12 → T-45, T-48 · 14 → T-33.

## Historial de cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | 2026-10-17 | Borrador inicial: 8 fases, 63 tareas; incluye C-01 (CA-13.9, CA-13.10 en T-39). |
| 1.0 | 2026-10-17 | Aprobado por el usuario. |
| 1.0 | 2026-10-17 | `/verificar` Fase 0: se agregan B-01, B-02 y B-03 (hallazgos de `05-verificacion.md`). |
| 1.1 | 2026-10-17 | C-02: se agrega T-64 (Fase 0) y se ajustan T-27 y T-28; referencia a spec v1.2 y arquitectura v1.2. |
| 1.1 | 2026-10-17 | Detalle: se agrega T-65 (simplificación de URLs en config, de `/ponytail-review`) y la nota de T-28 sobre enmascarar usuario y contraseña de `JWT_JWKS_URL` en logs (RNF-07). |
| 1.1 | 2026-10-17 | Detalle: `/ponytail-review` de la Fase 0: se agregan B-04 (variable vacía), T-66 (error de lectura de `.env`) y T-67 (regla general de depguard). |
| 1.1 | 2026-10-17 | Detalle: segunda `/verificar` de la Fase 0: se agregan T-68, T-69 y B-05 (H-01, H-03 a H-08, H-13, H-16, H-18, H-24) y T-14 pide config inválida → código ≠ 0. |
| 1.1 | 2026-10-17 | Detalle: tercera `/verificar` de la Fase 0 (APTO): se agregan B-06, B-07 y T-70 (hallazgos 1 a 3 de `/ponytail-review`; H-01, H-03 y H-08). |
| 1.1 | 2026-10-17 | Detalle: cuarta `/verificar` de la Fase 0 (APTO): se agregan B-08 (redacción: H-01, H-03, H-06), B-09 (tests: H-02, H-04, H-05) y T-71 (CI e imagen: H-07, H-08, H-10, H-11). |
| 1.2 | 2026-10-17 | C-03: se agrega T-72 (Fase 1); referencia a spec v1.3 y arquitectura v1.3. |
| 1.3 | 2026-10-17 | C-04: se agrega T-73 (Fase 2); T-16 y T-17 suman CA-18.10; nota en T-21; referencia a spec v1.4 y arquitectura v1.4. |
| 1.3 | 2026-10-18 | Detalle: octava `/verificar` de la Fase 1 (APTO con condiciones): se agrega T-74 (tests: H-04 a H-06, H-09 a H-12, H-18, H-31); CA-33.2 queda parcial en T-14 y se suma a T-48 (H-07). |
| 1.3 | 2026-10-18 | Detalle: B-19 (H-01 de la novena verificación): el `DELETE` de ruta corre el chequeo de RN-27; se corrige el supuesto de T-16. |
| 1.3 | 2026-10-18 | Detalle: B-20 (H-01 de la décima verificación): el re-`register` sin `public_prefix` descubre bajo el prefijo guardado. |
| 1.3 | 2026-10-18 | Detalle: undécima `/verificar` (H-12 subido a Alto por el usuario): se agregan B-21 (H-12, RNF-07) y la Fase 8 · Refinamiento con T-75 (H-04), T-76 (H-28), T-77 (H-29, bloqueada hasta `/cambio`), T-78 (H-30), T-79 (H-02, H-03, H-17) y T-80 (⚠️ de la matriz); las condiciones de entrega quedan como requisito de la fase. |
| 1.3 | 2026-10-18 | Detalle: duodécima `/verificar` (NO APTO): se agregan B-23 (H-31), B-24 (H-32), B-25 (H-33), B-26 (H-36), T-81 (H-41) y T-82 (H-40); T-77 suma la toma de tráfico por canary (H-29 a Alto); nueva condición de entrega hasta B-23 y B-25. |
| 1.3 | 2026-10-18 | Detalle: decimotercera `/verificar` (NO APTO): se agregan B-27 (H-48, H-49, H-52) y B-28 (H-51); se corrige el progreso (H-56); nueva condición de entrega hasta el `/cambio` de H-50. |
| 1.4 | 2026-10-18 | C-05: se agrega T-83 (Fase 8, H-50); notas en T-08, T-15 y T-50; referencia a spec v1.5 y arquitectura v1.5. |
| 1.5 | 2026-10-19 | C-06: T-77 se desbloquea y se reescribe (límites del rol `register`, H-29); referencia a spec v1.6 y arquitectura v1.6. |
| 1.6 | 2026-10-19 | Detalle: decimocuarta `/verificar` (NO APTO): se agregan B-29 (H-59), B-30 (H-62), T-84 (H-57, H-61), T-85 (H-58) y T-86 (H-60), las tres bloqueadas hasta `/cambio`, y T-87 (H-54, H-55, H-64 a H-66); T-82 suma H-22, H-53 y H-63; se actualizan las condiciones de entrega. |
| 1.7 | 2026-10-19 | C-07: T-84, T-85 y T-86 se desbloquean y se reescriben (H-57, H-61, H-58, H-60); T-86 depende de B-29; referencia a spec v1.7 y arquitectura v1.7. |
| 1.7 | 2026-10-19 | Detalle: se agrega B-31 (DSN con parámetros de pgxpool rompe las migraciones), encontrado en T-82. |
| 1.8 | 2026-10-19 | C-08 (decimoquinta verificación, NO APTO): se agregan T-88 (rutas ambiguas, discovery por forma y patrones limpios: H-68, H-70, H-72, H-75 b) y T-89 (414 y 431: H-71); la B-33 propuesta queda dentro de T-88; condición de entrega de la decimoquinta; referencia a spec v1.8 y arquitectura v1.8. |
| 1.8 | 2026-10-19 | Detalle: decimosexta `/verificar` (NO APTO): se agregan B-33 (H-79) y B-34 (H-80), que reusan los ids libres (la B-33 de la decimoquinta quedó dentro de T-88); H-81 sube a Alto y va a la v1.0 por `/cambio`; H-82, H-83 y H-84 a H-86 van a la v1.1; nueva condición de entrega; se corrige el progreso. |
| 1.9 | 2026-10-19 | C-09: se agrega T-90 (Fase 8, H-81: HEAD como GET en RN-29 y 400 ante override de método); la condición de entrega de H-81 rige hasta T-90; referencia a spec v1.9 y arquitectura v1.9. |
| 1.9 | 2026-10-19 | Detalle: decimoséptima `/verificar` (NO APTO): se agregan B-35 (H-87), B-36 (H-88) y B-37 (H-90) para la v1.0; nueva condición de entrega; se corrige el progreso. |
| 1.9 | 2026-10-19 | Detalle: decimoctava `/verificar` (NO APTO por H-95): H-95 y H-96 van a un `/cambio` de CA-14.2 en vez de una tarea B-xx; H-89 queda como riesgo en S-39; H-97 a H-99 van a la v1.1; nueva condición de entrega. |
| 2.0 | 2026-10-19 | C-10: referencias a spec y arquitectura v2.0; se agregan T-91 (tabla de estados del breaker, v1.0) y T-92 (tasa mínima de body para los probes, v1.1); nota en B-35; cobertura de CA-13.6 y CA-14.x; la condición de H-95 queda hasta T-91; se corrige el progreso. |
| 2.1 | 2026-10-19 | C-11: referencias a spec y arquitectura v2.1; se agrega T-93 (400 ante `X-Original-URL` y `X-Rewrite-URL`, v1.0); cobertura de CA-07.7; se corrige el progreso. |
| 2.2 | 2026-10-19 | Decimonovena `/verificar` (NO APTO por H-100 y CA-13.6) y C-12: referencias a spec y arquitectura v2.2; se agregan B-38 (H-101), B-39 (H-102) y T-94 (falla atribuible al upstream, v1.0); los Bajos van a la v1.1; nueva condición de entrega; cobertura de CA-13.x, CA-14.1 y CA-14.5; se corrige el progreso. |
| 2.2 | 2026-10-20 | Detalle: vigésima `/verificar` (NO APTO por H-109, CA-13.1 y CA-13.7): se agregan B-40 (H-109: la conexión cuenta en `timeout_ms` y su timeout es falla, decidido por el usuario), B-41 (H-110) y B-42 (H-111) para la v1.0, con los tests de H-112 y la regla de usuario de probarlas con el transport real contra un servidor de verdad; nueva condición de entrega; los Bajos van a la v1.1; cobertura de CA-13.x; se corrige el progreso. |
| 2.2 | 2026-10-20 | Detalle: vigesimoprimera `/verificar` (NO APTO por H-118, CA-13.7 y CA-14.5): se agrega B-43 (H-118, con los tests de H-125 y el `reason="connection"` del timeout de conexión de H-126, decidido por el usuario) para la v1.0; nueva condición de entrega; H-119 a H-124 y el resto de H-126 van a la v1.1; se corrige el progreso. |
| 2.2 | 2026-10-20 | Detalle: decisión de H-38 (CA-23.1, RN-14, opción 1): se agregan B-44 (recorte de `target` a 128 caracteres con `…`) y B-45 (auditar toda escritura de administración con status ≥ 400) para la v1.0, y T-95 (retención de `audit_log`, v1.1, bloqueada hasta `/cambio` de RN-14); se corrige el progreso. |
| 2.2 | 2026-10-20 | Detalle: vigesimosegunda `/verificar` (NO APTO por H-127 y H-131): se agregan y quedan hechas B-46 (H-127), B-47 (H-131) y B-48 (H-128), decididas por el usuario para la v1.0; nueva condición de entrega; se corrige el progreso. |
| 2.3 | 2026-10-20 | C-13: referencias a spec y arquitectura v2.3; se agrega T-96 (headers de reenvío y de IP según CA-04.5 v2.3 y CA-04.8, v1.0); cobertura de CA-04.5 y CA-04.8; condición de entrega de Kubernetes (`TRUSTED_PROXIES` con el CIDR del Ingress); se corrige el progreso. |
| 2.3 | 2026-10-20 | Detalle: vigesimotercera `/verificar` (NO APTO por H-141): se agrega B-49 (tope de dial y de handshake TLS del pool = `REQUEST_DEADLINE_MS`, con un test permanente de fugas y los tests de H-149 y H-150, v1.0, decidido por el usuario); nueva condición de entrega; los Medios y Bajos van a la v1.1 por el criterio del usuario; se corrige el progreso. |
| 2.3 | 2026-10-20 | Detalle: B-49 hecha; se corrige la nota de B-47 (el plazo de la request no acotaba el dial) y la condición de entrega de H-141; se corrige el progreso. |
| 2.3 | 2026-10-21 | Detalle: vigesimocuarta `/verificar` (NO APTO por H-152, H-153 y CA-13.7 en WebSocket): se agregan B-50 (go1.27.3, H-152) y B-51 (tope por intento = `timeout_ms` con un solo contexto para dial y handshake, H-153, H-154 y H-155, opción b), decididas por el usuario para la v1.0; nueva condición de entrega; H-156 a H-160 van a la v1.1; se corrige el progreso. |
| 2.3 | 2026-10-21 | Detalle: B-50 hecha (go1.27.3); se corrige el progreso. |
| 2.3 | 2026-10-21 | Detalle: B-51 hecha (tope por intento = `timeout_ms`, un solo contexto para dial y TLS); se corrige la nota de B-49 y la condición de entrega de H-153; se corrige el progreso. |
| 2.3 | 2026-10-21 | Detalle: vigesimoquinta `/verificar` (NO APTO por H-161 y CA-13.6): se agrega B-52 (el plazo vencido gana sobre el error del intento, opción a, con los tests de H-162 y H-163), decidida por el usuario para la v1.0; condiciones de entrega nuevas; H-164 a H-167 van a la v1.1; se corrige el progreso. |
