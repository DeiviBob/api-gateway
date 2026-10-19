# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-87, B-01 a B-30): HU-01 a HU-33, RN y RNF que aplican · Spec v1.7 · Última tarea incluida: T-87 (con B-29 y B-30)

Decimoquinta verificación. Lo nuevo desde la decimocuarta (`1aa61ab`) es C-07 (T-84, T-85, T-86), B-29, B-30, T-75, T-76, T-78, T-79, T-82 y T-87. La decimocuarta (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 304 tests de primer nivel pasan / 0 fallan (423 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 411 pasan / 0 fallan (558 con subtests). `TestCA_25_3` pasó (H-22) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS (10 reglas). Antes falló dos veces porque Docker Hub respondió 429 al bajar `prom/prometheus` |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 482 176 bytes (límite 20 MB), usuario 65532 |
| Vulnerabilidades | `govulncheck ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | `Lookup1000` 4,2 µs/op y `Lookup1000SharedPrefix` 79 µs/op, los dos con 0 allocs. `TestRNF_01` sin `-race`: 3 de 3 |

`make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó igual que en la decimocuarta, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`, sin red. La imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*`, manual §3 | ✅ | |
| CA-01.10 | `TestCA_01_10_*` | ✅ | Se cumple como está escrito. Ver la fila siguiente |
| Seguridad de CA-01.12 con texto entre dos `{…}` | Test temporal, manual §3 | ❌ | Hueco de spec: `/r/{a}.{b}` (`none`) le gana a `/r/{id}` (`jwt`) en cualquier `/r/x`, porque el `.` del medio cuenta para el desempate pero no se exige al coincidir. 40 de 40 GET anónimos a `/echo/m/42` dan 200 (H-68) |
| CA-01.12 | `TestCA_01_12_*` (routing y gateway), manual §3 | ✅ | H-57 cerrado: 40 × 401 a `/echo/r/42` y 40 × 200 a `/echo/r/42.pdf` |
| CA-01.13 | `TestCA_01_13_*`, manual §3 | ✅ | H-61 cerrado: 401 con y sin barra. Un patrón con `//` final se esquiva (H-72) |
| CA-02.1 | `weight_test.go`, `TestCA_02_1_PatternShape` | ✅ | Salvo las rutas que crea el discovery (H-70) |
| CA-02.2 a 02.5 | `TestCA_02_*` | ✅ | H-40 cerrado (T-82) |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Salvo H-68. Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | Salvo H-68 |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Trailers con `Content-Type` gRPC elegido por el cliente (H-77) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1, 14.3, 14.4, 14.6, 14.7 | `breaker_test.go` (gateway y resilience) | ✅ | |
| CA-14.2 | `TestCA_14_2_*`, test temporal | ❌ | Con body, el relevo de B-30 no tiene tope. Contra un upstream colgado, 50 de 50 POST legítimos llegan al upstream en semiabierto, en vez de 1 probe y 49 × 503. Con el auditor, 100 de 100 `AllowPending` (H-69) |
| CA-14.5 | `TestCA_14_5_*` | ✅ | H-66 b cerrado (408 con body guardado) |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | H-54 cerrado. `health_path: "//"` pasa la validación (H-72) |
| CA-16.1 a 16.8, 16.11 | `TestCA_16_*`, `register_limits_integration_test.go` | ✅ | |
| CA-16.9, CA-18.10, RN-27 | `conflict_test.go`, `conflict_integration_test.go`, manual §3 | ✅ | H-58 cerrado: `evil2` con `/echo/v1/orders` da 409 y la ruta sigue en 401. Sobrevive una mutación de `prefixKey` (H-73) |
| CA-16.10 | `TestCA_16_10_*`, mutación | ✅ | H-59 cerrado (B-29). Sacar el segundo `lockService` da rojo 3 de 3 aquí; el test igual depende de ganar una carrera (H-73) |
| CA-16.12, CA-16.13, RN-28 | `register_limits_integration_test.go`, manual §3 | ✅ | H-60 cerrado: `health_path` y `upstream_url` dan 403, cooldown 99 999 da 400. `initial_weight` y `pinned_fields` quedan fuera de RN-28 (H-75) |
| CA-16.4 | `TestCA_16_4_*` | ✅ | `public_prefix` con `//` se guarda y deja el servicio inalcanzable (H-72) |
| CA-17.1 a 17.8, 17.10, 17.11 | `discovery_test.go`, integración | ✅ | |
| CA-17.9 | Test temporal de integración del auditor, corrido otra vez | ❌ | Compara el patrón literal, no el de CA-02.1/CA-18.3. Con la manual `/svc/r/{id}` (`jwt`), el spec crea `/svc/r/{x}/` (`none`) sin WARN, y en routing se reparten 478/522 (H-70) |
| CA-18.1, 18.2 | `TestCA_18_*` | ✅ | H-02 y H-03 cerrados (T-79) |
| CA-18.3 a 18.9 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | Solo en POST y PATCH; el discovery no lo aplica (H-70) |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | H-22 cerrado: `TestCA_25_3` pasó en unitarios e integración. El p99 de 1 ms no se escala bajo `-race` (H-73) |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go`, manual §3 | ✅ | |
| CA-27.1 a 27.9 | `config_test.go` | ✅ | B-31 sigue abierto (DSN con `pool_max_conns`) |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go` | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | `gateway_db_pool_*` en `/metrics` (manual §3). Sin test del cableado de `WatchPool` (H-73) |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, benchmarks, depguard | ✅ | Con paths normales. Un path de 64 KB tarda 2,5 ms y uno de 1 MB, 40 ms con 1 000 rutas bajo el mismo prefijo (H-71). El CI no lo mide sin `-race` (H-74) |
| RNF-04 | T-87, manual de la duodécima | ✅ | Sigue el resto de H-64 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 44 ✅ · 3 ❌ · 2 ⚠️.
- Los ❌ son la seguridad de CA-01.12 con texto entre dos `{…}` (H-68), CA-14.2 con body (H-69) y CA-17.9 (H-70).
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` con secretos de prueba (`openssl rand -hex 32`) y `CORS_ORIGINS=https://app.example.com`. Rutas creadas con `ADMIN_TOKEN` en el servicio `echo`; 40 GET anónimos repartidos entre `:8080` y `:8081`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090 y 9092), `/healthz`, `GET :8080/echo/hello`, `/nope`, `:8081/echo/hello` | 200 ×3, 200 / 404 / 200 | ✅ |
| `/echo/r/{id}` (`jwt`) y `/echo/r/{id}.pdf` (`none`): `/echo/r/42` y `/echo/r/42.pdf` (CA-01.12) | 401 ×40 / 200 ×40 | ✅ |
| `/echo/t/{id}` (`none`) y `/echo/t/{id}/orders/` (`jwt`): con y sin barra (CA-01.13) | 401 ×40 en los dos | ✅ |
| `/echo/m/{id}` (`jwt`) y `/echo/m/{a}.{b}` (`none`): `/echo/m/42` y `/echo/m/secret` | 401 | ❌ 200 ×40 en los dos (H-68) |
| `/echo/x` (`jwt`) y `/echo/x//` (`none`): `/echo/x`, `/echo/x/`, `/echo/x/1` | 401 | ⚠️ 401 en `/echo/x`; 200 ×40 en `/echo/x/` y `/echo/x/1` (H-72) |
| Ruta `jwt` `/echo/v{n}/orders`; `register` de `evil2` con `public_prefix: /echo/v1/orders` y `REGISTER_TOKEN` (RN-27) | 409, y la ruta sigue en 401 | ✅ `route conflicts with service "echo"`, 401 ×10 |
| `register` de `echo` con `REGISTER_TOKEN`: otro `health_path`, `cb_cooldown_seconds: 99999`, otro `upstream_url` (CA-16.13, CA-16.4, CA-16.10) | 403 / 400 / 403 | ✅ |
| `register` de `echo` con `REGISTER_TOKEN` y los mismos valores con `/` final en URL y prefijo | 201 | ✅ |
| GET de 1 KB y 64 KB de path a `/echo/...` (13 rutas) | Responde | ✅ 404 en 1 ms y 6 ms. Con pocas rutas no se nota; lo de H-71 se midió con el benchmark |
| `/metrics` con el token readonly | `gateway_db_pool_*` (T-87) | ✅ `max_conns 12` |
| `docker compose stop gateway-2` | `gateway shutting down` con grace de 15 s | ✅ |

El half-open con un upstream colgado (H-69) no se probó en el compose: se reprodujo en proceso con `synctest` (`scratchpad/v15/probe_test.go`).

## 4. Revisión de código
- **General (`revisor`):** sin permiso para correr tests; corrí yo lo que pedía reproducción.
  - Alto: el relevo de B-30 deja entrar varios probes, porque `pending` es `!ended` y no distingue un cliente que gotea de un upstream que no conecta o no lee. Reproducido: 50 de 50 (H-69).
  - Medio: el discovery compara patrones literales en `sync.go` y `discovery.go` (H-70). Literal del medio en el desempate (H-68).
  - Bajo: `public_prefix` y `path_pattern` con `//` o segmentos `.`/`..`, y `health_path: "//"` (H-72). Datos guardados antes de T-76/T-87 dan 403 a `register` (H-76). `initial_weight` fuera de RN-28 (H-75). Descarga del spec antes del 403 en una carrera, `readGap` con reloj real, gRPC por mayúsculas (H-77, H-78).
- **Tests (`revisor-tests`):** no podía correr comandos; corrí yo dos de sus mutaciones con `-overlay` (`scratchpad/v15/m1`, `m2`).
  - Aplicar `TrimPatternSlash` al prefijo en `prefixKey` **sobrevive** a toda la suite de `catalog` y `admin` con integración: `/users` y `/users/{id}` de dos servicios dejarían de chocar (H-73).
  - Sacar el segundo `lockService` de B-29 da rojo 3 de 3 aquí, pero el test depende de que las dos transacciones lleguen juntas (H-73).
  - Además: H-68 sin test que lo acote, `TestCA_25_3` con 1 ms bajo `-race`, `lookupTimeout` comparado consigo mismo, `WatchPool` sin test de cableado, CA-01.13 en un solo orden, CA-16.13 sin el prefijo con `/`, CA-18.10 sin PATCH/DELETE a mitad de segmento, `freeAddr` en `touch_integration_test.go`, un comentario huérfano y `bigTableLast` que no es la última. Todo va en H-73.
- **Seguridad (`auditor-seguridad`):** reprodujo en proceso H-68 (`/r/42 -> none`), H-70 (con Postgres real), H-69 (100 de 100) y el `//` final. Yo volví a correr sus tests y probé H-68 y el `//` contra el compose.
  - Además: trailers que pasan si el cliente manda `Content-Type: application/grpc` (H-77); con un parámetro renombrado, el spec borra la ruta con `pinned_fields` y la recrea con su auth (H-75); el lookup de API key sigue antes del rate limit (H-64).
  - Sin hallazgos en RN-27, carreras de `register`, `Normalize`, secretos (historia incluida) ni dependencias.
- **Rendimiento (`auditor-rendimiento`):** no podía correr benchmarks; los corrí yo.
  - Alto: `Lookup` corta el path una vez por ruta, sin tope de largo ni `MaxHeaderBytes`. Medido: 1 KB → 107 µs, 64 KB → 2,5 ms y 1 MB → 40 ms con 1 000 rutas bajo `/api/`, 0 allocs (H-71).
  - Medio: el CI solo corre `-race` (presupuesto ×10) y ningún benchmark (H-74).
  - Bajo: `bufferPool.Put` mueve `buf` al heap (confirmado con `-gcflags=-m`), closure de `cb.pending`, `overlapping` ordena dentro del loop, `pool.Stat()` cuatro veces (H-78). Sospechas sin medir: Redis caído sin `singleflight` y mutex global de breakers (H-64, H-78).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `1aa61ab..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-68 | Crítico | Bypass de auth por texto entre dos `{…}`. CA-01.10 cuenta "más caracteres literales" para desempatar, pero "lo de en medio vale por cualquier texto" al coincidir. Por eso `/r/{a}.{b}` (`lits=1`) coincide con `/r/42` y le gana a `/r/{id}` (`lits=0`). `{name}.{ext}` es común en OpenAPI. Basta con que las dos rutas estén en el mismo servicio (admin o spec) | Manual §3 (200 ×40); `TestAudit_MiddleLiteral`; `route.go:43,77,88`; tres revisores | `/cambio` de CA-01.10: contar solo `lit` y `suf`, o exigir el texto del medio en orden. Test de seguridad como CA-01.12 con `{a}.{b}` |
| H-69 | Alto | El relevo de B-30 rompe CA-14.2. `pending()` es `!ended`, así que también vale mientras el transport espera el dial o no puede escribir a un upstream que no lee. Cada request con body releva al probe y pasa: contra un upstream caído, todos los POST llegan en semiabierto | Test temporal con `synctest` (50 de 50 al upstream, 502 ×50); `TestAudit_PendingChainUnbounded` (100 de 100); `transport.go:66,324`, `breaker.go:87` | B-xx: relevar solo si el transport espera al cliente (`waiting()`), y como máximo una vez por probe. Tests: upstream colgado con N POST → 1 al upstream y N-1 × 503 |
| H-70 | Alto | El discovery no usa el patrón de C-07. Una operación del spec con la misma forma que una ruta manual se crea igual, sin el WARN de CA-17.9, y reparte el tráfico con ella. Con el token `register`, `/svc/r/{x}/` (`none`) se suma a la manual `/svc/r/{id}` (`jwt`). El spec también puede traer dos operaciones de la misma forma con auth distinta | Test temporal de integración (`/svc/r/{x}/ openapi none 100`, `Warnings:[]`); reparto 478/522; `sync.go:37,64-66`, `discovery.go:147` | B-xx: en `syncDiscovered` y `discover`, comparar por `PatternShape` y método; usar la forma como clave de `existing` (conserva `pinned_fields`, H-75) |
| H-71 | Alto | `Lookup` cuesta O(rutas × largo del path) para cualquier cliente anónimo, antes de auth y rate limit. No hay tope de largo de path ni `MaxHeaderBytes` (default 1 MB) | Benchmark temporal (`scratchpad/v15/long_test.go`): 64 KB → 2,5 ms, 1 MB → 40 ms con 1 000 rutas bajo `/api/`; `table.go:39`, `route.go:65`, `shutdown.go:20` | `/cambio`: 414 por encima de, por ejemplo, 8 KB de path y `MaxHeaderBytes` fijo. O partir el path una sola vez por lookup |
| H-72 | Medio | Patrones y prefijos con `//` o segmentos `.`/`..`. `TrimPatternSlash` quita una sola `/`, así que `/x//` coincide con `/x/` y `/x/1` y le gana a `/x` (`jwt`). `public_prefix: "//"` o `"/api//"` deja el servicio inalcanzable. `health_path: "//"` pasa, aunque el GET no usa ese path | Manual §3 (200 ×40); `TestAudit_DoubleSlash`; `route.go:36`, `pattern.go:7-12`, `register.go:94,131` | En el mismo `/cambio` de H-68 o como B-xx: 400 en `path_pattern`, `public_prefix` y `health_path` con segmentos vacíos, `.` o `..` (también en el discovery) |
| H-73 | Medio | Huecos de test (el código cumple): sobrevive la mutación de `prefixKey`; el test de B-29 depende de una carrera; `TestCA_25_3` mide 1 ms bajo `-race`; `lookupTimeout` se compara consigo mismo; sin test del cableado de `WatchPool`; CA-01.13 en un solo orden; CA-16.13 sin prefijo con `/`; CA-18.10 sin PATCH ni DELETE a mitad de segmento; `freeAddr` y `time.After(30s)` en `touch_integration_test.go`; comentario huérfano de `cutBrace`; `bigTableLast` no es la última | Revisor de tests; mutaciones con `-overlay` (`scratchpad/v15/`) | Tarea de tests (como T-82): `{"/users", "/users/{id}", true}` en `TestRN_27_Nested`, B-29 determinista con `waitForLockWait`, y el resto |
| H-74 | Medio | El CI no vigila RNF-01: corre solo con `-race` (presupuesto ×10) y ningún benchmark, así que una regresión de 1 a 9 ms pasa en verde | `.github/workflows/ci.yml:41,43`, `race_test.go` | Paso de CI sin `-race` para `TestRNF_01` y `BenchmarkLookup*` con umbral |
| H-75 | Medio | Huecos de RN-28: (a) con el token `register`, el canary v2 puede subir `initial_weight` para las rutas nuevas; (b) si el spec renombra un parámetro (`/r/{id}` → `/r/{x}`), se borra la ruta descubierta con `auth_type` fijado por el admin y se recrea con el `x-gateway-auth` del spec | Revisor (B-3) y auditor (B3), por lectura; `register.go:153`, `sync.go:85-86` | (b) se cierra con la clave por forma de H-70; (a) por `/cambio` de RN-28 o riesgo aceptado |
| H-76 | Bajo | Datos guardados antes de T-76/T-87 (`upstream_url` con `/` final, `public_prefix = '/'`) hacen que todo re-registro con el token `register` dé 403 | Revisor; `register.go:76,94,314-321` | Migración goose que normalice, o normalizar lo guardado antes de comparar |
| H-77 | Bajo | (a) Los trailers de request pasan si el cliente manda `Content-Type: application/grpc`, también por HTTP/1.1 y en rutas que no son gRPC, y los filtros no los ven; (b) la detección distingue mayúsculas; (c) en una carrera de alta se descarga el spec de una URL que después da 403 | Auditor y revisor; `proxy.go:60`, `register.go:180-185` | Exigir HTTP/2 y quedarse con `grpc-*`; comparar en minúsculas; (c) riesgo aceptado |
| H-78 | Bajo | Rendimiento y estilo: `bufferPool.Put` hace 1 alloc (`moved to heap: buf`); closure de `cb.pending` por request; `overlapping` ordena `own` dentro del loop; `pool.Stat()` cuatro veces por scrape; `readGap` usa `time.Now` y no el reloj inyectable. Sospecha sin medir: mutex global de los breakers | Auditor de rendimiento; `-gcflags=-m`; `proxy.go:43`, `transport.go:66,311,338`, `conflict.go:74`, `metrics.go:117-130` | Tarea de pulido |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-57, H-61 | — | Cerrados por T-84 (CA-01.12 y CA-01.13 contra el compose). Lo que queda pasa a H-68 y H-72 |
| H-58 | — | Cerrado por T-85 (409 contra el compose). Hueco de test en H-73 |
| H-59 | — | Cerrado por B-29. Fragilidad del test en H-73 |
| H-60 | — | Cerrado por T-86 (403 y 400 contra el compose). Lo que queda pasa a H-75 |
| H-62 | — | Cerrado por B-30, que abre H-69 |
| H-63, H-40, H-53, H-22 | — | Cerrados por T-82, salvo el test de `NewWithConfig`, que espera a B-31. Lo nuevo va en H-73 |
| H-65, H-66, H-54, H-55 | — | Cerrados por T-87 |
| H-64 | Medio | Parcial: timeout de 1 s, `ids` ordenados y métricas del pool hechos. Sigue el lookup antes del rate limit, sin `singleflight` con Redis caído (necesita `/cambio`) |
| H-67 | — | Cerrado: la condición de entrega se actualizó en `04-tareas.md` |
| H-02, H-03, H-17 (T-79), H-04 (T-75), H-28 (T-76), H-30 (T-78) | — | Cerrados |
| B-31 | Medio | Sigue abierto: un `POSTGRES_DSN` con `pool_max_conns` hace fallar el arranque |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38 y H-46 esperan la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 3 ❌, 1 Crítico y 3 Altos abiertos.
- **Lo que se cerró:** C-07 (H-57, H-58, H-60, H-61), B-29 (H-59), B-30 (H-62), T-82 (H-22, H-40, H-53, H-63), T-87 (H-54, H-55, H-65, H-66) y T-75 a T-79. Lo comprobé con tests y contra el compose.
- **Crítico, nuevo:** H-68. Es la misma clase de bypass que H-57, ahora con el texto entre dos `{…}`. El código cumple CA-01.10; el agujero está en la spec. Necesita `/cambio`.
- **Altos, nuevos:**
  - H-69: el relevo de B-30 deja pasar todos los POST contra un upstream caído (CA-14.2).
  - H-70: el discovery no aplica el patrón de C-07 (CA-17.9).
  - H-71: un path largo multiplica el costo del lookup por la cantidad de rutas.

**Propuesta para volver a APTO:**

| ID | Hallazgo | Severidad |
|---|---|---|
| T-88 | H-68 y H-72, después de un `/cambio` de CA-01.10 y S-36 | Crítico |
| B-32 | H-69 | Alto (❌ de CA-14.2) |
| B-33 | H-70 y H-75 b | Alto (❌ de CA-17.9) |
| T-89 | H-71, después de un `/cambio` (414 y `MaxHeaderBytes`) | Alto |

H-73 y H-74 irían a una tarea de tests y CI (T-90); H-76 a H-78, a una de pulido (T-91). H-75 a y el resto de H-64 necesitan decisión o `/cambio`.

**Condiciones de entrega:**
- Se levantan las condiciones de la decimocuarta (H-57, H-61 y H-58): T-84 y T-85 quedaron confirmadas contra el compose.
- Se suma: no declarar, bajo el mismo prefijo estático, una ruta con `{…}` que tenga texto entre dos llaves (`{a}.{b}`) o un `path_pattern` con `//`, junto a otra con distinto `auth_type`, `auth_scopes` o `rate_limit_rpm`. Rige hasta T-88 (H-68, H-72).
- Se suma: no exponer a internet servicios con muchas rutas bajo un mismo prefijo sin un tope de largo de request delante, como el proxy o el balanceador. Rige hasta T-89 (H-71).
