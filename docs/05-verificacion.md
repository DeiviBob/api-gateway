# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-90, B-01 a B-37): HU-01 a HU-33, RN y RNF que aplican · Spec v1.9 · Última tarea incluida: T-90 (con B-37)

Decimoctava verificación. Lo nuevo desde la decimoséptima (`2adbe1a`) son B-34 (H-80), B-35 (H-87), B-36 (H-88) y B-37 (H-90, H-94 b). La decimoséptima (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 316 tests de primer nivel pasan / 0 fallan (435 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 432 pasan / 0 fallan (581 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 498 560 bytes (límite 20 MB) |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem -count 3 ./internal/routing` | `Lookup1000` de 3,8 a 4,2 µs, `SharedPrefix` de 61 a 71 µs y path de 8 KiB de 271 a 297 µs, todos con 0 allocs. `internal/routing` no cambió. `TestRNF_01` pasa |

`make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó como en las anteriores, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`; la imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go`, manual §3 | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4, CA-07.5 | `TestCA_07_4_*`, `TestCA_07_5_*` | ✅ | Siguen H-84 y H-85 |
| CA-07.6 | `TestCA_07_6_MethodOverrideIs400` (con `post` y `Post`), manual §3 | ✅ | H-88 cerrado por B-36: `post`, `Post` y `POST` con `?_method=DELETE` dan 400 contra el compose. Sigue H-89 (pendiente de decisión) |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1 | `TestCA_14_1_*`, test temporal, manual §3 | ✅ | Con un body completo, 503 sin llamar al upstream. Pero desde B-35, con el circuito abierto un POST de largo conocido ≤ 1 MB se lee antes de rechazarlo: un cliente lento recibe 408 a los 10 s en vez del 503 (H-96) |
| CA-14.3 a 14.7 | `breaker_test.go` (gateway y resilience) | ✅ | |
| CA-14.2 | `TestCA_14_2_*`, tests temporales, manual §3 | ❌ | H-87 cerrado: un POST lento ya no retiene el probe. Pero `AllowStreaming` nunca da el probe: pasado el cooldown, una request chunked o de más de 1 MB recibe 503 aunque no haya probe en vuelo, y un servicio que solo recibe esos bodies no sale nunca de Open con el upstream sano (H-95). El cambio de CA-14.2 no está en la spec |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | |
| CA-16.1 a 16.13 | `TestCA_16_*`, `register_limits_integration_test.go`, `conflict_*` | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-16.14 | `TestCA_16_14_*`, `TestCA_17_9_HeadAndGetAreDifferentMethods` | ✅ | H-94 b cerrado por B-37: `head` `none` junto a una GET manual `jwt` da 409 |
| CA-17.1 a 17.6, 17.8 | `discovery_test.go`, `sync_integration_test.go` | ✅ | |
| CA-17.7 | `TestCA_17_7_*`, test de integración temporal | ✅ | H-80 cerrado por B-34: ya no hay 23505. Pero si las duplicadas tienen el mismo `created_at` (las de un mismo registro), "la más vieja" la decide el UUID y se pierden los `pinned_fields` de la otra (H-97) |
| CA-17.9 | `TestCA_17_9_HeadAndGetAreDifferentMethods`, manual §3 | ✅ | H-90 cerrado por B-37: una HEAD manual y la `get` del spec conviven, sin WARN |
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
| RNF-01 | `TestRNF_01_LookupP99`, benchmarks, depguard | ✅ | Siguen H-74 y H-91; se suma H-99 (sospecha, sin medir) |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 46 ✅ · 1 ❌ · 2 ⚠️.
- El ❌ es CA-14.2 (H-95).
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose (`gateway` y `echo`) con secretos de prueba (`openssl rand -hex 32`). Rutas creadas con `ADMIN_TOKEN`. Para el breaker: servicio `flaky` con `cb_max_failures 2`, `cb_cooldown_seconds 5` y la ruta `/flaky/u` (`none`, todos los métodos, `retry_count 0`); el upstream se "rompe" y se "arregla" con `PUT /gateway/routes/{id}/upstreams` (`http://echo:9` ↔ `http://echo:8080`). Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090) | 200 | ✅ |
| Upstream roto: `GET /flaky/u` ×3 (CA-14.1) | 502, 502, 503 | ✅ |
| Circuito abierto, dentro del cooldown: POST con `Content-Length: 10` que manda 5 bytes y se queda (CA-14.1) | 503 sin demora | ⚠️ `408 Request Timeout` a los 10,0 s: lee el body antes de rechazar (H-96) |
| Upstream arreglado, pasado el cooldown: `POST` chunked cada 5 s durante 30 s (CA-14.2) | El primero hace de probe: 200 y cierra | ❌ 503 ×6; `gateway_circuit_breaker_state{service="flaky"} 1`, `circuit_open` 7 (H-95) |
| Después, un `GET /flaky/u` y otro POST chunked | 200; 200 | ✅ el GET cierra el circuito |
| `/echo/m/{id}` `jwt` `[DELETE]` y `none` `[POST]`; `post`, `Post` y `POST /echo/m/1?_method=DELETE` (CA-07.6) | 400 ×3 | ✅ |
| `post /echo/m/1` sin override; `GET` y `get /echo/hello?_method=DELETE`; `DELETE /echo/m/1` sin token | 200; 200; 200; 401 | ✅ |
| `/echo/r/{id}` `jwt` `[GET]` y después `none` `[HEAD]` (RN-29) | 201; 409 | ✅ |
| Servicio `d2` sin discovery, ruta manual `/d2/hello` `[HEAD]`; re-registro con el spec del `echo` (`get /hello`) (CA-17.9) | Se crea la GET sin WARN; `GET` y `HEAD /d2/hello` 200 | ✅ 5 rutas, sin WARN `clashes`; 200 y 200 |

Además, en proceso (`scratchpad/v18/rev/v18_test.go`, con `synctest`): 120 POST chunked y 120 de 1 MB + 1 a lo largo de una hora simulada, todos pasado el cooldown, dan 503 ×120, 0 llamadas al upstream y el circuito sigue Open; con Open y dentro del cooldown, un POST de largo conocido espera su body 9 s antes del 503.

## 4. Revisión de código
Ningún revisor ejecutó comandos; confirmé yo cada hallazgo con tests temporales (`scratchpad/v18/rev/`), mutaciones vía `-overlay` (`scratchpad/v18/mut/`) o el compose.
- **General (`revisor`):**
  - B-36 y B-37 están bien, sin regresiones.
  - Alto: con B-35 un servicio que solo recibe bodies en streaming no vuelve a cerrar, y CA-14.2 cambió sin `/cambio` (reglas 2 y 5). Confirmado (H-95).
  - Medio: el body se lee antes de saber si la request va a pasar. Confirmado (H-96).
  - Bajo: `REQUEST_DEADLINE_MS` no cubre esa lectura (el timer arranca después). Va en H-96.
  - Bajo: "la más vieja" de B-34 casi nunca decide, porque las duplicadas de un mismo registro comparten `created_at`. Confirmado (H-97).
- **Tests (`revisor-tests`):**
  - Los tests de B-36 y B-37 dan rojo si se revierte el arreglo; los de B-35 también.
  - Confirmado por mutación: el `<=` → `<` del tope de 1 MB sobrevive. Sin test: error de lectura del body antes de pedir permiso, Open dentro del cooldown con body lento, `Content-Length: 0` en semiabierto, `get` en minúsculas con `_method`, casos simétricos de `shareMethod(…, false)`. En B-34, el caso "la más vieja" usa la de id mayor (un mutante de orden sobrevive) y el `DELETE` primero no lo ejercita ningún test. El final de `TestCA_17_9_HeadAndGetAreDifferentMethods` depende del estado del loop. Todo va en H-98.
  - Refutados con mutaciones: `TestCA_14_2_ProbeWithABodyReadFirst` **sí** da rojo sin el pre-read (el POST cae en `AllowStreaming` y recibe 503); quitar `State(...) != Closed` **sí** lo detecta `TestCA_14_5_TrickleWhileBufferingForARetryIs408` (200 en vez de 408), aunque de forma indirecta.
- **Seguridad (`auditor-seguridad`):** sin Críticos ni Altos.
  - B-36 y B-37 cierran lo suyo sin abrir bypass de auth por método o path.
  - Bajo: el body leído antes de rechazar (H-96) y el servicio que no se recupera (H-95; lo subí a Alto con la reproducción).
  - Bajo: B-34 puede perder un `auth_type` fijado en la duplicada que se borra y dejar la ruta con la auth del spec (va en H-97).
  - Siguen H-89 y H-94 c. `govulncheck`: ninguna vulnerabilidad; sin secretos en el diff ni en el historial.
- **Rendimiento (`auditor-rendimiento`):** no corrió benchmarks.
  - RNF-01 sin regresión (el lookup no cambió; lo confirmé con los benchmarks de §1).
  - Lo mismo que H-96, con propuesta de benchmark `RoundTripOpenCircuit`.
  - Sospechas sin medir: el body se copia dos veces fuera de Closed con reintentos; `State()` suma un tercer lock del mutex global por request con body; `PatternShape` se recalcula en un bucle O(operaciones × manuales) en el registro (H-99).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `2adbe1a..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-95 | Alto | B-35: `AllowStreaming` nunca da el probe. Fuera de Closed, una request chunked o de más de 1 MB recibe 503 aunque no haya ningún probe en vuelo, y el breaker ni siquiera pasa a semiabierto. Un servicio cuyo tráfico es solo de esos bodies (subidas) queda en 503 para siempre después de abrir, aunque el upstream ya esté sano; quien provoque 5 fallos lo deja caído. Contradice CA-14.2 ("pasa a semiabierto y deja pasar una sola request") y el cambio no pasó por `/cambio` | Manual §3 (6 POST chunked en 30 s con el upstream sano: 503 ×6, estado 1); `scratchpad/v18/rev/v18_test.go` (240 POST en una hora: 503 ×240, 0 al upstream); `breaker.go:85-87`, `transport.go:75-78` | B-xx: que una request en streaming pueda tomar el probe si no hay otro en vuelo, con un plazo propio para su body (si no llega a EOF en ese plazo, se libera `Abandoned` sin esperar el `ReadTimeout`); o un probe sintético del breaker o del health check. Si se prefiere dejarlo así, `/cambio` de CA-14.2 con el riesgo en S-xx. Test con un servicio que solo recibe chunked |
| H-96 | Medio | B-35: con el circuito Open dentro del cooldown, o en semiabierto con el probe ocupado, un POST de largo conocido ≤ 1 MB se lee entero antes de pedir permiso, aunque igual va a recibir 503. Un cliente lento espera hasta el `ReadTimeout` (10 s) y recibe 408 en vez del 503 inmediato de CA-14.1; cada conexión retiene una goroutine y hasta 1 MB justo cuando el upstream está caído. Además, esa lectura queda fuera de `REQUEST_DEADLINE_MS`, porque el timer arranca después | Manual §3 (`408` a los 10,0 s con el circuito abierto); `scratchpad/v18/rev/v18_test.go` (espera 9 s el body antes del 503); `transport.go:69-74`, `:92` | Dentro de B-xx de H-95: preguntar antes al breaker si la request podría ser el probe (un `CanProbe` o un resultado de `allow` que distinga "rechazado" de "podría pasar con el body leído") y responder 503 sin leer si no. Armar el timer del plazo antes de leer. Test con Open, cooldown y body bloqueado |
| H-97 | Bajo | B-34: "la más vieja" se decide por `created_at`, pero `now()` es la hora de inicio de la transacción y las duplicadas de un mismo registro lo comparten: desempata el UUID, como antes. Se borra la otra con sus `pinned_fields` (por ejemplo, un `rate_limit_rpm` o un `auth_type` fijado por la API, que vuelve al del spec). Solo afecta datos de antes de C-08 | `scratchpad/v18/rev/zz_tie_integration_test.go` (mismo `created_at`: queda la de id `0000…` y se pierde el `rate_limit_rpm` 77 fijado en la `ffff…`); `sync.go:51`, `:93` | Preferir la que tenga `pinned_fields`, o WARN si las dos tienen fijados distintos. Sumar el caso al test. Si no, anotarlo en la nota de B-34 y en la entrega |
| H-98 | Medio | Huecos de test de B-34 a B-37: tope `<= retryBodyMaxBytes` (el mutante `<` sobrevive); error de lectura del body antes de pedir permiso; Open dentro del cooldown con body lento; `Content-Length: 0` en semiabierto; B-34 con "la más vieja" de id menor y con empate de `created_at`, y el `DELETE` primero sin ejercitar (o corregir la nota si el choque ya es inalcanzable); final de `TestCA_17_9_…` dependiente del loop; `get` en minúsculas con `_method` y la métrica en ese caso; `shareMethod(…, false)` en los dos sentidos | Revisor de tests; mutación en `scratchpad/v18/mut/m3.go` | Tarea de tests en la v1.1, junto con H-93 |
| H-99 | Bajo | Sospechas de rendimiento sin medir: fuera de Closed con reintentos el body se copia dos veces (`readBody` y `attempts`); `State()` suma un tercer lock del mutex global de `Breakers` por request con body; `PatternShape` se recalcula en un bucle O(operaciones × manuales) en el registro | Auditor de rendimiento (lectura de código); `transport.go:69`, `:111-113`, `:183`; `breaker.go:141`; `sync.go:83-85` | Medir con `BenchmarkRoundTripOpenCircuit` y `BenchmarkBreakersAllowParallel -cpu=1,4,16`; el lock extra desaparece con la propuesta de H-96. v1.1, con H-91 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-80 | — | Cerrado por B-34 (sin 23505; `TestCA_17_7_DuplicatesStoredBeforeC08KeepOneRoute`). Queda H-97 |
| H-87 | — | Cerrado por B-35 (`TestCA_14_2_SlowClientBodiesDoNotHoldTheProbe`: el GET toma el probe y cierra con un POST lento esperando). Quedan H-95 y H-96 |
| H-88 | — | Cerrado por B-36 (400 con `post` y `Post` contra el compose) |
| H-90, H-94 b | — | Cerrados por B-37 (compose e integración) |
| H-89 | Medio | Riesgo aceptado por el usuario y anotado en S-39 |
| H-94 c | Bajo | Decidido después de esta verificación: C-11 (400 `url override not allowed`), tarea T-93 |
| H-91, H-92, H-93, H-94 a | Medio/Bajo | Siguen; van a la v1.1 |
| H-82, H-83, H-84, H-85, H-86 a–e | Medio/Bajo | Siguen; van a la v1.1 |
| H-73, H-74 | Medio | Siguen; van con H-84 a la v1.1 |
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38 y H-46 esperan la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 1 ❌ (CA-14.2) y 1 Alto abierto (H-95).
- **Lo que se cerró:**
  - B-34 cierra H-80: el re-registro con duplicadas de antes de C-08 ya no da 500.
  - B-35 cierra H-87: un cliente lento ya no retiene el probe.
  - B-36 cierra H-88 y B-37 cierra H-90 y H-94 b. Los dos ❌ de la decimoséptima (CA-07.6 y CA-17.9) pasan a ✅, comprobados contra el compose.
- **Alto, nuevo:** H-95. B-35 cambió un problema de disponibilidad por otro: el probe ya no lo retiene un cliente lento, pero un servicio que solo recibe bodies en streaming no se recupera nunca. Va junto con H-96, que es del mismo código (leer el body antes de saber si la request puede pasar).
- **Para la v1.1:** H-97 a H-99, con los demás.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-95 + H-96 | Alto (❌ de CA-14.2) / Medio | C-10: tabla de estados del breaker (T-91, v1.0); riesgo residual en S-40 y tasa mínima de body en la v1.1 (T-92) |
| H-89 | Medio | Riesgo aceptado, anotado en S-39 (los upstreams ya tienen que tener el override desactivado) |
| H-94 c | Bajo | C-11: 400 ante `X-Original-URL` y `X-Rewrite-URL` (T-93, v1.0) |
| H-97, H-98, H-99 | Bajo/Medio | v1.1 |

Para volver a APTO: T-91 (C-10) y T-93 (C-11) hechas, y una nueva `/verificar`.

**Condiciones de entrega:**
- Se levanta la de la decimoséptima para `post` en minúsculas (B-36) y para el semiabierto retenido por POST lentos (B-35).
- Siguen la revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a) y el requisito de S-39 (upstreams con el override de método desactivado), que ahora también cubre los nombres que PHP pliega a `_method` (H-89).
- Se suma: hasta el `/cambio` de CA-14.2, un servicio que solo recibe bodies chunked o de más de 1 MB no sale de Open sin una request sin body (por ejemplo, un `GET` a mano). Antes de re-registrar, revisar a mano las duplicadas de antes de C-08 con `pinned_fields` (H-97).
