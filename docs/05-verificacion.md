# Verificación — API Gateway

> Resultado: APTO | Fecha: 2026-10-17
> Alcance: Fase 1 completa (T-06 a T-14, T-72) + B-10 a B-18 (HU-01, HU-04, HU-16 hasta CA-16.8, HU-17 parcial, CA-23.1, HU-24, HU-25 parcial, CA-26.1/26.3/26.4, arranque de HU-27, CA-28.4, HU-32 parcial, HU-33, RNF-01, RNF-10) · Spec v1.4 · Última tarea incluida: T-14 (+ B-18)

Octava verificación. Rango nuevo: `6b8980b..bf5202a` (B-17, B-18). La séptima (`6b8980b`, NO APTO por H-01) quedó en git; sus dos bugs se cerraron (ver §5.1). T-16, T-17 y T-73 (Fase 2) quedan fuera.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 101 tests de primer nivel pasan / 0 fallan (194 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 136 pasan / 0 fallan (229 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 2 pasan / 0 fallan |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK, imagen de 4 460 032 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 2 079 ns/op, 0 allocs con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 | `TestCA_01_1_LongestPrefixWins`, `TestCA_01_1_EscapedCharactersRouteLikeTheirDecodedForm` | ✅ | |
| CA-01.2 | `TestCA_01_2_PrefixEndsOnSegmentBoundary`, `TestRouteMatchErrors` | ✅ | |
| CA-01.3 | `TestCA_01_3_MethodFilterIgnoresCase` | ✅ | Manual: `DELETE` en ruta `GET` → 404 |
| CA-01.4 | `TestCA_01_4_EmptyMethodsAcceptAny` | ✅ | |
| CA-01.5 | `TestCA_01_5_StaticPrefix` | ✅ | |
| CA-01.6 | `TestCA_01_6_InactiveServiceNotInTable`, `TestCA_01_6_And_25_6_…` | ✅ | |
| CA-01.7 | `TestCA_01_7_Normalize`, `TestCA_01_7_UpstreamGetsNormalizedPath` | ✅ | |
| CA-01.8 | `TestCA_01_8_…`, `TestRouteMatchErrors`, `TestRN_25_UpstreamKeepsReservedEscapes` | ✅ | Sub-delims crudos sin test (H-09) |
| CA-04.1 a 04.4 | `TestCA_04_1_…` a `TestCA_04_4_…` | ✅ | |
| CA-04.5 | `TestCA_04_5_ForwardedHeadersAndNoHopByHop`, `TestCA_04_5_OnlyWebSocketUpgradeReachesUpstream` | ✅ | B-17 cierra el `h2c`; XFF múltiple sin test (H-11) |
| CA-04.6 | `TestCA_04_6_ForwardedProtoOnlyFromTrustedProxy` | ✅ | |
| CA-04.7 | `TestCA_04_7_ResponseKeptExceptCORS` | ✅ | |
| CA-16.1 a 16.3 | `TestCA_16_1_…`, `TestCA_16_2_…`, `TestCA_16_1_And_16_3_…` | ✅ | |
| CA-16.4 | `TestCA_16_4_InvalidFields`, `TestCA_16_4_TrailingSlashStripped` | ✅ | Límites 0/100 sin test (H-18); validación floja (H-15, H-20) |
| CA-16.5 a 16.7 | `TestCA_16_5_…`, `TestCA_16_1_RoutesCountsServiceRoutes`, `TestCA_16_7_…` | ✅ | |
| CA-16.8 | `TestCA_16_8_…`, `TestCA_16_1_And_16_8_…`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | "Antes de responder" lo cubren los tests de error (H-31) |
| CA-17.1, 17.4, 17.5 | `TestCA_17_*` | ✅ | Timeout de 10 s sin test (H-18) |
| CA-23.1 | `TestCA_16_8_And_23_1_…`, `TestCA_23_1_ReloadTimeoutStillMarksAuditError` | ✅ | B-18 cierra el contexto vencido; cliente que corta y tope sin test (H-06) |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | Manual: 401 sin token, 200 con token |
| CA-25.1 | `TestCA_25_1_*`, revisión de `app.go` | ✅ | El código cumple; el test no detecta el orden (H-04) |
| CA-25.2 | `TestCA_25_2_*` | ✅ | Recargas concurrentes sin test (H-12) |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | Reloj real |
| CA-25.6 | `TestCA_01_6_And_25_6_…` | ⚠️ | La métrica `gateway_config_version` es de T-33 |
| CA-26.1 | `TestCA_26_1_*`, manual §3 | ⚠️ | Redis y poller son de T-29/T-41; fallos de migración y de tabla sin test (H-05) |
| CA-26.3, 26.4 | `TestCA_26_3_*`, `TestCA_26_4_*` | ✅ | |
| CA-27.1/2/3/8/9 (arranque) | `config_test.go`, `TestCA_26_1_InvalidConfigExitsNamingVariable` | ✅ | |
| CA-28.4 | `TestCA_28_4_RequestIDReachesUpstreamAndErrors` | ✅ | Manual: id del cliente en respuesta y upstream |
| CA-32.1, 32.2 | `TestCA_32_1_…`, `TestCA_32_2_And_32_3_Readyz` | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` | ⚠️ | Corte a 1 s sin test (H-18); `shutting down` es de T-47 |
| CA-33.1 | `make build`, `TestCA_33_1_ProxiesToPublicHTTPSUpstream` | ✅ | Necesita internet (H-08) |
| CA-33.2 | `TestCA_33_2_RequestThroughComposeReachesEcho`, manual §3 | ⚠️ | Sin Prometheus (T-48) y sin dueño en la trazabilidad (H-07) |
| CA-33.3 | Revisión: `README.md`, `extra_hosts` en `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | Peor caso (404) sin medir, sin test de "0 SQL" (H-24) |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | No prueba que el proxy use el pool (H-18) |

**Resumen:** 38 ✅ · 0 ❌ · 4 ⚠️ (partes de CA asignadas a T-29/T-41, T-33, T-47 y T-48)

## 3. Prueba manual
Compose levantado con `docker compose -p verif up --build --wait` y secretos generados al momento; después `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `GET :8080/echo/hello` | 200 de `echo`, path `/hello`, `X-Forwarded-*` | ✅ |
| `GET /echo/items/42?x=1` con `X-Request-ID: verif-xyz` | 200, query intacta, mismo id en respuesta y upstream | ✅ |
| `DELETE /echo/items/42` y `GET /nope` | 404 | ✅ |
| `/echo/%2e%2e/admin`, `/echo/a%2Fb`, `/echo/a;b` | 400 | ✅ |
| `:9090/healthz`, `/readyz` | 200 | ✅ |
| `GET /gateway/routes` sin token / con admin | 401 / 200 | ✅ |
| Puertos | 9090 solo en `127.0.0.1` | ✅ |
| `Connection: Upgrade, HTTP2-Settings` + `Upgrade: h2c` (curl a mano y `--http2`) | El upstream no recibe `Upgrade`, `Connection` ni `HTTP2-Settings`; 200 HTTP/1.1 | ✅ (cierra H-01 de la séptima) |
| `Upgrade: websocket` con `Sec-WebSocket-*` | Llega al upstream como websocket | ✅ (`echo` no hace handshake: 200) |
| Postgres detenido + reinicio del gateway | Sale ≠ 0 con ERROR que nombra la base | ✅ `exit=1`, `database unavailable: …` |

**Mutaciones ejecutadas** (`go test -overlay`, sin tocar el árbol):

| Mutación | Resultado | Hallazgo |
|---|---|---|
| `proxy.go`: sin el filtro de B-17 | Rojo | — |
| `proxy.go`: B-17 sin borrar `Connection` | Rojo | — |
| `server.go`: `MarkAuditError(ctx)` (revertir B-18) | Rojo | — |
| `server.go`: `MarkAuditError(r.Context())` | Verde | H-06 |
| `server.go`: `markCtx` sin `WithTimeout` | Verde | H-06 |
| `app.go`: ignorar el error de `tables.Reload` (unit + integración) | Verde | H-05 |
| Sonda: `Upgrade: wébsocket` (UTF-8) | 502 `upstream unavailable`, sin llegar al upstream | H-30 |

El revisor de tests corrió además: `readyDBTimeout = 30s`, `initial_weight` solo 1..99, sin `db.Migrate`, `discoveryTimeout = 10min`, XFF solo el primer header y `Reloader` sin mutex: todas en verde (H-05, H-11, H-12, H-18).

## 4. Revisión de código
- **General (`vibe:revisor`):** B-17 y B-18 correctos; comparó el filtro con `reverseproxy.go` de Go 1.27 (`Rewrite` después de quitar hop-by-hop; `handleUpgradeResponse` compara contra la request saliente, así que un 101 no pedido da 502). Sin Críticos ni Altos. Bajos nuevos: `Upgrade` no ASCII y cancelación del cliente salen como 502 con ERROR (H-30, lo confirmé con una sonda), test de B-18 sin el tope (H-06, confirmado), test de B-17 sin upstream que intente el 101 (H-31), `time.Now()` directo en `logging.go` (H-31). Confirmó abiertos H-13, H-11, H-12, H-02, H-03 y H-28 de la anterior.
- **Tests (`vibe:revisor-tests`):** los tests de B-17 y B-18 fallan al revertir el arreglo. Marcó como **Alto** que nada prueba que el arranque migre una base vacía ni que un fallo de tabla corte el arranque (m9, m10). Confirmé m10. Lo registro como **Medio** (H-05): el código cumple (`app.go:78-80`, revisado), el e2e arranca sobre una base vacía, y es el mismo hueco que la séptima clasificó como Medio. Medios nuevos: B-18 sin el caso del cliente que corta (H-06), XFF múltiple y `Forwarded` entrante sin comprobar (H-11), recargas concurrentes sin test (H-12), carrera de tiempo en el test de CA-25.1 (en H-04). Bajos: `got` compartido entre iteraciones, peer IPv4-mapped, `bearer` en minúsculas, CA-32.1 sin dependencias, log ERROR con base caída (H-31).
- **Seguridad (`vibe:auditor-seguridad`):** probó 12 variantes contra B-17 (listas con coma, varias líneas, mayúsculas, espacios, `websocket/13`, 101 del upstream, `PRI *`, `CONNECT`): ninguna hace pasar `h2c`. Marcó como **Alto** que las rutas `auth_type=jwt` (el default) se sirven sin token y que el `X-User-ID` del cliente llega al upstream. Lo registro como **Medio** (H-01): Auth (HU-10) y el borrado de identidad (CA-11.1, RN-09) son tareas aprobadas de la Fase 3, la Fase 1 no las promete y su objetivo es el compose local; pero condiciona la entrega (ver §6). Medios: túnel websocket si el upstream responde 101 sin handshake (H-02) y sin timeouts de servidor ni tope de body (H-03). Bajos: H-15, H-16, H-20 de siempre. Sin secretos en el repo ni en la historia; govulncheck limpio.
- **Rendimiento (`vibe:auditor-rendimiento`):** RNF-01 con margen. Nuevo Medio: sin `ResponseHeaderTimeout` hacia el upstream, un upstream colgado retiene goroutines y conexiones (en H-03). Nuevo Bajo: el benchmark dice que `/svc999` es el peor caso, pero el peor real es un 404 que recorre las 1 000 rutas, y no mide `Normalize` (H-24). Sigue: `BufferPool` (H-13), `INSERT` por operación (H-14), logger sin buffer, recarga con `json_agg` y allocs de `Normalize` (H-27). B-17 y B-18 no cambian el costo.
- **Ponytail (`/ponytail-review` de `6b8980b..HEAD`):** "Ship". Sin código de más.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Medio | Sin etapa Auth en la Fase 1, las rutas `jwt`/`apikey` se sirven sin token y el `X-User-ID`/`X-User-Scopes` del cliente llega al upstream (el auditor lo marcó Alto) | `gateway/server.go:19`; sonda `TestProbeIdentityUpstreamView` del auditor | Condición de entrega (§6). Si la Fase 1 se expone: `/cambio` con un guard de una línea (401 a toda ruta con `AuthType != none` hasta T-25) y borrar los dos headers en `Rewrite` |
| H-02 | Medio | Un upstream que responde 101 sin handshake websocket real abre un túnel crudo: lo que viaja dentro se saltea ruteo, métodos y, desde la Fase 3, auth y rate limit. El upgrade se acepta en cualquier ruta y método | `proxy.go:40-46`; sonda `TestProbeWebsocketTunnelBypassesRouting` | Que T-43 (HU-05) lo cubra: solo `GET` con `Sec-WebSocket-Key`/`Version: 13`, validar `Sec-WebSocket-Accept` en el 101, y solo rutas con websocket |
| H-03 | Medio | Sin `ResponseHeaderTimeout` hacia el upstream, sin `Read`/`Write`/`IdleTimeout` en el servidor público y sin tope de body: un upstream colgado o un cliente lento retienen goroutines y conexiones | `proxy.go:17-23`, `app.go:103` (atajo de T-47); T-38, SizeLimit | Planificado en T-38/T-47; condición de entrega (§6). Mientras tanto, una línea `tr.ResponseHeaderTimeout = 5 * time.Second` con `shortcut:` |
| H-04 | Medio | El test de CA-25.1 no distingue abrir el público antes o después de la tabla, y depende de `connect_timeout=2`: con CI lento puede comprobar con `run` ya terminado | Séptima H-02; `app_test.go:50-61`, `:93-109` | `LOCK TABLE routes` desde otra sesión; quitar `connect_timeout`; verificar que `done` sigue abierto antes de mirar el puerto |
| H-05 | Medio | CA-26.1: ningún test unit/integración prueba que se migre al arrancar (`dbtest.Start` ya migra) ni que un fallo de tabla corte el arranque (el revisor lo marcó Alto) | Mutación §3 en verde; séptima H-03 | `TestCA_26_1_StartMigratesAnEmptyDatabase` y `TestCA_26_1_TableLoadFailureEndsStart` (`REVOKE SELECT ON routes`) |
| H-06 | Medio | El test de B-18 no detecta usar `r.Context()` (cliente que corta → fila en `ok`) ni quitar el tope de 5 s (`MarkAuditError` colgado para siempre) | Mutaciones §3 en verde; `admin_test.go:319` | Caso con `afterSaved = cancel` + `tables.err`; fake que exija `ctx.Deadline()` |
| H-07 | Medio | CA-33.2 pide Prometheus y el compose no lo levanta; T-14 figura como si lo cubriera entero y T-48 no lo menciona | `04-tareas.md:200`, `:735` | Corrección de detalle: "CA-33.2 (parcial)" en T-14, CA-33.2 en T-48 y `T-14, T-48` en la trazabilidad |
| H-08 | Medio | El e2e no corre en CI, CA-33.1 necesita internet, y usa los puertos fijos 8080/9090 | Séptima H-06 | Job de e2e en CI (o motivo anotado); skip sin internet; puertos por variable |
| H-09 | Medio | Ningún test manda sub-delims crudos | Séptima H-07 | Sumar casos a `TestRN_25_…` |
| H-10 | Medio | B-15 probado solo con prefijo vacío | Séptima H-08 | Caso con `prefix = "/api"` |
| H-11 | Medio | XFF con varios headers y `Forwarded` entrante sin comprobar: tomar solo el primer `X-Forwarded-For` pasa la suite | Mutación del revisor; `gateway_test.go:127-154` | Dos headers XFF → cadena completa; afirmar `Forwarded == ""` |
| H-12 | Medio | CA-25.2 con recargas concurrentes sin test: sin el mutex del `Reloader` todo sigue verde (`-race` no lo ve, `cur` es atómico) | Mutación del revisor; `reloader_test.go:89` | `Loader` que retiene v4 hasta que v5 guarde; esperar versión 5 |
| H-13 | Medio | `ReverseProxy` sin `BufferPool`: 32 KB por request | Séptima H-09 | `sync.Pool`, medir con `-benchmem` |
| H-14 | Medio | Un `INSERT` por operación y chequeo de conflictos O(n·m) con el lock global | Séptima H-10 | `INSERT … unnest` (en T-21) y tope por spec (`/cambio`) |
| H-15 | Medio | `upstream_url` acepta query y fragmento: secretos en `routes`/`audit_log`, y `discover` pide `…?x=1/openapi.json` | `register.go:56`, `discovery.go:42` | Rechazar `RawQuery`, `Fragment`, `Opaque` |
| H-16 | Medio | SSRF de `register` más amplio que §9: sigue redirects y el 502 lleva el error de red | `register.go:111`, `discovery.go:48-55` | `CheckRedirect` + motivo genérico; §9 al día |
| H-17 | Medio | `Register` con `r.Context()`: cliente que corta durante el `COMMIT` → 500 sin recargar | `admin/register.go:16` | Contexto sin cancelación con tope |
| H-18 | Medio | Huecos de test heredados: umbral de 1 s de `/readyz`, timeout de 10 s del OpenAPI, `initial_weight` 0/100, proxy sin probar el pool de RNF-10, CA-16.5 y `before` de CA-23.1 a medias | Mutaciones del revisor y de la séptima | Una tarea de tests junto con H-04 a H-06, H-09 a H-12 |
| H-19 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` | Séptima H-15 | Que T-21 lo cubra |
| H-20 | Bajo | `public_prefix`, claves de `paths` y `path_pattern` solo exigen `/` inicial | `register.go:59-63`, `routes.go:63` | Exigir `Normalize(p) == p` |
| H-21 | Bajo | Riesgo residual de C-03 (`..%3B`, `%252e`, UTF-8 sobrelargo) | Séptima H-17 | Anotarlo en arquitectura §9 |
| H-22 | Bajo | `/readyz` da 200 antes de que escuche el público | `app.go:77-83` | Abrir el listener antes de `Reload` |
| H-23 | Bajo | SIGTERM durante el arranque sale con 1 y ERROR | `app.go:69-80` | `ctx.Err()` → `nil`, o T-47 |
| H-24 | Bajo | RNF-01: depguard no es transitivo, sin test de "0 SQL"; el benchmark mide `/svc999` (posición ~900) y no el 404, que recorre todo, ni `Normalize` | `.golangci.yml:51-55`, `table_bench_test.go:23` | `QueryTracer` de T-22; caso 404 y `Normalize + Lookup` en el benchmark |
| H-25 | Bajo | Los 4 atajos usan `shortcut:`; CLAUDE.md pide `ponytail:` | `grep` | Unificar la etiqueta |
| H-26 | Bajo | `db.NewPool` sin uso en producción | `platform/db/pool.go:11` | Moverlo a `dbtest` |
| H-27 | Bajo | Rendimiento menor: allocs de `Normalize`, `url.Parse` por request, logger a stdout sin buffer (lock compartido), recarga completa con `json_agg` en cada escritura | Auditor; `normalize.go`, `proxy.go:32`, `obs/log.go:10`, `route.go:74` | Solo si T-60 lo muestra |
| H-28 | Bajo | Imágenes del compose sin digest | `compose.yaml:7`, `:22` | `@sha256:` + Dependabot |
| H-29 | Bajo | Con prefijos idénticos, el orden lo decide `json_agg` sin `ORDER BY` | `catalog/route.go:74` | `ORDER BY` determinista |
| H-30 | Bajo | `Upgrade` no ASCII y cancelación del cliente salen como 502 `upstream unavailable` con ERROR: ruido para las alertas de 5xx (T-33/T-48) | Sonda §3; `proxy.go:56-59` | Si `r.Context().Err() != nil`, log en Info; filtro de upgrade antes del proxy |
| H-31 | Bajo | Tests menores: `got` compartido entre iteraciones (B-17, CA-04.4, CA-04.6), sin upstream que intente el 101 de `h2c`, peer IPv4-mapped, `bearer` en minúsculas, CA-32.1 sin dependencias, orden de CA-16.8, ERROR con base caída; `time.Now()` sin inyectar en `logging.go` | Revisores | Junto a la tarea de tests; el reloj, en T-45 |
| H-32 | Bajo | Siguen los Bajos de la sexta (H-16, H-18 a H-22, H-24, H-28) y los túneles websocket no se cierran en el apagado | Sexta verificación; `app.go:86` | T-43/T-47 |

### 5.1 Hallazgos de la séptima verificación
| Anterior | Estado |
|---|---|
| H-01 (Alto, `h2c` smuggling) | Cerrado por B-17 (test, mutaciones y prueba manual) |
| H-04 (auditoría con contexto vencido) | Cerrado por B-18 (huecos de test en H-06) |
| H-02, H-03, H-05 a H-15 | Siguen abiertos: H-04, H-05, H-07, H-08, H-09, H-10, H-13, H-14, H-15, H-16, H-17, H-18, H-19 |
| H-16 a H-26 | Siguen abiertos: H-20 a H-29, H-32 |
| Fase 0: B-09 | Sigue abierta |

## 6. Conclusión
**APTO**, con condiciones. No hay ❌ ni hallazgos Críticos o Altos abiertos; los cuatro ⚠️ son partes de CA asignadas a tareas futuras (T-29/T-41, T-33, T-47, T-48). B-17 y B-18 cierran lo que bloqueaba la séptima.

Dos revisores marcaron un **Alto** que bajé a Medio, con evidencia. **Decidilo vos:** si no estás de acuerdo, el resultado es NO APTO.
- **H-01** (seguridad): rutas `jwt` abiertas sin token. Auth es de la Fase 3 según el plan aprobado, y la Fase 1 no lo promete.
- **H-05** (tests): arranque sin test de migración ni de fallo de tabla. El código cumple, el e2e lo ejercita, y la séptima lo clasificó igual.

**Condición de entrega:** la Fase 1 es un esqueleto para el compose local o un entorno interno. Por H-01 y H-03 no se expone a internet hasta T-25 (Auth) y T-38/T-47 (timeouts). Si se quiere exponer antes, hace falta `/cambio` con el guard de H-01 y el timeout de H-03.

Recomendado antes de seguir: corregir el detalle de trazabilidad de H-07. Además, sumar una tarea de tests que cierre H-04 a H-06, H-09 a H-12, H-18 y H-31.
