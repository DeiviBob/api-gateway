# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-90, B-01 a B-33): HU-01 a HU-33, RN y RNF que aplican · Spec v1.9 · Última tarea incluida: T-90 (con B-33)

Decimoséptima verificación. Lo nuevo desde la decimosexta (`9cb2302`) es B-33 (H-79) y T-90 (C-09, H-81). B-34 (H-80) sigue pendiente. La decimosexta (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 314 tests de primer nivel pasan / 0 fallan (433 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 428 pasan / 0 fallan (575 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS (después de reintentar: Docker Hub respondió 429 a la descarga de `prom/prometheus`) |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 494 464 bytes (límite 20 MB) |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem -count 3 ./internal/routing` | `Lookup1000` de 3,6 a 4,0 µs, `SharedPrefix` de 66 a 88 µs y path de 8 KiB de 298 a 325 µs, todos con 0 allocs. Algo más alto que en la decimosexta, pero `internal/routing` es idéntico a `9cb2302`: es variación de la máquina. `TestRNF_01` pasa |

`make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó como en la decimosexta, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`; la imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*` (con `TestRN_29_HeadCountsAsGet`), `ambiguity_integration_test.go`, manual §3 | ✅ | H-81 cerrado en la auth: `/echo/r/{id}` `none` `[HEAD]` y `/echo/r/{a}.{b}` `none` `[HEAD,OPTIONS]` junto a `jwt` `[GET]` dan 409. Los pares guardados antes de C-09 siguen activos hasta la próxima escritura (H-94) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4, CA-07.5 | `TestCA_07_4_*`, `TestCA_07_5_*` | ✅ | Siguen H-84 y H-85 |
| CA-07.6 | `TestCA_07_6_*`, test temporal, manual §3 | ❌ | Los headers (con `_` y en minúsculas) y `_method` en la query de `POST` dan 400. Pero un `post` en minúsculas con `?_method=DELETE` pasa: la ruta `[POST]` lo acepta (`EqualFold`) y el `echo` recibe `method: post` y `_method=DELETE` (H-88) |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1, 14.3 a 14.7 | `breaker_test.go` (gateway y resilience) | ✅ | |
| CA-14.2 | `TestCA_14_2_*`, tests temporales | ✅ | H-79 cerrado: como mucho un probe en vuelo. Pero un cliente que reenvía un POST lento apenas termina el anterior retiene el semiabierto sin fin (H-87) |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | |
| CA-16.1 a 16.13 | `TestCA_16_*`, `register_limits_integration_test.go`, `conflict_*` | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-16.14 | `TestCA_16_14_*` | ✅ | `head` `none` con `get` `jwt` en el spec → 409. Con la `GET` manual y el `head` en el spec da 201 con WARN y no crea la ruta (H-94) |
| CA-17.1 a 17.8 | `discovery_test.go`, `sync_integration_test.go` | ✅ | CA-17.7 sigue con H-80 (B-34 pendiente) |
| CA-17.9 | test de integración temporal | ❌ | Regresión de T-90: `syncDiscovered` usa `shareMethod`, que ahora pliega HEAD a GET. Con una ruta manual `[HEAD]` `jwt` y un spec con `get` `jwt`, el re-registro omite la GET con WARN; en `9cb2302` la creaba. HEAD y GET no tienen "método en común" según CA-17.9 (H-90) |
| CA-18.1 a 18.10 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go` | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, benchmarks, depguard | ✅ | `methodOverride` suma 190 ns por request típica (H-91). Sigue H-74 |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 43 ✅ · 2 ❌ · 2 ⚠️.
- Los ❌ son CA-07.6 (H-88) y CA-17.9 (H-90).
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` con secretos de prueba (`openssl rand -hex 32`) y `CORS_ORIGINS=https://app.example.com`. Rutas creadas con `ADMIN_TOKEN` en el servicio `echo`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090 y 9092), `GET :8080/echo/hello` y `:8081/echo/hello` | 200 ×4 | ✅ |
| `/echo/r/{id}` (`jwt`, GET); después `/echo/r/{id}` (`none`, HEAD) (CA-18.11) | 201; 409 | ✅ `route is ambiguous with "/echo/r/{id}" of service "echo"` |
| `/echo/r/{a}.{b}` (`none`, `[HEAD,OPTIONS]`) | 409 | ✅ |
| `HEAD /echo/r/42` sin token | No llega al handler de GET | ✅ 404 (no hay ruta HEAD) |
| `/echo/m/{id}` `jwt` `[DELETE]` y `none` `[POST]`; `POST /echo/m/1` con `X-HTTP-Method-Override: DELETE`, con `X_HTTP_Method_Override`, con `?_method=DELETE` y con `?%5Fmethod=DELETE` (CA-07.6) | 400 ×4 | ✅ `method override not allowed` |
| `GET /echo/hello?_method=DELETE`; `POST /echo/m/1` sin override | 200; 200 | ✅ |
| `post /echo/m/1?_method=DELETE` (método en minúsculas) | 400 | ❌ 200; el `echo` recibe `method: post`, `query: _method=DELETE` (H-88) |
| `POST /echo/m/1?.method=DELETE` y `?+_method=DELETE` | Según la spec, pasan (nombre exacto) | ⚠️ 200; PHP los lee como `$_GET['_method']` (H-89) |
| `DELETE /echo/m/1` sin token | 401 | ✅ |

El semiabierto retenido por POST lentos (H-87) y la regresión del discovery (H-90) no se probaron en el compose: los reproduje en proceso (`scratchpad/v17/rev/chain_test.go`, con `synctest`) y con un test de integración (`scratchpad/v17/rev/sync_integration_test.go`), este último también contra `9cb2302` para confirmar la regresión.

## 4. Revisión de código
Ningún revisor pudo ejecutar comandos; confirmé yo cada hallazgo con tests temporales vía `-overlay` (`scratchpad/v17/`), con el compose o con benchmarks.
- **General (`revisor`):**
  - B-33 cumple con H-79: cuenta los probes en vuelo, con tope 1, y un permiso de otra generación no descuenta.
  - Medio: `post` en minúsculas saltea CA-07.6 (`routematch.go:74` compara exacto y `weight.go:55` usa `EqualFold`). Confirmado (H-88).
  - Medio: nombres que PHP convierte en `_method` (`.method`, `+_method`, `[method`). Es un hueco de la spec (H-89).
  - Medio: `headAsGet` también cambia el discovery (`sync.go:85`). Confirmado como regresión (H-90).
  - Medio: un cliente anónimo retiene el semiabierto sin límite encadenando POST lentos. Confirmado: 300 de 300 GET en 503 durante 5 minutos (H-87).
  - Bajo: los pares HEAD/GET de antes de C-09 siguen activos (H-94).
- **Tests (`revisor-tests`):**
  - Lo central de B-33 y T-90 da rojo con las mutaciones relevantes.
  - Huecos: la parte PATCH de `TestCA_18_11_HeadCountsAsGet` no prueba HEAD = GET por sí sola (confirmado por mutación: solo da rojo en cascada); ningún test fija que un probe que gotea y termina en 408 libere su lugar; `TestCA_14_2_AbandonedRequestDoesNotFreeAProbeStillInFlight` ya no ejercita el `Abandoned`; la métrica de CA-07.6 se comprueba floja; faltan `OPTIONS` en `TestRN_29_HeadCountsAsGet`, rutas manuales en `TestCA_16_14_*`, HEAD = GET entre servicios y el cuerpo del 503. Todo va en H-93.
  - Sin test: `done` doble y pánico entre `Allow` y `done` (H-92).
- **Seguridad (`auditor-seguridad`):** probó la parte PHP con `php -S` y una réplica de `Request::getMethod` de Symfony (`raw=POST effective=DELETE`).
  - Medio: H-88 y H-89, iguales a los del revisor.
  - Bajo: pares HEAD/GET de antes de C-09 (H-94); `X-Original-URL` y `X-Rewrite-URL` no se tratan (H-94); el probe retenido (lo subí a H-87 con la reproducción).
  - Sin hallazgos en los headers de override, en HEAD como GET para escrituras nuevas, en secretos ni en dependencias (`govulncheck`: ninguna).
- **Rendimiento (`auditor-rendimiento`):** no pudo correr benchmarks; los corrí yo con su código.
  - `methodOverride`: 190 ns y 0 allocs en una request típica; un POST anónimo con 64 KiB de query (`%41&` ×16 000) cuesta 1,4 ms y 16 000 allocs. `withoutParam` tiene el mismo patrón en rutas con API key (H-91).
  - Mutex único de `Breakers`: de 160 ns/op con 1 CPU a 285 ns/op con 4, en paralelo. Hay contención, pero chica; ya era así antes (H-91).
  - Sin regresión en el lookup (`internal/routing` no cambió). El probe retenido, igual que H-87.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `9cb2302..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-87 | Alto | Desde B-33, el probe del semiabierto lo retiene quien lo toma hasta que termina. Un cliente anónimo que manda un POST con body que no llega, y lo repite apenas recibe el 408, deja el servicio entero (todas sus rutas, GET incluidos) en 503 mientras quiera: el probe termina `Abandoned`, el circuito no cierra y el siguiente POST vuelve a tomarlo. Alcanza con unas 12 requests por minuto, por debajo del rate limit. H-86 f lo subestimaba ("hasta el `ReadTimeout`") | `scratchpad/v17/rev/chain_test.go`: 300 de 300 GET en 503 durante 5 minutos simulados, 60 POST con 408; `breaker.go:81-88`, `transport.go:63-82` | B-xx: en semiabierto, dar el probe solo a requests sin body o con el body ya leído (≤ 1 MB, el buffer de reintentos de D-23); las demás reciben 503 sin tomar el lugar. Test con esta secuencia |
| H-88 | Medio | CA-07.6: el chequeo de `_method` compara `r.Method != "POST"` exacto, pero la ruta acepta el método con `EqualFold` y el proxy lo reenvía tal cual. `post /x?_method=DELETE` pasa por una ruta `none` `[POST]`; Symfony/Laravel hacen `strtoupper` y ejecutan un DELETE sin token si el servidor acepta métodos en minúsculas (Apache, FrankenPHP; nginx y Node los rechazan) | Manual §3 (`method: post`, `_method=DELETE`); `scratchpad/v17/rev/gw_test.go`; `routematch.go:74`, `weight.go:55` | B-xx: `strings.EqualFold` en la línea 74, o 400 a todo método que no esté en mayúsculas (necesita `/cambio`). Test con `post` y `Post` |
| H-89 | Medio | CA-07.6 compara el nombre exacto, pero PHP convierte `.`, el espacio y un `[` sin cerrar en `_`, saca los espacios iniciales y corta en NUL. `?.method=`, `?%2Emethod=`, `?+_method=`, `?[method=` o `?_method%00x=` pasan y llegan como `$_GET['_method']` | Manual §3 (200 con `.method` y `+_method`); `php -S` del auditor; `routematch.go:77-86` | `/cambio` de CA-07.6: normalizar el nombre como PHP antes de comparar. Si no, anotar el riesgo en S-39 |
| H-90 | Medio | Regresión de T-90 en CA-17.9: `syncDiscovered` usa `shareMethod`, que ahora pliega HEAD a GET. Con una ruta manual `[HEAD]`, el re-registro omite la `get` del spec con la misma ruta (y al revés), y esa request da 404. CA-17.9 no cambió con C-09 | `scratchpad/v17/rev/sync_integration_test.go`: en HEAD, WARN `operation GET /h clashes with manual route HEAD /api/h` y solo `HEAD /api/h`; en `9cb2302`, `HEAD` y `GET`; `sync.go:85` | B-xx: en `sync.go`, comparar métodos de forma estricta (dejar `headAsGet` solo para RN-29). Test de integración con los dos sentidos |
| H-91 | Bajo | Costo de parsear la query sin tope antes del routing: `methodOverride` decodifica cada clave de un POST (1,4 ms y 16 000 allocs con 64 KiB, sin autenticar) y `withoutParam` hace lo mismo en rutas con API key. Además, el mutex único de `Breakers` muestra contención (160 → 285 ns/op de 1 a 4 CPU) | Benchmarks en `scratchpad/v17/bench/`; `routematch.go:77-86`, `proxy.go:170-183`, `breaker.go:43` | Decodificar solo claves de 7 a 21 bytes; devolver `rawQuery` tal cual si no tiene `api_key` ni `%`. El mutex, solo si una medición bajo carga lo justifica |
| H-92 | Bajo | El lugar del probe solo se libera si se llama a `done`: un `done` doble deja `probes` en -1 (2 probes) y un pánico entre `Allow` y `done` deja el semiabierto en 503 hasta reiniciar. Hoy ningún camino llama `done` dos veces | `scratchpad/v17/rev/br_test.go` (2 probes después de un `done` doble); `breaker.go:96-104`, `transport.go:82` | `sync.Once` en `done` y `defer` en el transport. Test |
| H-93 | Medio | Huecos de test de B-33 y T-90: la parte PATCH de `TestCA_18_11_HeadCountsAsGet` solo da rojo en cascada; probe que gotea y termina en 408 en semiabierto; `Abandoned` real de otra generación a nivel gateway; métrica exacta y caso sin ruta en CA-07.6; `OPTIONS` en `TestRN_29_HeadCountsAsGet`; rutas manuales en CA-16.14; HEAD = GET entre servicios; cuerpo del 503 y GET que no llega en `TricklingProbe…`; `post` en minúsculas | Revisor de tests; mutación de `headAsGet` (`scratchpad/v17/mut/`) | Tarea de tests en la v1.1, junto con H-84 |
| H-94 | Bajo | Varios: (a) los pares `jwt` `[GET]` + `none` `[HEAD]` guardados antes de C-09 siguen activos hasta la próxima escritura del servicio; (b) con la `GET` manual y un `head` `none` en el spec, el registro da 201 con WARN y no 409 como pide CA-16.14 (es seguro: no la crea); (c) `X-Original-URL` y `X-Rewrite-URL` no se tratan (misma clase que H-81, para la auth por path) | Revisor y auditor de seguridad; `conflict.go:154-181`, `sync.go:85` | (a) anotarlo en la entrega como paso manual o un chequeo al arrancar; (b) se resuelve con H-90; (c) sumarlos a CA-07.6 o a S-39 por `/cambio` |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-79 | — | Cerrado por B-33 (tests temporales de la decimosexta: 1 POST en el upstream y 39 × 503). Queda H-87 |
| H-81 | — | Cerrado por T-90 en la auth (409 y 400 contra el compose). Quedan H-88, H-89 y H-94 |
| H-80 | Medio | Sigue: B-34 está pendiente y entra en la v1.0 por decisión del usuario |
| H-86 f | — | Reemplazado por H-87 |
| H-82, H-83, H-84, H-85, H-86 a–e | Medio/Bajo | Siguen; van a la v1.1 |
| H-73, H-74 | Medio | Siguen; van con H-84 a la v1.1 |
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38 y H-46 esperan la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 2 ❌ (CA-07.6 y CA-17.9), 1 Alto abierto (H-87) y B-34 sigue pendiente.
- **Lo que se cerró:**
  - B-33 cierra H-79: el semiabierto no deja pasar más de un probe.
  - T-90 cierra H-81 en la auth: HEAD con distinta auth que GET da 409, y los headers de override y `_method` en un `POST` dan 400. Lo comprobé contra el compose.
- **Alto, nuevo:** H-87. B-33 cambió la sobrecarga por la indisponibilidad: un cliente anónimo puede dejar un servicio en recuperación en 503 sin fin. Conviene que el probe sea solo de requests sin body o con el body ya leído.
- **❌ nuevos (Medio):**
  - H-88: `post` en minúsculas saltea CA-07.6. Es un arreglo de una línea.
  - H-90: T-90 rompió CA-17.9 en el discovery.
- **Medios para decidir:** H-89 (nombres que PHP pliega a `_method`, necesita `/cambio`) y H-93 (tests).

**Plan acordado con el usuario** (B-35, B-36 y B-37 quedaron en `docs/04-tareas.md`):

| ID | Hallazgo | Severidad | Versión |
|---|---|---|---|
| B-35 | H-87 | Alto | v1.0 |
| B-36 | H-88 | Medio (❌ de CA-07.6) | v1.0 |
| B-37 | H-90 | Medio (❌ de CA-17.9) | v1.0 |
| B-34 | H-80 | Medio | v1.0 (ya decidido) |
| `/cambio` | H-89, H-94 c | Medio/Bajo | Pendiente de decisión del usuario: v1.0 o riesgo en S-39 |
| — | H-91 a H-94 a/b | Medio/Bajo | v1.1 |

Para volver a APTO: B-34, B-35, B-36 y B-37 hechas, y la decisión sobre H-89.

**Condiciones de entrega:**
- Se levanta la de la decimosexta para HEAD (T-90 confirmada contra el compose), pero hay que revisar a mano los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a).
- Sigue la de los upstreams que aceptan override de método (S-39), ahora también para `post` en minúsculas (hasta B-36) y para nombres que PHP pliega a `_method` (H-89).
- Se suma: hasta B-35, un servicio con el circuito abierto se puede mantener en 503 desde un solo cliente si tiene alguna ruta que acepte POST sin auth.
