# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-17
> Alcance: Fase 1 completa (T-06 a T-14, T-72) + B-10 a B-16 (HU-01, HU-04, HU-16 hasta CA-16.8, HU-17 parcial, CA-23.1, HU-24, HU-25 parcial, CA-26.1/26.3/26.4, arranque de HU-27, CA-28.4, HU-32 parcial, HU-33, RNF-01, RNF-10) · Spec v1.4 · Última tarea incluida: T-14

Séptima verificación. Rango nuevo revisado: `d34f63f..ed859c7` (B-13 a B-16, T-72, T-14). La sexta (`f78071c`, NO APTO) quedó en git; su ❌ y sus tres Altos se cerraron (ver §5.1). T-16, T-17 y T-73 (Fase 2) quedan fuera; solo se miró lo que tocan del camino de `register`.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 99 tests de primer nivel pasan / 0 fallan (192 con subtests; incluye los de Fase 2) |
| Integración | `go test -race -count=1 -tags integration ./...` | 134 pasan / 0 fallan (227 con subtests); Postgres 18 con testcontainers |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 2 pasan / 0 fallan (`TestCA_33_2_…`, `TestCA_33_1_…`) |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK, imagen de 4 459 520 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 2 033 ns/op, 0 allocs con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 | `TestCA_01_1_LongestPrefixWins`, `TestCA_01_1_EscapedCharactersRouteLikeTheirDecodedForm` | ✅ | |
| CA-01.2 | `TestCA_01_2_PrefixEndsOnSegmentBoundary`, `TestRouteMatchErrors` | ✅ | |
| CA-01.3 | `TestCA_01_3_MethodFilterIgnoresCase` | ✅ | Manual: `DELETE` en ruta `GET` → 404 |
| CA-01.4 | `TestCA_01_4_EmptyMethodsAcceptAny` | ✅ | |
| CA-01.5 | `TestCA_01_5_StaticPrefix` | ✅ | |
| CA-01.6 | `TestCA_01_6_InactiveServiceNotInTable`, `TestCA_01_6_And_25_6_…` | ✅ | |
| CA-01.7 | `TestCA_01_7_Normalize`, `TestCA_01_7_UpstreamGetsNormalizedPath` | ✅ | Manual §3 |
| CA-01.8 | `TestCA_01_8_EncodedSlashAndDotRejected`, `TestRouteMatchErrors` (`{`, `"`, `..;`, `;x`, `%5c`, `%00`), `TestRN_25_UpstreamKeepsReservedEscapes` | ✅ | B-13 y T-72; sub-delims crudos sin test (H-07) |
| CA-04.1 a 04.4 | `TestCA_04_1_…` a `TestCA_04_4_…` | ✅ | |
| CA-04.5 | `TestCA_04_5_ForwardedHeadersAndNoHopByHop` | ✅ | `Upgrade` no se filtra (H-01) |
| CA-04.6 | `TestCA_04_6_ForwardedProtoOnlyFromTrustedProxy` | ✅ | |
| CA-04.7 | `TestCA_04_7_ResponseKeptExceptCORS` | ✅ | |
| CA-16.1 | `TestCA_16_1_…` (unit e integración) | ✅ | |
| CA-16.2 | `TestCA_16_2_NameAndUpstreamRequired` | ✅ | Manual: 400 con el texto exacto |
| CA-16.3 | `TestCA_16_1_And_16_3_RegisterStoresDefaults` | ✅ | |
| CA-16.4 | `TestCA_16_4_InvalidFields`, `TestCA_16_4_TrailingSlashStripped` | ✅ | Validación floja de prefijo y URL (H-11, H-16) |
| CA-16.5 | `TestCA_16_5_ReRegisterUpdatesSentFieldsAndReactivates` | ✅ | Cubierto a medias (H-14) |
| CA-16.6 | `TestCA_16_1_RoutesCountsServiceRoutes` | ✅ | |
| CA-16.7 | `TestCA_16_7_BodyVersionWinsOverSpec` | ✅ | |
| CA-16.8 | `TestCA_16_8_…`, `TestCA_16_1_And_16_8_…`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | |
| CA-17.1 | `TestCA_17_1_*` | ✅ | Timeout de 10 s sin test (H-14) |
| CA-17.4 | `TestCA_17_1_And_17_4_PathPatternAndIgnoredKeys` | ✅ | |
| CA-17.5 | `TestCA_17_5_DownloadFailures`, `TestCA_17_5_FailedDiscoveryChangesNothing` | ✅ | B-15 solo probado sin prefijo (H-08) |
| CA-23.1 | `TestCA_16_8_And_23_1_VersionNotifyAndAuditInSameTx` | ✅ | `result=error` con contexto vencido (H-04) |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | Manual: 401 sin token, 403 con readonly |
| CA-25.1 | `TestCA_25_1_PublicPortClosedUntilTableLoads`, `TestCA_25_1_OnlyProbesAndMetricsBeforeTable`, revisión de `app.go` | ✅ | El código cumple; el test no detecta abrir el público antes (H-02) |
| CA-25.2 | `TestCA_25_2_*` | ✅ | |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | Frágil en CI (H-14) |
| CA-25.6 | `TestCA_01_6_And_25_6_…` | ⚠️ | La métrica `gateway_config_version` es de T-33 |
| CA-26.1 | `TestCA_26_1_DatabaseDownEndsStart`, `TestCA_26_1_StartsInOrderAndStops`, `TestCA_26_1_InvalidConfigExitsNamingVariable`, manual §3 | ⚠️ | Orden admin → base → migraciones → tabla → público ✅; Redis y poller son de T-29/T-41. Fallos de migración y de tabla sin test (H-03) |
| CA-26.3 | `TestCA_26_3_*` | ✅ | |
| CA-26.4 | `TestCA_26_4_*` | ✅ | |
| CA-27.1/2/3/8/9 (arranque) | `config_test.go`, `TestCA_26_1_InvalidConfigExitsNamingVariable`, manual §3 | ✅ | Cierra el ⚠️ que esperaba T-14 |
| CA-28.4 | `TestCA_28_4_RequestIDReachesUpstreamAndErrors` | ✅ | Manual: id del cliente en respuesta y upstream |
| CA-32.1 | `TestCA_32_1_HealthzWithoutTokenOrTable` | ✅ | |
| CA-32.2 | `TestCA_32_2_And_32_3_Readyz`, integración de `app` | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` | ⚠️ | Corte a 1 s sin test (H-14); `shutting down` es de T-47 |
| CA-33.1 | `make build`, `TestCA_33_1_ProxiesToPublicHTTPSUpstream` | ✅ | El e2e necesita internet (H-06) |
| CA-33.2 | `TestCA_33_2_RequestThroughComposeReachesEcho`, manual §3 | ⚠️ | Sin Prometheus en el compose (T-48) y sin dueño en la trazabilidad (H-05) |
| CA-33.3 | Revisión: `README.md:33-42`, `extra_hosts` en `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, `depguard` (`hot-path-routing`, B-14) | ✅ | depguard no es transitivo; el test con `QueryTracer` es de T-22 (H-20) |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | No prueba que el proxy use el pool (mutación en verde, H-14) |

**Resumen:** 38 ✅ · 0 ❌ · 4 ⚠️ (los cuatro son partes de T-29/T-41, T-33, T-47 y T-48)

## 3. Prueba manual
Compose levantado con `docker compose -p verif up --build --wait` y secretos generados al momento (sin `.env`); después `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `GET :8080/echo/hello` | 200 de `echo`, path `/hello`, `X-Forwarded-*` | ✅ |
| `GET /echo/items/42?x=1` con `X-Request-ID: verif-abc` | 200, query intacta, mismo id en respuesta y upstream | ✅ |
| `DELETE /echo/items/42` (ruta solo `GET`) y `GET /nope` | 404 `route not found` | ✅ |
| `/echo/%2e%2e/admin`, `/echo/a%2Fb`, `/echo/a;b` | 400 `invalid path` | ✅ |
| `/echo/hello/../items/7` | Se resuelve a `/items/7` | ✅ |
| `/echo/items/a%3Bb` | Pasa (C-03) | ✅ 200 (`echo` muestra el path decodificado; los bytes al upstream los prueba `TestRN_25_…`) |
| `:9090/healthz`, `/readyz` | 200 | ✅ |
| `GET /gateway/routes` sin token / con readonly; `POST /gateway/register` con readonly | 401 / 200 / 403 | ✅ |
| `docker inspect` de puertos | 9090 solo en `127.0.0.1` | ✅ |
| Postgres detenido + reinicio del gateway | Sale ≠ 0 con ERROR que nombra la base | ✅ `exit=1`, `database unavailable: …` |
| Imagen sin `ADMIN_TOKEN` | Sale ≠ 0 y nombra la variable | ✅ `exit 1`, `ADMIN_TOKEN: missing required variable` |
| `GET /echo/hello` con `Connection: Upgrade` + `Upgrade: h2c` | El upstream no recibe el upgrade | ❌ `echo` recibe `Upgrade: h2c` y `Connection: Upgrade` (H-01) |

**Mutaciones ejecutadas** (`go test -overlay`, sin tocar el árbol):

| Mutación | Resultado | Hallazgo |
|---|---|---|
| `app.go`: abrir el público justo después del `Ping` | Verde | H-02 |
| `app.go`: ignorar el error de `db.Migrate` | Verde | H-03 |
| `app.go`: `dbStartTimeout = time.Hour` | Verde | H-03 |
| `normalize.go`: quitar `:` y `@` de los sub-delims | Verde | H-07 |
| `discovery.go`: chequeo de `/` solo con prefijo vacío | Verde | H-08 |
| `proxy.go`: `Transport: http.DefaultTransport` | Verde | H-14 |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos ni Altos. Las sondas de `Normalize` y el proxy (path base del upstream, prefijos con sub-delims o escapes no reservados, `//x`, `%25%32%46`) dan lo esperado. Un Medio de documentos: CA-33.2 está a medias y sin dueño (H-05). Bajos: `/readyz` en 200 antes de que escuche el público, SIGTERM durante el arranque, depguard no transitivo, `shortcut:` frente a `ponytail:`, `db.NewPool` sin uso, e2e con internet y `Fprintf` en `Normalize`.
- **Tests (`vibe:revisor-tests`):** B-13, B-14, B-16 y T-72 tienen tests que fallarían. Marcó como **Alto** que CA-25.1 y CA-26.1 no detectan cambios de orden ni fallos de migración o de tabla. Confirmé las tres mutaciones (§3). Los registro como **Medio** (H-02, H-03) porque el código cumple, lo verifiqué leyéndolo y a mano, y así se clasificaron los huecos equivalentes de la sexta (H-07 a H-09). Medios: `MarkAuditError` con el contexto vencido (H-04), sub-delims sin test (H-07), B-15 sin prefijo (H-08), e2e fuera de CI (H-06) y huecos heredados (H-14). Sus mutaciones eran razonadas; ejecuté seis.
- **Seguridad (`vibe:auditor-seguridad`):** un **Alto**, el h2c smuggling (H-01): el proxy reenvía cualquier `Upgrade`. El auditor obtuvo un 101 contra un `httptest`, y yo confirmé que `Upgrade: h2c` llega al upstream del compose. Bajos: escapes que pasan codificados (riesgo residual de C-03, H-17), validación de `register` (H-11, H-16, H-10), SSRF (H-12), orden no determinista con prefijos idénticos (H-25), solo `ReadHeaderTimeout` (atajo de T-47) e imágenes del compose sin digest (H-24). B-13, B-16 y T-72 aguantaron las sondas de bypass. Sin secretos en el repo ni en los 54 commits.
- **Rendimiento (`vibe:auditor-rendimiento`):** RNF-01 con margen: peor caso de 2,4 µs y 0 allocs con 1 000 rutas. Medios: buffer de 32 KB por request (H-09), y `INSERT` por ruta sin tope más un chequeo de conflictos O(n·m) con el lock global tomado (H-10). Bajos: asignaciones de `Normalize` y `url.Parse` por request (H-23).
- **Ponytail (`/ponytail-review` de `d34f63f..HEAD`, Fase 1):** "Ship". Dos "nice to have" (SIGTERM en el arranque, H-19; `Fprintf`, H-23). No hay código que sobre.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | El proxy reenvía cualquier `Upgrade` (también `h2c`) y devuelve el 101 del upstream. Un cliente sin token entra por una ruta pública y, dentro del túnel HTTP/2, pide cualquier path y método al upstream: se saltea el ruteo, `allowed_methods` y, desde la Fase 3, auth y rate limit (CA-05.3) | §3: `echo` recibe `Upgrade: h2c`; sonda del auditor con 101 y `HTTP2-Settings` intactos; `proxy.go:27-40` | `/arreglar`: si `Connection` trae `upgrade`, aceptar solo `Upgrade: websocket` (sin distinguir mayúsculas) y, si no, borrar `Upgrade` o responder 400; test con `h2c` que espere que el upstream no lo reciba |
| H-02 | Medio | El test de CA-25.1 no distingue entre abrir el puerto público antes o después de cargar la tabla: la base colgada corta en el `Ping`, y la red de seguridad de `routeMatch` da el mismo 404 | Mutación §3 en verde; `app_test.go:100`, `routematch.go:33` | Integración: `LOCK TABLE routes` desde otra sesión, `/readyz` 503 y dial al público que falla; soltar el lock y esperar 404 |
| H-03 | Medio | CA-26.1: los fallos de migraciones (`errMigrations`) y de tabla (`errTable`) no tienen test, y el tope de 10 s del ping lo tapa el `connect_timeout=2` del DSN del test | Mutaciones §3 en verde; `app_test.go:65`, `:126` | Tests con `goose_db_version` sin esquema (→ `errTable`) y usuario sin `CREATE` (→ `errMigrations`); `hangingDB` sin `connect_timeout` y el tope reducible o con `synctest` |
| H-04 | Medio | Si la recarga falla por el tope de 5 s, `MarkAuditError` recibe el mismo contexto vencido y no puede marcar `result=error`: la fila de auditoría queda en `ok` (CA-23.1, S-04) | `admin/server.go:116-119`; el fake de `admin_test.go:56` ignora el contexto | `/arreglar`: un contexto propio para `MarkAuditError`; test con `Reload` que espera `ctx.Done()` dentro de `synctest` |
| H-05 | Medio | CA-33.2 pide Prometheus (9091, con token) y el compose no lo levanta. T-14 figura `[x]` como si cubriera CA-33.2 entero, la trazabilidad lo asigna solo a T-14 y T-48 no lo menciona | `compose.yaml`; `04-tareas.md:200`, `:732` | Corrección de detalle: "CA-33.2 (parcial, sin Prometheus)" en T-14, CA-33.2 en el "Cubre" de T-48 y `T-14, T-48` en la trazabilidad |
| H-06 | Medio | El e2e no corre en CI; el de CA-33.1 necesita `https://example.com` y `POST /gateway/routes` (T-16), y usa los puertos fijos 8080/9090, que chocan con un compose local | `.github/workflows/ci.yml`; `smoke_test.go:21-24`, `:96-112` | Job de e2e en CI (o el motivo anotado); skip explícito sin internet; puertos por variable |
| H-07 | Medio | Desde B-16 ningún test manda sub-delims crudos (`:`, `@`, `+`, `=`, `!`, `$`, `&`, `'`, `(`, `)`, `*`, `,`, `~`): si se quita uno de la lista, el upstream recibe `%3A` en vez de `:` | Mutación §3 en verde; `normalize.go:44` | Sumar `/p/items:batch`, `/p/a+b=c`, `/p/x@y!$&'()*,`, `/p/a~b` a `TestRN_25_UpstreamKeepsReservedEscapes` |
| H-08 | Medio | B-15 se prueba solo con prefijo vacío y sin afirmar el mensaje; el bug era con prefijo (`/api` + `x`) | Mutación §3 en verde; `discovery_test.go:89-91` | Mismo caso con `prefix = "/api"` y mensaje `invalid path "x"` |
| H-09 | Medio | `ReverseProxy` sin `BufferPool`: 32 KB de basura por request (la mayor parte de los 47 KB/op del pipeline) | Benchmark del auditor; `proxy.go:28` | `BufferPool` con `sync.Pool`, midiendo con `-benchmem` |
| H-10 | Medio | El registro inserta una ruta por `INSERT` y sin tope de operaciones; `checkPrefixConflicts` es O(propios × ajenos) y corre con `config_state` bloqueado (7,4 ms con 1 000 × 1 000; con un spec de 10 MB, segundos que frenan toda escritura de admin y alargan el `Lookup` lineal) | `register.go:189-198`, `conflict.go:31-46`; benchmarks del auditor | `INSERT … unnest` y tope de rutas por spec (decisión de spec: `/cambio`); prefijos ordenados si sigue sin tope |
| H-11 | Medio | `upstream_url` acepta query y fragmento: un `?token=` termina en `routes` y `audit_log` (RNF-07) | `register.go:56`; auditor (H-04 de la sexta) | Rechazar `RawQuery` y `Fragment`, como `config.parseWebURL` |
| H-12 | Medio | El SSRF de `register` es más amplio que lo aceptado en §9: sigue redirecciones, y el 502 lleva el error de red (sirve para escanear puertos internos); el DNS rebinding no está en §9 | `register.go:111`, `discovery.go:48-55` (H-05 de la sexta) | `CheckRedirect` con `http.ErrUseLastResponse`, motivo genérico (detalle al log) y §9 actualizado |
| H-13 | Medio | `Register` sigue con `r.Context()`: si el cliente corta durante el `COMMIT`, pgx puede dar error aunque la base confirmó, y se responde 500 sin recargar | `admin/register.go:16` (H-27 de la sexta) | Contexto sin cancelación con tope propio |
| H-14 | Medio | Huecos de test heredados de la sexta: CA-25.3 con reloj real y umbrales ajustados; corte a 1 s de `/readyz`; timeout de 10 s del OpenAPI; el proxy no prueba que usa el pool de RNF-10 (mutación en verde); CA-16.5 y el `before` de CA-23.1 a medias; re-registro con descubrimiento; límites 0/100 de CA-16.4 | Sexta H-06 a H-12; mutación de `Transport` en §3 | Una tarea de tests que los cierre juntos |
| H-15 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` ya creadas | `register.go`, `proxy.go:32` (H-13 de la sexta) | Que T-21 lo cubra explícitamente, con test |
| H-16 | Bajo | `public_prefix` y las claves de `paths` solo exigen `/` inicial: aceptan `{`, `..`, `//`, `?`, espacios y controles (`/{x}` da prefijo estático `/`) | `register.go:59-63`, `discovery.go:71-76` | Exigir `Normalize(p) == p` y `{` solo como segmento entero |
| H-17 | Bajo | Riesgo residual de C-03: `..%3B`, `..%09`, `%252e%252e`, UTF-8 sobrelargo (`%C0%AE`) y el punto de ancho completo llegan codificados al upstream; uno que decodifique dos veces o normalice Unicode podría resolver `..` | Sondas del auditor y del revisor; `normalize.go:26-40` | Anotarlo como riesgo aceptado en arquitectura §9 (o ampliar S-32) |
| H-18 | Bajo | `/readyz` da 200 apenas carga la tabla, antes de que el puerto público escuche; si ese `Listen` falla, un balanceador ve "ready" justo antes de que el proceso muera | `app.go:77-83` | Abrir el listener público antes de `Reload` y llamar a `Serve` después |
| H-19 | Bajo | Un SIGTERM durante el ping o las migraciones sale con código 1 y un ERROR engañoso | `app.go:69-80`, `main.go:51-55` | `if ctx.Err() != nil { return nil }`; o dejarlo para T-47 |
| H-20 | Bajo | RNF-01: depguard solo mira imports directos; `routing` usa el `Loader` de `catalog` y nada prueba "0 SQL por request" | `.golangci.yml:51-55` | Test con `QueryTracer` de T-22 (ya previsto) o un loader que cuente llamadas |
| H-21 | Bajo | Los atajos usan `// shortcut:`, pero CLAUDE.md y arquitectura §12 piden `ponytail:`; un grep por `ponytail:` no encuentra ninguno | `app.go:66`, `register.go:188`, `routes.go:66`, `table.go:30` | Unificar la etiqueta (corrección de detalle en la convención o en el código) |
| H-22 | Bajo | `db.NewPool` quedó sin uso en producción: `app` usa `pgxpool.New`, que conecta de forma perezosa (D-16) | `platform/db/pool.go:11` | Moverlo a `dbtest` o dejar una sola forma |
| H-23 | Bajo | Rendimiento menor: `Normalize` hace 7 allocs en un path plano y un `Fprintf` por escape (816 allocs con 800 escapes); `url.Parse(UpstreamURL)` en cada request | Benchmarks del auditor; `normalize.go:40,47`, `proxy.go:32` | Tabla hex y `b.Grow`; parsear en `NewTable` |
| H-24 | Bajo | `postgres:18-alpine` y `redis:8-alpine` sin fijar por digest (la imagen propia sí lo está) | `compose.yaml:7`, `:22` | `@sha256:` y Dependabot `docker-compose` |
| H-25 | Bajo | Con prefijos idénticos, el orden lo decide un `json_agg` sin `ORDER BY` (hasta T-15 no hay pesos) | `catalog/route.go:74`; auditor | `ORDER BY` determinista en `loadActive` |
| H-26 | Bajo | Siguen los Bajos de la sexta: H-16 (huecos menores de test), H-18 (mensaje que recorre un `map`), H-19 (`X-Request-ID` duplicado o falseable en 9090), H-20 (`before` con dos registros simultáneos), H-21 (`Hijack` y cancelación), H-22 (chequeo de IP duplicado), H-24 (un Postgres por test), H-28 (espera del mutex fuera del tope) | Sexta verificación | Sin cambios de propuesta |

### 5.1 Hallazgos de la sexta verificación
| Anterior | Estado |
|---|---|
| H-25 (Alto, `%2F` con carácter crudo) | Cerrado por B-13; CA-01.8 ✅ |
| H-01 (Alto, rutas de otro servicio) | Cerrado: claves sin `/` por B-15 y prefijos anidados por C-04/T-73 (Fase 2) |
| H-02 (Alto, RNF-01 sin chequeo en `routing`) | Cerrado por B-14 (límite transitivo en H-20) |
| H-03 (`;`, `\`, NUL) | Cerrado por C-03/T-72 (riesgo residual en H-17) |
| H-26 (reservados decodificados) | Cerrado por B-16 (falta el test de sub-delims, H-07) |
| H-04, H-05, H-13, H-14, H-15, H-17, H-23, H-27 | Siguen abiertos: H-11, H-12, H-15, H-09, H-10, H-16, H-23, H-13 |
| H-06 a H-12 | Siguen abiertos, agrupados en H-14 |
| H-16, H-18 a H-22, H-24, H-28 | Siguen abiertos en H-26 |
| Fase 0: B-09 | Sigue abierta |

## 6. Conclusión
**NO APTO.** No hay ❌. Los cuatro ⚠️ son partes de CA asignadas a tareas futuras (T-29/T-41, T-33, T-47, T-48). Lo que bloquea es un hallazgo **Alto**:
- **H-01** (seguridad): el proxy deja pasar un `Upgrade: h2c` y abre un túnel que se saltea el ruteo y, cuando existan, auth y rate limit. Se corrige con `/arreglar` y un test, y es chico.

Además conviene arreglar **H-04**, que es un bug real en la auditoría de la recarga fallida, y corregir el detalle de trazabilidad de **H-05**. Los huecos de test H-02, H-03, H-07, H-08 y H-14 pueden ir en una sola tarea de tests. H-10 necesita `/cambio` si se quiere un tope de rutas por spec. Con H-01 cerrado se repite `/verificar` y la Fase 1 queda lista para `/entregar`.
