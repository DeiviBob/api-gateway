# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-89, B-01 a B-32): HU-01 a HU-33, RN y RNF que aplican · Spec v1.8 · Última tarea incluida: T-88 (con B-31 y B-32)

Decimosexta verificación. Lo nuevo desde la decimoquinta (`5f5a023`) es C-08 (T-88, T-89), B-32 y B-31. La decimoquinta (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 311 tests de primer nivel pasan / 0 fallan (430 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 423 pasan / 0 fallan (570 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 494 464 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck ./...` (auditor de seguridad) | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` (auditor de rendimiento, `-count 3`) | `Lookup1000` de 2,1 a 3,7 µs, `Lookup1000SharedPrefix` de 39 a 56 µs y path de 8 KiB de 190 a 270 µs, todos con 0 allocs. Sin regresión contra `5f5a023`. `TestRNF_01` pasa con y sin `-race` |

`make build` sigue fallando en el sandbox en `go mod download` (H-47: el contenedor de build no confía en el CA del proxy). Se construyó como en la decimoquinta, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`. La imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go`, propiedad por fuerza bruta del revisor, manual §3 | ✅ | H-68 cerrado: `/echo/r/{a}.{b}` (`none`) da 409 junto a `/echo/r/{id}` (`jwt`), por POST y por PATCH. En unos 160 000 pares de patrones, toda ruta que gana un path compartido está contenida en la otra (`scratchpad/v16/rev/zz_rn29_test.go`). Huecos de diseño: HEAD y override de método (H-81) y rutas que quedan inalcanzables (H-82) |
| CA-01.13 | `TestCA_01_13_*`, manual §3 | ✅ | H-72 cerrado: `/echo/x//` da 400 |
| CA-02.1 | `weight_test.go`, `TestCA_02_1_PatternShape`, discovery | ✅ | H-70 cerrado |
| CA-02.2 a 02.5 | `TestCA_02_*` | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4 | `TestCA_07_4_LongPathIs414`, manual §3 | ✅ | 8 192 bytes → 404 y 8 193 → 414, con `requests_total{status="414"}`. Casos borde en H-85 (preflight CORS, `EscapedPath`, logs) |
| CA-07.5 | `TestCA_07_5_LargeHeadersAre431`, manual §3 | ✅ | Header de 60 KiB → 200 y de 70 KiB → 431 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | Clave por IPv6 completa (H-86) |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1, 14.3 a 14.7 | `breaker_test.go` (gateway y resilience) | ✅ | |
| CA-14.2 | `TestCA_14_2_*`, tests temporales del revisor | ❌ | B-32 cierra H-69 tal como estaba planteado, pero el relevo sigue abierto por otro lado: un POST que gotea toma el probe, un GET lo releva y su cliente se va (`Abandoned`), y eso libera el lugar aunque el POST sigue en vuelo. 20 de 20 POST quedan en el upstream a la vez en semiabierto (`zz_chain_gw_test.go`), y 50 de 50 en `resilience` (H-79) |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | |
| CA-16.1 a 16.3, 16.5 a 16.8, 16.11 | `TestCA_16_*`, `register_limits_integration_test.go` | ✅ | |
| CA-16.4 | `TestCA_16_4_*` | ✅ | `}` sola sin caso de test (H-84) |
| CA-16.9, CA-18.10, RN-27 | `conflict_test.go`, `conflict_integration_test.go` | ✅ | Sigue la mutación de `prefixKey` (H-73) |
| CA-16.10, CA-16.12, CA-16.13, RN-28 | `TestCA_16_*`, `register_limits_integration_test.go` | ✅ | Siguen H-73 y H-75 a |
| CA-16.14 | `TestCA_16_14_*`, manual §3 | ✅ | `amb` con `/r/{id}` (`jwt`) y `/r/{a}.{b}` (`none`) da 409 con `REGISTER_TOKEN` y con `ADMIN_TOKEN`, y no crea nada |
| CA-17.1 a 17.6, 17.8 | `discovery_test.go`, integración | ✅ | |
| CA-17.7 | `TestCA_17_7_RenamedPlaceholderKeepsTheRoute` | ✅ | Con duplicados de la misma forma guardados antes de C-08, el re-registro da 500 según el orden de los UUID (H-80) |
| CA-17.9 | `TestCA_17_9_*`, manual §3 | ✅ | H-70 cerrado: `evil` con `/echo/r/{x}` (`none`) da 409 contra `/echo/r/{id}` (`jwt`) |
| CA-18.1 a 18.9 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | `//` y `..` dan 400 (manual §3) |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*`, manual §3 | ✅ | B-31 cerrado: `gateway-2` arranca con `pool_max_conns=7` en el DSN |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go` | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, benchmarks, depguard | ✅ | H-71 cerrado. El CI sigue sin medirlo sin `-race` (H-74) |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 45 ✅ · 1 ❌ · 2 ⚠️.
- El ❌ es CA-14.2 (H-79).
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` con secretos de prueba (`openssl rand -hex 32`) y `CORS_ORIGINS=https://app.example.com`. `gateway-2` arrancó con `&pool_max_conns=7` en `POSTGRES_DSN` (override temporal). Rutas creadas con `ADMIN_TOKEN` en el servicio `echo`, 20 GET anónimos repartidos entre `:8080` y `:8081`. Specs de prueba servidos desde el host (`host.docker.internal`). Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090 y 9092), `GET :8080/echo/hello` y `:8081/echo/hello` | 200 ×4 | ✅ |
| `gateway-2` con `pool_max_conns=7` en el DSN (B-31) | Arranca | ✅ healthy. El pool queda en 12 porque es fijo (H-86) |
| `/echo/r/{id}` (`jwt`, GET); después `/echo/r/{a}.{b}` (`none`, GET) (CA-18.11) | 409 | ✅ `route is ambiguous with "/echo/r/{id}" of service "echo"` |
| `/echo/r/{id}.pdf` (`none`); GET a `/echo/r/42`, `/echo/r/a.b` y `/echo/r/42.pdf` | 201; 401 / 401 / 200 | ✅ 401 ×20, 401 ×20, 200 ×20 |
| `path_pattern` `/echo/x//` y `/echo/x/../y` (CA-18.2) | 400 | ✅ `invalid path_pattern` |
| `/echo/r/{a}-{b}` (`none`, POST): se acepta por no tener métodos en común. Después, `POST /echo/r/1-2` | 201; la ruta responde | ⚠️ 201 y después 404: gana `/echo/r/{id}`, que no acepta POST (H-82) |
| PATCH de `/echo/r/{a}-{b}` a `["GET","POST"]` | 409 | ✅ |
| `/echo/r/{id}` (`none`, `HEAD`) junto a la de `jwt` (GET); `HEAD /echo/r/42` sin token | Según RN-29: 201 y 200 | ⚠️ 201 y 200. El `echo` (`net/http`) corre el handler de GET sin auth (H-81) |
| Path de 8 192 y de 8 193 bytes; 8 211 bytes de `./` que normalizan a `/echo/hello` (CA-07.4) | 404 / 414 / 414 | ✅ y `gateway_requests_total{status="414"} 2` |
| Header de 60 KiB y de 70 KiB (CA-07.5) | 200 / 431 | ✅ |
| `register` de `amb` (prefijo `/amb`) con un spec que trae `/r/{id}` (`jwt`) y `/r/{a}.{b}` (`none`), con `REGISTER_TOKEN` y con `ADMIN_TOKEN` (CA-16.14) | 409 y no se crea nada | ✅ 409 los dos y 0 rutas de `amb` |
| `register` de `evil` sin prefijo y con un spec que trae `/echo/r/{x}` (`none`), con `ADMIN_TOKEN` | 409 | ✅ `route is ambiguous with "/echo/r/{id}" of service "echo"` |

El semiabierto con un POST que gotea y un GET abandonado (H-79) no se probó en el compose; lo reproduje en proceso con `synctest`. El re-registro con duplicados de antes de C-08 (H-80) lo reproduje con el test de integración del revisor.

## 4. Revisión de código
- **General (`revisor`):** corrió tests temporales con `-overlay` (`scratchpad/v16/rev/`). Volví a correr los dos que reproducen bugs.
  - Alto: en semiabierto, un relevo seguido de un `Abandoned` libera el lugar de un probe que sigue en vuelo. Repetido, deja pasar probes sin tope. Reproducido: 20 de 20 en `gateway` y 50 de 50 en `resilience` (H-79).
  - Medio: el re-registro da 500 por `UNIQUE` con duplicados de la misma forma de antes de C-08. El `DELETE` de `gone` va al final del batch. Pasa con el UUID `ffff…` y no con `0000…` (H-80).
  - Bajo: `auth_scopes` con repetidos dan un 409 falso, el preflight CORS responde antes del 414, el path completo va a logs y spans y `cleanSegments` sobra en `validHealthPath` (H-85, H-86).
  - Sin hallazgos en la lógica de RN-29, que comprobó contra el routing por fuerza bruta (`bad=0`).
- **Tests (`revisor-tests`):** no podía correr comandos. Confirmé su H2 con un test temporal (`scratchpad/v16/rev/h2_test.go`) y contra el compose (H-82).
  - Sin test: RN-29 con servicios inactivos, scopes como conjunto, concurrencia (S-35), rutas de antes de C-08 (`break` → `continue` sobreviviría), duplicados del discovery, `path_pattern` fijado en `updateDiscovered` y PATCH en CA-18.2.
  - Además: CA-07.4 no fija el orden (antes de normalizar, sin buscar ruta, ni la métrica), CA-07.5 usa una ventana de 60 a 80 KiB, la `}` sola de CA-16.4 no tiene caso y hay un comentario incorrecto en el test de mayúsculas. Todo va en H-84.
  - RNF-01 sigue con presupuesto ×10 en el CI (H-74).
- **Seguridad (`auditor-seguridad`):** no podía correr comandos; reproduje yo el caso HEAD en el compose.
  - No encontró ningún bypass de RN-29 entre `{…}` a mitad de segmento, sufijos, `/` final, renombres, discovery o canary.
  - Medio: la auth por método no ve que HEAD ejecuta el handler de GET, ni los overrides de método (`X-HTTP-Method-Override`, `_method`) (H-81).
  - Bajo/Medio: rate limit por IPv6 completa; un cliente con un /64 no llega nunca al tope (H-86).
  - Bajo: el probe retenido por un cliente lento deja los POST en 503 hasta el `ReadTimeout`; los 409 le muestran al token `register` nombres y patrones de otros servicios (H-86); claves de API inventadas consultan la base antes del rate limit (H-64).
  - Sin hallazgos en secretos (historia incluida), dependencias ni B-31.
- **Rendimiento (`auditor-rendimiento`):** benchmarks temporales en `scratchpad/v16/bench/`.
  - `checkAmbiguity` es O(rutas del servicio × rutas totales) con el lock de `config_state`. Con 1 000 rutas, de 14 a 23 ms por escritura; con 10 000 rutas, de 0,3 a 0,5 s; con 50 000, de 1,9 a 3 s. D-24 dice "1 000 × 1 000 como máximo", pero el catálogo total no tiene tope (H-83).
  - `syncDiscovered` es cuadrático: con 1 000 operaciones y 1 000 manuales, 358 ms y 72 MB dentro de la transacción (H-83).
  - `Normalize` con 8 KiB de `%22` cuesta 411 µs y 2 750 allocs (H-85).
  - Sin regresión en el lookup; B-32 no cuesta nada.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `5f5a023..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-79 | Alto | CA-14.2: en semiabierto pasan probes sin tope. Un POST que gotea toma el probe y un GET lo releva (B-30/B-32). Si el cliente del GET se va, `Abandoned` hace `probing = false` y libera el lugar, aunque el POST sigue en el upstream. Repetido, cualquier cliente anónimo mete N POST en un servicio que se está recuperando | `zz_chain_gw_test.go` (20 POST en vuelo a la vez); `zz_chain_test.go` (50); `breaker.go:88-97,108-111` | B-xx: contar los grants en vuelo en semiabierto (sube con cada grant y baja en `report` con cualquier outcome). Como máximo uno, o dos durante un relevo. `Abandoned` libera solo su propio lugar. Test con esta secuencia |
| H-80 | Medio | Re-registro con 500 por `UNIQUE (service_id, path_pattern, allowed_methods)` cuando hay dos rutas descubiertas de la misma forma guardadas antes de C-08. La que queda depende del orden de los UUID, y `weight` y `pinned_fields` se pierden al azar | `zz_legacy_integration_test.go`: `SQLSTATE 23505` con el id `ffff…` y `nil` con `0000…`; `sync.go:67-101` | B-xx: encolar el `DELETE` de `gone` antes de los `UPDATE`/`INSERT`, y conservar la de patrón idéntico al del spec o la más vieja. Test |
| H-81 | Alto | La auth por método de RN-29 no ve que HEAD corre el handler de GET en `net/http`, Express o Spring, ni los overrides de método. `/r/{id}` `none` `[HEAD]` junto a `jwt` `[GET]` se acepta, y un HEAD anónimo ejecuta el GET. Igual con `none` `[POST]` frente a `jwt` `[DELETE]` y `X-HTTP-Method-Override` o `_method`. También puede venir del spec de un servicio | Manual §3 (201 y HEAD → 200 sin token); `conflict.go:183`, `weight.go:55`; auditor | `/cambio` en la v1.0 (decisión del usuario): en RN-29, HEAD comparte método con GET; borrar los headers de override en el proxy; documentar `_method` como riesgo |
| H-82 | Medio | RN-29 acepta rutas ambiguas sin métodos en común, pero CA-01.11 elige el patrón antes del método, así que una de ellas queda inalcanzable. Por ejemplo, `/r/{a}-{b}` `none` `[POST]` junto a `/r/{id}` `jwt` `[GET]`: `POST /r/1-2` → 404. Falla cerrado (no es un bypass), pero el admin recibe 201 por una ruta que no anda | Manual §3; `scratchpad/v16/rev/h2_test.go` (POST → `false`); revisor de tests | `/cambio`: 409 también sin métodos en común si una de las dos queda tapada, o que el lookup siga al siguiente patrón con otro método solo entre rutas ambiguas |
| H-83 | Medio | Costo de las escrituras con el lock global tomado. `checkAmbiguity` compara todas las rutas del servicio contra todas, y en POST/PATCH también; `syncDiscovered` es cuadrático y llama a `PatternShape` por par. Con la escala de RNF-01 (1 000 rutas) son de 14 a 23 ms, pero el catálogo total no tiene tope, y con 10 000 o 50 000 rutas cada escritura retiene `config_state` de 0,3 a 3 s (RNF-02). D-24 subestima el costo | Benchmarks del auditor (`scratchpad/v16/bench/`); `conflict.go:153-178`, `sync.go:84-86` | Agrupar por el primer segmento literal y precalcular las formas; corregir D-24. Medir con un benchmark de integración con 10 000 rutas |
| H-84 | Medio | Huecos de test de C-08 (el código cumple, salvo H-79 y H-80): RN-29 con servicios inactivos, scopes como conjunto, concurrencia (S-35), rutas de antes de C-08, PATCH de `path_pattern`/`allowed_methods`/scopes, duplicados del discovery, `path_pattern` fijado en `updateDiscovered`, orden de CA-07.4 (`./` largo → 414, `%2F` largo → 414 y la métrica), CA-07.5 con la línea de request y `MaxHeaderBytes` leído directo, `}` en CA-16.4, relevo seguido de `Abandoned` en el breaker y el comentario de mayúsculas | Revisor de tests (mutaciones por lectura) y revisor general | Tarea de tests (T-90, junto con H-73 y H-74) |
| H-85 | Bajo | Bordes del 414: (a) el largo se mide sobre `EscapedPath()` cuando `RawPath` está vacío, así que 3 001 `"` crudos (9 001 escapados) dan 414; (b) el preflight CORS responde antes del 414; (c) logs y spans guardan el path completo, hasta unos 64 KiB, también en los 414; (d) `Normalize` con 8 KiB de `%22` cuesta 411 µs y 2 750 allocs (`Fprintf` por byte, sin `Grow`) | Auditor de rendimiento y revisor; `routematch.go:28`, `server.go:69-71`, `logging.go:46,63`, `normalize.go:30-47` | Medir sobre `RequestURI` sin la query; el chequeo antes de `cors` y `logging`, o truncar el path a 1 KiB en logs y spans; hex a mano en `Normalize` |
| H-86 | Bajo | Varios: (a) `auth_scopes` con repetidos (`["a","a"]` contra `["a"]`) dan un 409 falso; (b) `cleanSegments` sobra en `validHealthPath`; (c) un `pool_max_conns` en el DSN se acepta pero el pool queda en 12 sin aviso; (d) los 409 le muestran al token `register` nombres y patrones de otros servicios; (e) el rate limit usa la IPv6 completa, así que un /64 nunca llega al tope; (f) un cliente lento con el probe deja los POST en 503 hasta el `ReadTimeout` | Revisor, auditor de seguridad, manual §3 | (a) `slices.Compact`; (b) sacarlo; (c) WARN o anotarlo en `.env.example`; (d) 409 sin detalle para `register`; (e) `/cambio`: clave por /64; (f) se ve con H-79 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-68, H-72 | — | Cerrados por T-88 (409 y 400 contra el compose) |
| H-69 | — | Cerrado por B-32 tal como estaba planteado; queda H-79 |
| H-70, H-75 b | — | Cerrados por T-88 (409 contra el compose y `TestCA_17_7_Renamed…`). Lo que queda con datos viejos pasa a H-80 |
| H-71 | — | Cerrado por T-89 (414, 431 y benchmark de 8 KiB) |
| B-31 | — | Cerrado (`gateway-2` arranca con `pool_max_conns`) |
| H-73, H-74 | Medio | Siguen. T-90 no se creó |
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen. T-91 no se creó |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38 y H-46 esperan la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 1 ❌ y 2 Altos abiertos (H-79 y H-81; el usuario subió H-81 a Alto).
- **Lo que se cerró:**
  - C-08: T-88 cierra H-68, H-70 y H-72, y T-89 cierra H-71.
  - B-31 y B-32 (H-69 tal como estaba planteado).
  - Lo comprobé con tests, contra el compose y con la prueba por fuerza bruta del revisor, que no encontró ningún par de rutas que esquive RN-29.
- **Altos, nuevos:**
  - H-79: el semiabierto todavía deja pasar probes sin tope si se encadenan un relevo y un `Abandoned`. Es la tercera vuelta sobre el relevo del probe (B-30, B-32): conviene que el arreglo cuente los probes en vuelo en vez de sumar otra condición.
  - H-81: la auth por método no ve HEAD ni los overrides de método. Necesita `/cambio` de RN-29.
- **Medios, nuevos:** H-80 (500 con datos de antes de C-08), H-82 (rutas inalcanzables), H-83 (costo de las escrituras con catálogos grandes) y H-84 (tests).

**Plan acordado con el usuario:**

| ID | Hallazgo | Severidad | Versión |
|---|---|---|---|
| B-33 | H-79 | Alto (❌ de CA-14.2) | v1.0 |
| B-34 | H-80 | Medio | v1.0 |
| `/cambio` de RN-29 (métodos) | H-81 | Alto | v1.0 |
| — | H-82, H-83, H-84, H-85, H-86 | Medio/Bajo | v1.1 |

B-33 y B-34 quedaron en `docs/04-tareas.md`. La tarea de H-81 la crea el `/cambio`. Para volver a APTO: B-33 hecha y el `/cambio` de H-81 implementado; B-34 entra en la v1.0 por decisión del usuario. H-73 a H-78 siguen como estaban.

**Condiciones de entrega:**
- Se levantan las de la decimoquinta (H-68, H-72 y H-71): T-88 y T-89 quedaron confirmadas contra el compose.
- Se suma: no declarar en un mismo patrón una ruta `HEAD` con distinta auth que la `GET`, ni rutas por método con distinta auth delante de upstreams que aceptan override de método. Rige hasta el `/cambio` de H-81.
