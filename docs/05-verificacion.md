# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, B-01 a B-37): HU-01 a HU-33, RN y RNF que aplican · Spec v2.1 · Última tarea incluida: T-93

Decimonovena verificación. Lo nuevo desde la decimoctava (`f252fc3`) son T-91 (C-10: tabla de estados del breaker y plazo desde la llegada) y T-93 (C-11: 400 ante `X-Original-URL` y `X-Rewrite-URL`). La decimoctava (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 341 tests de primer nivel pasan / 0 fallan (473 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 456 pasan / 1 falla (618 con subtests). Falla `TestCA_15_5_TwoPollersOneLock` (`health`, sin cambios desde T-82): "A 0, B 6". Repetido solo, 5 de 5 en verde: depende de un `Sleep(50ms)` y falló con los revisores corriendo en paralelo (H-106) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS (10 reglas) |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 498 560 bytes (límite 20 MB) |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` (lo corrió el auditor de rendimiento) | `Lookup1000` de 2,6 a 2,9 µs, `SharedPrefix` de 52 a 61 µs, path de 8 KiB de 224 a 248 µs; 0 allocs. `internal/routing` no cambió |

Notas del entorno:
- `make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó como antes, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`; la imagen final no cambia. El e2e y el compose usaron esa copia.
- Docker Hub respondió 429 a `prom/prometheus:v3.15.0`. Se bajó la misma imagen de `mirror.gcr.io` y se re-etiquetó; con eso pasaron `make rules` y el e2e.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4, CA-07.5 | `TestCA_07_4_*`, `TestCA_07_5_*` | ✅ | Siguen H-84 y H-85 |
| CA-07.6 | `TestCA_07_6_MethodOverrideIs400`, manual §3 | ✅ | Sigue H-89 (riesgo aceptado, S-39). Por trailers gRPC llega el nombre, sin valor (H-104) |
| CA-07.7 | `TestCA_07_7_UrlOverrideIs400`, manual §3 | ✅ | Nuevo (T-93). 400 con los dos nombres, `x_original_url`, valor vacío y `/echo/a%2Fb` (gana el override sobre `invalid path`); `X-Original-URI` pasa |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.5, 13.7 a 13.10, RN-10 | `retry_test.go`, `TestC10_T11_ProbeFailureReopens` | ✅ | El probe hace un solo intento sin `gateway_retries_total`. Que no guarde un body ≤ 1 MB (D-23) no lo prueba ningún test (H-105) |
| CA-13.6 | `TestCA_13_6_DeadlineRunsFromTheArrival`, `TestC10_T12_*`, test temporal | ❌ | El plazo corre desde la llegada y el 408/504 siguen la regla. Pero "si el tiempo restante es 0, no empieza un intento nuevo" no se cumple: con el pipeline más lento que el plazo, 200 de 200 requests llegan al upstream y 196 reciben 200. Si el upstream tarda 1 ms, el 504 cuenta como falla y 5 requests abren el circuito de un servicio sano (H-101) |
| CA-14.1 | `TestC10_T04_*`, `TestC10_T06_*`, manual §3 | ✅ | 503 al instante, sin leer el body ni llamar al upstream. Pero el handler queda bloqueado hasta el `ReadTimeout` (log con `latency_ms` 10000, H-102) |
| CA-14.2 | `TestC10_T07_*` a `TestC10_T09_*`, manual §3 | ✅ | H-95 cerrado: un POST chunked hace de probe y cierra. Con un probe esperando su body, el GET recibe 503 en 1 ms |
| CA-14.3 | `TestC10_T10_*` a `TestC10_T12_*`, manual §3 | ✅ | T12 contra el compose: el probe sale con 408 a los 10 s, queda semiabierto y el GET siguiente cierra. T13 con el circuito Open no tiene test (H-105) |
| CA-14.4 | `TestC10_T02_*` | ✅ | |
| CA-14.5, RN-11 | `TestCA_14_5_*`, T11, T12 | ✅ | Cumple la letra de la spec, pero esa definición de falla le permite a un cliente anónimo mantener abierto un servicio sano (H-100) |
| CA-14.6, CA-14.7 | `breaker_test.go` (gateway y resilience) | ✅ | |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` es frágil (H-106) |
| CA-16.1 a 16.13 | `TestCA_16_*`, `register_limits_integration_test.go`, `conflict_*` | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-16.14 | `TestCA_16_14_*`, `TestCA_17_9_HeadAndGetAreDifferentMethods` | ✅ | |
| CA-17.1 a 17.6, 17.8 | `discovery_test.go`, `sync_integration_test.go` | ✅ | |
| CA-17.7 | `TestCA_17_7_*` | ✅ | Sigue H-97 |
| CA-17.9 | `TestCA_17_9_HeadAndGetAreDifferentMethods` | ✅ | |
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
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | La latencia de un 503 de circuito abierto con body sin terminar sale en 10 s (H-102) |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, benchmarks, depguard | ✅ | Siguen H-74 y H-91. T-91 baja `Allow` en paralelo entre 12 y 19 % (un lock menos); T-93 suma unos 160 ns por request, sin allocs |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 47 ✅ · 1 ❌ · 2 ⚠️.
- El ❌ es CA-13.6 (H-101).
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose (`gateway`, `echo`, `postgres`, `redis` y `prometheus`) con secretos de prueba (`openssl rand -hex 32`). Rutas creadas con `ADMIN_TOKEN`. Para el breaker: servicio `f2` con `cb_max_failures 2`, `cb_cooldown_seconds 5` y `health_fail_threshold 1000`, ruta `/f2/u` (`none`, GET/POST/HEAD, `retry_count 0`). El upstream se "rompe" y se "arregla" con `PUT /gateway/routes/{id}/upstreams` (`http://echo:9` ↔ `http://echo:8080`). Las requests a mano se mandaron con un socket crudo (`scratchpad/v19/manual/raw.py`). Al final, `down -v`.

Un primer intento con el servicio `flaky` (umbral de salud 3) se cortó porque el health poller lo desactivó a los 90 s (comportamiento esperado, CA-15.2), y se repitió con `f2`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090); `GET /echo/hello` | 200; 200 | ✅ |
| Upstream roto: `GET /f2/u` ×3 (T4, CA-14.1) | 502, 502, 503; estado 1 | ✅ |
| Circuito abierto, dentro del cooldown: POST con `Content-Length: 10` que manda 5 bytes y deja la conexión abierta 12 s (T6) | 503 al instante, sin leer el body | ✅ 503 en 0,00 s con `Connection: close`. ⚠️ La línea `request` aparece recién a los 10 s, con `latency_ms` 10000: el handler sigue leyendo el body (H-102) |
| Pasado el cooldown, upstream todavía roto: POST chunked sin terminar (T7 → T11) | Probe que falla enseguida (error de red); estado 1 | ⚠️ 502 a los 10,0 s; queda semiabierto (estado 2), sin resultado en vez de falla (H-102) |
| Upstream arreglado, pasado el cooldown: POST chunked completo (T7 → T10) | 200 y cierra | ✅ 200; estado 0 |
| Abrir otra vez y, pasado el cooldown, un POST chunked sin terminar (T7) y 1 s después un `GET` (T9) | GET 503 al instante; el probe sale con 408 y queda semiabierto (T12) | ✅ GET 503 en 1,2 ms; probe 408 a los 10,0 s; estado 2 |
| `GET /f2/u` después de T12 (T8 → T10) | 200 y cierra | ✅ 200; estado 0 |
| `GET /echo/hello` con `X-Original-URL`, `X-Rewrite-URL`, `x_original_url`, `X-Original-URL` vacío y `X-Rewrite-Url` (CA-07.7) | 400 ×5 | ✅ |
| `GET /echo/a%2Fb` con `X-Original-URL` | 400 `url override not allowed` | ✅ |
| `X-Original-URI: /admin`; `POST /echo/hello` con `X-HTTP-Method-Override` | 200; 400 `method override not allowed` | ✅ |

Además, en proceso (con `synctest`, vía `-overlay` en `scratchpad/v19/conf/`):
- `TestV19_NoAttemptWhenNothingIsLeft`: pipeline de 1,1 s y plazo de 1 s, en 200 corridas: 200 intentos al upstream y 196 respuestas 200 (H-101).
- `TestRevisorDeadlineSpentInPipelineReopens`: mismo pipeline con un upstream sano que tarda 1 ms: 504, y un probe reabre el circuito; en cerrado, 5 requests lo abren (H-101).
- `TestRevisorT06HandlerBlocksAfter503` (servidor real): el cliente recibe el 503, pero el handler sigue bloqueado 3 s después (H-102).
- `TestPoC_AnonymousKeepsHealthyServiceOpen`: upstream sano (20 ms) y un body chunked que termina 5 ms antes de `timeout_ms`. 5 requests abren el circuito y, en 3 ciclos de 30 s, el probe del atacante da 502 y reabre, y el GET legítimo recibe 503 (H-100).

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo con las pruebas de §3, mutaciones vía `-overlay` (`scratchpad/v19/mut/`) o el compose.
- **General (`revisor`):**
  - La máquina de estados (T1 a T13) y CA-07.7 cumplen la spec.
  - Medio: si el pipeline agota el plazo, sale un intento igual y el 504 cuenta como falla con el upstream sano. Confirmado (H-101).
  - Medio: después del 503 de T6/T9, `ReverseProxy` cierra el body y net/http lo drena hasta el `ReadTimeout`. Confirmado en proceso y contra el compose (H-102).
  - Bajo: una request admitida en Closed sigue reintentando en semiabierto, porque `transport.go:133` solo corta con `Open`. Por lectura de código, sin reproducir (H-103).
  - Bajo: los overrides por trailers gRPC (H-104); doble recorrido de headers y `03-arquitectura.md:514` desactualizado (H-107).
- **Tests (`revisor-tests`):**
  - T1 a T12 y CA-07.7 tienen test y matan las mutaciones obvias.
  - Mutaciones que corrí: sobreviven **M1** (`to` no invalida al abrir, T13 con Open), **M2** (`if probe { total = 1 }` después del `switch`: el probe guarda el body) y **M3** (`Connection: close` también sin body). Muere **M5** (sin `Flush`, control), por `TestC10_T06_RealServer…`.
  - Refutado: **M4** (`now: time.Now` en `server.go`) muere por los tests de CA-12. El reloj inyectable del plazo sí está cableado; lo que no hay es un test de CA-13.6 con `Options.Now`.
  - Faltan: "restante = 0, ningún intento" (CA-13.6); T8 en el gateway con 1 MB + 1 y sin body; T13 en el gateway; que el handler vuelva después del 503. La métrica de CA-07.7 se comprueba débil, y `open()` depende de que el cooldown coincida con el de `cbRoute`. Todo va en H-105.
  - No pudo comprobar las simulaciones de la decimoctava (`scratchpad/v18/` no existe en esta sesión). Las reemplazan el paso manual de T7 con POST chunked y los T07/T09 con body bloqueado.
- **Seguridad (`auditor-seguridad`):**
  - Alto: falla del breaker provocada por el cliente: un body que termina justo antes de `timeout_ms` (o del plazo) cuenta como falla del upstream. Confirmado con su PoC (H-100). No lo cubre S-40, porque ahí el probe sale sin resultado; acá falla, reabre y reinicia el cooldown.
  - Bajo: overrides como trailers gRPC: llegan los nombres, sin valor (H-104).
  - T-93 bien: no encontró nombres alternativos que Go acepte y lo esquiven. `govulncheck`: ninguna vulnerabilidad; sin secretos en el código ni en el historial.
- **Rendimiento (`auditor-rendimiento`):** benchmarks de handler, override y breaker contra `f252fc3`, con `-count 6`.
  - Sin allocs nuevos. `Allow` en paralelo de 192 a 157 ns (un lock menos): se cierran las partes de H-99 sobre `State()` y la doble copia de `readBody`.
  - T-93: el chequeo de override pasa de unos 350 a unos 530 ns por request, menos del 0,3 % del handler (H-107).
  - Sospechas sin medir: `Connection: close` en cada 503 con body durante un incidente obliga a reconectar (y a un handshake TLS si lo hay); cada 503 por circuito abierto escribe además una línea `upstream error`; el mutex global de `Breakers` a más de 4 CPU (H-108).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `f252fc3..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-100 | Alto | Un cliente puede provocar una falla del breaker con el upstream sano. El timer de `timeout_ms` cubre el body (D-08) y, si el body termina justo antes de que venza, el upstream no llega a responder: es "`timeout_ms` vencido en el último intento" y cuenta como falla (RN-11). Lo mismo con `REQUEST_DEADLINE_MS` (504). Con 5 requests así (en paralelo) el circuito abre. Después, la primera request pasado el cooldown es el probe (C-10), falla y reinicia el cooldown (T11): con 1 request cada `cb_cooldown_seconds`, todo el servicio queda en 503, incluso sus rutas con auth. Si el body llega tarde, el atacante recibe 408, que no le cuesta nada (sin resultado), y así puede calibrar el momento. Alcanza con una ruta `none` o con cualquier credencial válida. Es más eficiente que S-40 (1 request cada 30 s contra 4 por minuto) y también abre desde Closed | `TestPoC_AnonymousKeepsHealthyServiceOpen` (§3); `transport.go:186-191` (`outcome`), `breaker.go:110` (T11); spec HU-14, "Falla" | `/cambio` de RN-11 y de la definición de falla de HU-14: un timeout cuenta como falla solo si el upstream tuvo un tiempo mínimo desde que terminó el body (por ejemplo, `timeout_ms` contado desde el EOF del body, o falla solo si pasó una fracción de `timeout_ms` desde el EOF; si no, sin resultado). T-92 (tasa mínima) no lo resuelve: el body puede llegar a buen ritmo y terminar justo a tiempo. Test con synctest como el PoC |
| H-101 | Medio | CA-13.6, "si el tiempo restante es 0, no empieza un intento nuevo": si el pipeline (auth, rate limit) tarda más que `REQUEST_DEADLINE_MS`, `remaining` da ≤ 0 y `time.AfterFunc` dispara en otra goroutine, así que `deadlineHit` todavía da `false` y el intento sale igual. Con un upstream instantáneo, el cliente recibe 200 con el plazo vencido. Si tarda 1 ms, 504, y `outcome` lo cuenta como falla: un Redis o un JWKS lentos abren circuitos de servicios sanos, y en semiabierto reabren. Bajar `REQUEST_DEADLINE_MS`, que S-40 recomienda como mitigación, lo hace más probable | `TestV19_NoAttemptWhenNothingIsLeft` (200 de 200 intentos, 196 con 200); `TestRevisorDeadlineSpentInPipelineReopens`; `transport.go:82`, `:96-101`, `:129` | B-xx: guarda sincrónica antes del primer intento (`remaining ≤ 0` → 504 sin llamar al upstream, con `done(Abandoned)` para liberar el lugar del probe) y comparar con `t.now()` en `deadlineHit`. Decidir en la spec si el plazo vencido antes de llamar al upstream es falla o sin resultado (propuesta: sin resultado; puede ir en el mismo `/cambio` de H-100). Test `TestCA_13_6_NoAttemptWhenNothingIsLeft` |
| H-102 | Medio | El body sin leer se drena después de responder. Después del 503 de T6/T9, el `Close` del body de `ReverseProxy` hace que net/http lea el body sin leer (hasta 256 KiB) hasta el EOF o el `ReadTimeout` (10 s), aunque la respuesta lleve `Connection: close`. El cliente ya recibió el 503, pero la goroutine y la conexión quedan retenidas, la línea `request` y `gateway_request_duration` registran 10 s, y el apagado ordenado las espera. Es la misma causa en un probe chunked con el upstream caído: el error de conexión llega a los 10 s (502) y el probe queda sin resultado en vez de fallar (T11) | Compose: 503 en 0,00 s y `latency_ms` 10000; probe chunked con `echo:9`: 502 a los 10,0 s y estado 2. `TestRevisorT06HandlerBlocksAfter503`; `proxy.go:100-108` | B-xx: después del `Flush`, tomar la conexión con `http.NewResponseController(w).Hijack()` en HTTP/1.1 y cerrarla, para que el `Close` del body falle al instante. Revisar el camino del error de conexión con body pendiente. Sumar al test de servidor real cuándo vuelve el handler. Si se acepta, documentarlo en D-26 |
| H-103 | Bajo | Una request admitida en Closed sigue reintentando en semiabierto mientras hay un probe en vuelo: `transport.go:133` solo corta los reintentos con `Open`. El resultado se ignora (T13), pero el upstream recibe más de N = 1 requests en semiabierto | Lectura de código (`revisor`); sin reproducir | Reintentar solo si `State == Closed` (o si la generación no cambió). Test: un reintento con un probe en vuelo → 503 sin llamar al upstream |
| H-104 | Bajo | CA-07.6 y CA-07.7 solo miran `r.Header`. En una request `application/grpc`, un trailer `X-Original-URL` o `X-HTTP-Method-Override` llega al upstream, por ahora solo el nombre y sin valor | `zz_poc2_test.go` del auditor (el upstream ve `X-Original-Url: []`); `proxy.go:59-66` | En la rama gRPC de `Rewrite`, borrar de `pr.Out.Trailer` los nombres que rechaza `override`. v1.1 |
| H-105 | Medio | Huecos de test de T-91. Sobreviven las mutaciones M1 (T13 con Open: un `Failure` viejo reinicia el cooldown), M2 (el probe con `retry_count > 0` guarda un body ≤ 1 MB, D-23) y M3 (`Connection: close` también sin body). Faltan: CA-13.6 con restante 0; T8 en el gateway con 1 MB + 1 y sin body; T13 en el gateway; que el handler vuelva después del 503; un test de CA-13.6 con `Options.Now`. Además, la métrica de CA-07.7 se comprueba débil, `open()` depende del cooldown de `cbRoute` y `TestC10_T13` toca `b.m["svc"].probes` | Revisor de tests; mutaciones en `scratchpad/v19/mut/` (m1 a m3 en verde, m5 en rojo) | Sumar los tests con H-101 y H-102 (los de M1 y M2 entran en la v1.0 porque cubren filas de la tabla y D-23); el resto, en la v1.1 con H-98 |
| H-106 | Bajo | `TestCA_15_5_TwoPollersOneLock` es frágil: espera con `Sleep(50ms)` que A tome el lock primero. Con la máquina cargada, B lo tomó primero ("A 0, B 6") | Corrida de integración de §1; 5 de 5 en verde repetido solo | Sincronizar con la toma del lock (esperar a que A haga su primer chequeo) en vez de dormir. v1.1 |
| H-107 | Bajo | `override` y `methodOverride` recorren `r.Header` dos veces (+160 ns por request, 0 allocs). `03-arquitectura.md:514` (riesgos) dice "únicamente si `retry_count > 0` y la request no es streaming": falta "ni es probe" (D-23 desde C-10) | Benchmark del auditor (`OverrideCheck15Headers`); lectura del doc | Corregir la línea del doc como corrección de detalle (historial de la arquitectura). Un solo recorrido, solo si se toca ese código |
| H-108 | Bajo | Sospechas de rendimiento sin medir: cada 503 de circuito abierto con body cierra la conexión (con TLS, un handshake por request durante el incidente); cada 503 por circuito abierto escribe además una línea ERROR `upstream error` (ya existía); el mutex global de `Breakers` en hardware de más de 4 CPU | Auditor de rendimiento; `proxy.go:98-107`, `breaker.go:41-45` | Medir con k6: POST de 1 KB contra un circuito abierto (`http_req_connecting`, `http_req_tls_handshaking`, CPU del ingress, líneas de log por segundo) y `BenchmarkBreakersAllowParallel -cpu 1,8,16,32`. v1.1, con H-91 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-95 | — | Cerrado por T-91: un POST chunked hace de probe y cierra (manual §3, `TestC10_T07_*`). Queda H-100, que es otro mecanismo |
| H-96 | — | Cerrado por T-91: con el circuito abierto, un POST con body pendiente recibe 503 en 0,00 s (manual §3, `TestC10_T06_*`, `TestC10_T09_*`). Queda H-102 (el handler sigue leyendo después de responder) |
| H-94 c | — | Cerrado por T-93 (CA-07.7, manual §3). Queda H-104 (trailers gRPC) |
| H-99 | Bajo | Parcial: T-91 elimina `readBody` y el `State()` antes de `Allow` (medido). Sigue `PatternShape` en el registro |
| H-89 | Medio | Riesgo aceptado por el usuario y anotado en S-39 |
| H-97, H-98 | Bajo/Medio | Siguen; van a la v1.1 |
| H-91, H-92, H-93, H-94 a | Medio/Bajo | Siguen; van a la v1.1 |
| H-82, H-83, H-84, H-85, H-86 a–e | Medio/Bajo | Siguen; van a la v1.1 |
| H-73, H-74 | Medio | Siguen; van con H-84 a la v1.1 |
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38 y H-46 esperan la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 1 ❌ (CA-13.6, H-101) y 1 Alto abierto (H-100).
- **Lo que se cerró:**
  - T-91 cierra H-95 y H-96: CA-14.2 vuelve a ✅. Contra el compose, el POST chunked hace de probe y cierra, y con el circuito abierto el 503 sale al instante.
  - T-93 cierra H-94 c (CA-07.7 ✅).
- **Alto, nuevo:** H-100. La definición de falla de RN-11 (timeout del último intento, con el timer cubriendo el body) le deja a un cliente anónimo mantener abierto un servicio sano con 1 request por cooldown. El código hace lo que dice la spec, así que la salida es un `/cambio`, no un bug.
- **❌, nuevo:** CA-13.6 (H-101). Va junto con H-100, porque los dos tocan cuándo un plazo vencido cuenta como falla.
- **Medios para la v1.0:** H-102 (el handler drena el body después del 503) y la parte de H-105 que cubre filas de la tabla (M1, M2).
- **Para la v1.1:** H-103, H-104, H-106 a H-108 y el resto de H-105, con los demás.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-100 + H-101 (definición) | Alto / Medio (❌ de CA-13.6) | C-12: solo es falla lo atribuible al upstream; `timeout_ms` desde el fin del body hasta los headers; el plazo vencido mientras el cliente manda el body o antes de llamar al upstream queda sin resultado, y esperando los headers es falla solo si un intento anterior ya falló por el upstream (T-94, v1.0; riesgo residual en S-41) |
| H-101 (código) | Medio | B-38 (v1.0), con los tests de M1 y M2 de H-105 |
| H-102 | Medio | B-39 (v1.0), con el test de M3 |
| H-107 (doc) | Bajo | Corregido como detalle en `03-arquitectura.md` v2.2 |
| H-103, H-104, H-106, H-108, resto de H-105 y H-107 en el código | Bajo/Medio | v1.1 |

Para volver a APTO: B-38, B-39 y T-94 hechas, y una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Se levanta la de la decimoctava: un servicio que solo recibe bodies chunked o de más de 1 MB ya sale de Open solo (T-91).
- Siguen: revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a); el requisito de S-39 (upstreams con el override de método desactivado, H-89); revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97).
- Se suma, hasta resolver H-100: rate limit en las rutas `none` con body de los servicios críticos, y `timeout_ms` holgado respecto de la latencia del upstream.
