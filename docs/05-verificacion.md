# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-20
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, B-01 a B-39): HU-01 a HU-33, RN y RNF que aplican · Spec v2.2 · Última tarea incluida: T-94

Vigésima verificación. Lo nuevo desde la decimonovena (`2c32a5c`) son B-38 (sin intento con el plazo agotado en el pipeline), B-39 (el 503 y el 502 con body pendiente no esperan el body) y T-94 (C-12: falla atribuible al upstream y `timeout_ms` desde el fin del body). La decimonovena (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 351 tests de primer nivel pasan / 0 fallan (485 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 467 pasan / 0 fallan (631 con subtests). `TestCA_15_5_TwoPollersOneLock` pasó esta vez (sigue frágil, H-106) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 506 752 bytes (límite 20 MB) |
| Benchmark RNF-01 | — | No se corrió: `internal/routing` no cambió. El auditor de rendimiento no pudo compilar en su entorno; sus cifras de allocs son estimaciones por lectura (H-115) |

Notas del entorno:
- `make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó como antes, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`; la imagen final no cambia. El e2e y el compose usaron esa copia.
- Docker Hub respondió 429 a `prom/prometheus:v3.15.0`. Se bajó la misma imagen de `mirror.gcr.io` y se re-etiquetó.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | La expulsión pasiva no ve una instancia que no acepta conexiones si la request trae body (H-109) |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4, CA-07.5 | `TestCA_07_4_*`, `TestCA_07_5_*` | ✅ | Siguen H-84 y H-85 |
| CA-07.6, CA-07.7 | `TestCA_07_6_*`, `TestCA_07_7_*`, manual §3 | ✅ | Siguen H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77. `InjectUserHeaders` no valida los valores (H-111) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 | `TestCA_13_1_*`, `TestReview_DialHangWithBody` (revisor), manual §3 | ❌ | Sin body, 3 intentos. Con body ≤ 1 MB y una instancia que no acepta la conexión, 1 solo intento y 504 a los 15 s: `timeout_ms` arranca recién al terminar de enviar el body, y el dial nunca llega a enviarlo (H-109) |
| CA-13.2 a 13.5, 13.8 a 13.10, RN-10 | `retry_test.go`, `TestC10_T07_ProbeStreamsAKnownBodyEvenWithRetries` | ✅ | H-105 (M2, el probe guarda el body) cerrado |
| CA-13.6 | `TestCA_13_6_*` (4), `TestC12_*` | ✅ | H-101 cerrado (B-38). Sobreviven M7 (`remaining <= 0` → `< 0`) y M3 (plazo después de una falla deja de contar), H-112 |
| CA-13.7 | `TestCA_13_7_*`, `TestC12_*`, manual §3, `TestV20_HeadersRaceRealTransport` | ❌ | Desde el fin del body: ✅ (POST chunked de 3 s con `timeout_ms` 1000 → 200). Pero si los headers llegan cuando vence `timeout_ms`, la respuesta se usa con el contexto ya cancelado: 197 de 2000 requests dieron 200 con el body cortado, logueadas como 200 y contadas como éxito (H-110). Sin body, el timer arranca antes del dial, no "desde los headers" (H-113) |
| CA-14.1 | `TestC10_T04_*`, `TestC10_T06_*`, manual §3 | ✅ | H-102 cerrado (B-39): 503 en 0,00 s y `latency_ms` 0 |
| CA-14.2 a 14.4 | `TestC10_T07_*` a `TestC10_T13_*`, manual §3 | ✅ | H-105 (M1, T13 con Open) cerrado. Probe chunked sin terminar contra un upstream caído: 502 al instante y reabre |
| CA-14.5, RN-11 | `TestCA_14_5_*`, `TestC12_*`, manual §3 | ✅ | H-100 cerrado (C-12). Queda una vía para que un dato del cliente cuente como falla: cualquier error del transport, incluso uno local, es falla (H-111) |
| CA-14.6, CA-14.7 | `breaker_test.go` | ✅ | |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` es frágil (H-106) |
| CA-16.1 a 16.13 | `TestCA_16_*`, `register_limits_integration_test.go`, `conflict_*` | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-16.14 | `TestCA_16_14_*`, `TestCA_17_9_*` | ✅ | |
| CA-17.1 a 17.6, 17.8 | `discovery_test.go`, `sync_integration_test.go` | ✅ | |
| CA-17.7 | `TestCA_17_7_*` | ✅ | Sigue H-97 |
| CA-17.9 | `TestCA_17_9_*` | ✅ | |
| CA-18.1 a 18.10 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go`, manual §3 | ✅ | Con un cliente que deja el body sin terminar después del 503, el apagado tarda 10,4 s (el `ReadTimeout`), dentro de los 15 s de gracia (H-114) |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go`, manual §3 | ✅ | H-102 cerrado. El 200 cortado de H-110 se loguea como INFO 200 |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | `reason="deadline"` de B-38 sin test (M23, H-112) |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | Siguen H-74 y H-91. T-94 suma de 1 a 5 allocs por request (estimado, H-115) |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-06 | `shutdown_test.go`, manual §3 | ✅ | Ver H-114 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 49 ✅ · 2 ❌ · 2 ⚠️.
- Los ❌ son CA-13.1 (H-109) y CA-13.7 (H-110). Los dos son nuevos y vienen de T-94.
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose (`gateway`, `echo`, `postgres`, `redis` y `prometheus`) con secretos de prueba (`openssl rand -hex 32`). Servicios creados con `ADMIN_TOKEN`:
- `f2`: `cb_max_failures 2`, `cb_cooldown_seconds 5`, `health_fail_threshold 1000`; ruta `/f2/u` (`none`, `retry_count 0`, `timeout_ms 1000`). Se rompe y se arregla con `PUT /gateway/routes/{id}/upstreams` (`http://echo:9` ↔ `http://echo:8080`).
- `hang`: ruta `/hang/x` (`GET`, `PUT`, `retry_count 2`, `timeout_ms 300`) con la instancia `http://10.255.255.1:8080`, que no responde al SYN.

Las requests a mano se mandaron con un socket crudo (`scratchpad/v20/manual/raw.py`). Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090) | 200 | ✅ |
| `POST /f2/u` chunked de 3 s (1 byte cada 0,5 s), `timeout_ms` 1000 (T-94, CA-13.7) | 200 | ✅ 200 a los 3,00 s (en la decimonovena, 408) |
| Upstream roto: `GET /f2/u` ×3 (CA-14.1) | 502, 502, 503; estado 1 | ✅ |
| Circuito abierto: POST con `Content-Length: 10` que manda 5 bytes y deja la conexión abierta (T6, B-39) | 503 al instante con `Connection: close`; `latency_ms` chico | ✅ 503 en 0,00 s y `latency_ms` 0 (antes 10000) |
| Pasado el cooldown, upstream todavía roto: POST chunked sin terminar (T7 → T11, B-39) | 502 al instante; estado 1 | ✅ 502 en 0,00 s (`latency_ms` 1); estado 1 (antes 10 s y estado 2) |
| Upstream arreglado, pasado el cooldown: `GET /f2/u` (T8 → T10) | 200 y cierra | ✅ 200; estado 0 |
| `POST /f2/u` con `X-Original-URL` y con `X-HTTP-Method-Override` | 400 y 400 | ✅ |
| `GET /hang/x` (CA-13.1, sin body) | 3 intentos de 300 ms; 502 en ~1 s | ✅ 502 en 1,05 s |
| `PUT /hang/x` con body de 10 bytes (CA-13.1, con body ≤ 1 MB) | 3 intentos; 502 en ~1 s | ❌ 504 a los 15,00 s (1 intento, el plazo entero, H-109) |
| SIGTERM (`docker compose stop`) con un cliente que recibió el 503 de T6 y deja la conexión abierta 12 s (CA-26.5/26.6) | Termina dentro de los 15 s | ✅ 10,4 s (lo que tarda el `ReadTimeout` en soltar la conexión, H-114) |

Además, en proceso (vía `-overlay`):
- `TestReview_DialHangWithBody` (revisor, `scratchpad/v20/revisor/`): dial colgado, `retry_count` 2, `timeout_ms` 100, plazo 1,5 s. GET: 502 a los 450 ms con 3 dials. PUT con body: 504 a los 1,5 s con 1 dial (H-109).
- `TestV20_HeadersRaceRealTransport` (`scratchpad/v20/conf/`): `http.Transport` real contra un `httptest.Server` que manda los headers a los 20 ms, con `timeout_ms` 20. En 2000 requests: 146 × 200 enteros, 1657 × 502 y **197 × 200 con el body cortado** (H-110). Lo mismo, determinista, en `TestReview_HeadersAtTheTimeout` del revisor.
- Un `http.DefaultTransport.RoundTrip` con `X-User-ID: "a\nb"` devuelve `net/http: invalid header field value` antes de conectar; `outcome` y `report` lo cuentan como falla de la instancia (H-111).

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo marcado como confirmado, con las pruebas de §3, las mutaciones de `scratchpad/v20/tests/` o el compose.
- **General (`revisor`):**
  - B-38 y B-39 bien; sin carreras con `-race`.
  - Alto: con body, `timeout_ms` no cubre el dial ni el handshake: se pierden el reintento, la expulsión pasiva y el resultado del breaker. Confirmado en proceso y en el compose (H-109).
  - Medio: carrera entre el disparo de `timeout_ms` y la llegada de los headers: 200 truncado que cuenta como éxito. Confirmado con el transport real (H-110).
  - Bajo: D-27 y CA-13.7 dicen "sin body, desde los headers" y el código arranca antes del dial (H-113); el comentario de `bodyPending` no dice que depende de que `ReverseProxy` le pase `outreq` al `ErrorHandler`, y el nombre `deadline` se usa para tres cosas en `transport.go` (H-117).
- **Tests (`revisor-tests`):** 24 mutaciones, 16 mueren. Confirmé los sobrevivientes M3, M7, M11 y M12, y que sus tests propuestos (`scratchpad/v20/tests/proposed_test.go`) pasan hoy y matan M3, M7 y M11.
  - M11 (`start` sin `!h.done`): si el upstream responde antes de leer todo el body (streaming, gRPC client-stream), el EOF posterior arranca `timeout_ms` y corta la respuesta. Ningún test lo ve.
  - M3: el plazo vencido en la espera entre reintentos después de una falla deja de contar como falla.
  - M7: el borde "restante = 0" de CA-13.6.
  - M12: el `GetBody` envuelto (reenvío por conexión vieja) no tiene test.
  - Todos los `TestC12_*` usan RoundTrippers falsos: que `http.Transport` lea el body hasta el EOF, de lo que depende T-94, no lo prueba ningún test con el transport real (propuesto en `real_test.go`).
  - Bajos: M22 (todo 5xx con body cierra la conexión) y M23 (`reason="deadline"` de B-38) sobreviven; `breaker_test.go:347` debilitó la aserción del ejector; `TestC12_HangingUpstreamOpensWithTheDefaults` no verifica los 3 intentos y sus esperas; falta la línea `request` única en el camino de B-39; `TestC10_T11_RefusedConnection…` usa un puerto liberado y un `SetReadDeadline` real. Todo en H-112.
- **Seguridad (`auditor-seguridad`):** sin Críticos ni Altos. `govulncheck`: ninguna vulnerabilidad; sin secretos en el código ni en el historial. No pudo correr sus PoCs.
  - Medio: `InjectUserHeaders` no pasa los valores por `validHeader`, y `outcome` cuenta como falla cualquier error del transport, incluso uno local antes del dial. Un claim con un carácter de control (si el IdP deja que el usuario lo influya) abre el circuito y expulsa instancias sanas. Confirmé la parte de la stdlib; el resto, por lectura (H-111).
  - Bajo: `earlyCloseBody` lanza una goroutine por `Close` con el body pendiente, también en el camino exitoso (H-114). Un handshake WebSocket con body atrasa el inicio de `timeout_ms` hasta el `ReadTimeout` (H-116).
- **Rendimiento (`auditor-rendimiento`):** no pudo compilar en su entorno (solo lectura); análisis estático.
  - Alto: el mismo de H-109, desde la operación: una instancia que no responde sigue en rotación para los POST/PUT, y cada uno tarda el plazo entero.
  - Medio-Bajo: `sentBody` oculta el `bytes.Reader` del body guardado, así que `net/http` ya no manda headers y body en un solo write (`FlushHeaders`): un write y un segmento TCP más por intento con reintento. Propone arrancar el timer con `httptrace.WroteRequest` (T-94 lo descartó porque los fakes de los tests no lo disparan) (H-115).
  - Bajo: `Close` repetido en `earlyCloseBody` (H-114); de 1 a 5 allocs más por request, estimado (H-115); `Expect: 100-continue` suma hasta 1 s no cubierto por `timeout_ms` (H-116).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `2c32a5c..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-109 | Alto | Con body, `timeout_ms` no cubre la conexión al upstream. El timer arranca cuando el transport lee el EOF del body (T-94), y el transport conecta antes de leerlo. Si la instancia no acepta la conexión (SYN descartado, partición, TLS colgado), no hay timer por intento: el dial de `DefaultTransport` es de 30 s, más que el plazo de 15 s. Resultado: 1 solo intento, 504 a los 15 s, sin resultado para el breaker (`i == 0`) y sin reporte a la expulsión pasiva (el contexto ya está cancelado), así que la instancia sigue recibiendo POST/PUT. Incumple CA-13.1 ("error de red/timeout → 3 intentos" con body ≤ 1 MB). Antes de C-12 andaba. S-41 no lo cubre: habla de un upstream que no lee el body | `PUT /hang/x` en el compose: 504 a los 15,00 s; `GET`: 502 en 1,05 s. `TestReview_DialHangWithBody`. `transport.go:285-295`, `proxy.go:23` | B-xx: la conexión cuenta en `timeout_ms` como "error de conexión con el upstream" (RN-11): un `DialContext` con timeout `attemptTimeout(r)` en el transport, o arrancar el timer en `ConnectStart` y reiniciarlo en `GotConn`. Test con dial colgado y body (3 intentos, 502, falla y expulsión). Si se prefiere un timeout de conexión distinto de `timeout_ms`, `/cambio` |
| H-110 | Medio | Carrera entre `timeout_ms` y los headers. El callback de `AfterFunc` no mira `h.done`: si dispara mientras `RoundTrip` devuelve la respuesta, `stop` puede dar `fired=false` (o `true` con `err == nil`, que no se mira) y el contexto queda cancelado. La respuesta se usa igual: el cliente recibe 200 con el body cortado (la conexión se aborta), el log dice INFO 200 y el breaker cuenta éxito. Le pasa a cualquier upstream con latencia cercana a `timeout_ms` | `TestV20_HeadersRaceRealTransport`: 197 de 2000 requests con 200 cortado; `TestReview_HeadersAtTheTimeout` (determinista). `transport.go:299-316`, `:330-349` | B-xx: el callback no cancela si `done`; `fired` se marca bajo el mismo lock antes de cancelar; si `stop` encuentra el timer ya disparado (`Stop` da `false`) aunque `err == nil`, se cierra `resp` y se trata como timeout. Test con el transport real (el de §3, con una aserción) |
| H-111 | Medio | Un dato del cliente puede contar como falla del upstream. `InjectUserHeaders` pone `sub` y los scopes del JWT (o el nombre de la API key) sin `validHeader`, a diferencia de `AddRequestHeader`. Con un carácter de control, `http.Transport` falla antes de conectar, y `outcome` (`err != nil` → `Failure`) y `report` lo cuentan contra el servicio y la instancia: unas pocas requests con ese token abren el circuito y expulsan instancias sanas. RN-11 dice "error de conexión con el upstream", no cualquier error | stdlib confirmada (`invalid header field value` antes del dial); el resto, por lectura. `filters.go:34-38`, `transport.go:207`, `:375` | B-xx: validar en `InjectUserHeaders` (400 o 401 si el valor es inválido, sin llamar al upstream) y que un error del transport antes de conectar sea sin resultado y no se reporte al ejector. Test por tabla de `outcome` |
| H-112 | Medio | Huecos de test de B-38, B-39 y T-94. Sobreviven M3 (plazo después de una falla deja de ser falla; CA-14.5, RN-11), M7 (borde "restante = 0" de CA-13.6), M11 (el EOF después de los headers arranca `timeout_ms` y corta la respuesta; streaming y gRPC) y M12 (`GetBody` envuelto). Ningún test de T-94 usa el `http.Transport` real. Bajos: M22, M23, la aserción del ejector debilitada en `breaker_test.go:347`, los 3 intentos de `TestC12_HangingUpstreamOpensWithTheDefaults`, la línea `request` en el camino de B-39, y la red real en `TestC10_T11_RefusedConnection…` | Mutaciones en `scratchpad/v20/tests/` (M3, M7, M11 y M12 en verde con la suite; M3, M7 y M11 en rojo con los tests propuestos) | Sumar `proposed_test.go` y `real_test.go` (M3, M7, M11, transport real) con H-109 y H-110 en la v1.0; M12 con H-109; los Bajos en la v1.1 con H-105 |
| H-113 | Bajo | Sin body, el timer arranca antes del `RoundTrip`, así que el dial y el TLS entran en `timeout_ms`. CA-13.7, `03-arquitectura.md:476` y D-27 dicen "desde que le envió los headers". El código es más estricto; lo anota la nota de T-94, pero no los documentos | `transport.go:285-286` | Al resolver H-109, alinear CA-13.7 y D-27 con el código como corrección de detalle (la conexión cuenta en `timeout_ms`, con o sin body) |
| H-114 | Bajo | `earlyCloseBody.Close` no tiene guarda de "ya cerrado": con el body pendiente, cada `Close` (el del transport y el de `ReverseProxy`) lanza una goroutine, también en el camino exitoso. Quedan vivas hasta el `ReadTimeout` (10 s). El apagado espera esas conexiones: 10,4 s con un cliente que no manda el resto del body, dentro de la gracia de 15 s | Compose (§3); `proxy.go:158-164`; lectura de la stdlib | `atomic.Bool` con `CompareAndSwap` para lanzar una sola goroutine. v1.1 |
| H-115 | Bajo | Costo de T-94 sin medir: `sentBody` oculta el `bytes.Reader` del body guardado y `net/http` deja de mandar headers y body en un solo write (un write y un segmento TCP más por intento con reintento); de 1 a 5 allocs más por request (estimado) | Auditor de rendimiento, por lectura (`net/http/transfer.go:107`, `transport.go:288`) | Medir con un benchmark de handler (GET, POST streaming, POST con reintento) contra `2c32a5c` y contar writes por conexión. Si se confirma, arrancar el timer con `httptrace.WroteRequest`. v1.1, con H-91 |
| H-116 | Bajo | Dos esperas no cubiertas por `timeout_ms`: un handshake WebSocket con body atrasa el inicio del timer hasta el `ReadTimeout` (ocupa el lugar del probe hasta 10 s, como S-40), y con `Expect: 100-continue` el transport espera hasta 1 s antes de mandar el body | Auditores de seguridad y rendimiento, por lectura (`websocket.go:34-36`) | 400 a un handshake WebSocket con body; medir `Expect: 100-continue`. v1.1 |
| H-117 | Bajo | `bodyPending` depende de que `ReverseProxy` le pase `outreq` al `ErrorHandler` en los errores del transport, y el comentario no lo dice; `deadline` nombra tres cosas distintas en `transport.go` | Revisor, `proxy.go:138-148`, `transport.go:90`, `:138` | Comentario y renombrar la closure a `deadlineErr`, solo si se toca ese código |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-100 | — | Cerrado por T-94 (C-12): la PoC da 200 con el circuito cerrado y el POST chunked de 3 s con `timeout_ms` 1000 da 200 en el compose |
| H-101 | — | Cerrado por B-38 (`TestCA_13_6_NoAttemptWhenNothingIsLeft`). Queda el borde exacto sin test (M7, H-112) |
| H-102 | — | Cerrado por B-39: 503 en 0,00 s con `latency_ms` 0 y probe chunked contra `echo:9` con 502 al instante y el circuito reabierto (§3). Queda H-114 |
| H-105 | Medio | Parcial: M1 y M2 mueren (T-91 en la v1.0) y M3 de la decimonovena (`Connection: close` sin body) muere con `TestC10_T06_NoBodyKeepsTheConnection`. El resto va a la v1.1, con H-112 |
| H-107 | Bajo | El doc se corrigió en la arquitectura v2.2; el doble recorrido de headers sigue para la v1.1 |
| H-103, H-104, H-106, H-108 | Bajo | Siguen; van a la v1.1 |
| H-99 | Bajo | Parcial; sigue `PatternShape` en el registro |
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
**NO APTO**: hay 2 ❌ (CA-13.1 por H-109 y CA-13.7 por H-110) y 1 Alto abierto (H-109).
- **Lo que se cerró:** H-100 (T-94), H-101 (B-38) y H-102 (B-39), confirmados contra el compose. CA-13.6 vuelve a ✅.
- **Alto, nuevo:** H-109. T-94 movió el inicio de `timeout_ms` al fin del body, y con eso la conexión al upstream quedó sin timeout por intento cuando hay body. Es una regresión de CA-13.1, de la expulsión pasiva y del breaker frente a una instancia que no acepta conexiones.
- **❌ por un bug, nuevo:** CA-13.7 (H-110), la carrera del timer de headers.
- **Medios para la v1.0 (propuesta):** H-111 (un error local del transport cuenta como falla) y la parte de H-112 que cubre M3, M7, M11 y el transport real.
- **Para la v1.1:** H-113 (con H-109, como detalle de doc), H-114 a H-116, H-117 y los Bajos de H-112.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-109 + H-113 | Alto / Bajo (❌ de CA-13.1) | B-40 (v1.0): el tiempo de conexión cuenta dentro de `timeout_ms`, con o sin body, y un timeout de conexión es falla del upstream (suma al breaker y a la expulsión pasiva). CA-13.7 y D-27 se alinean como detalle |
| H-110 | Medio (❌ de CA-13.7) | B-41 (v1.0) |
| H-111 | Medio | B-42 (v1.0) |
| H-112 (M3, M7, M11, M12, M23, transport real) | Medio | Dentro de B-40 a B-42 |
| Tests de B-40 a B-42 | — | Con el `http.Transport` real contra un servidor de verdad, sin fakes, también los que dejó el revisor de tests |
| H-114 a H-117 y el resto de H-112 | Bajo | v1.1 |

Para volver a APTO: B-40, B-41 y B-42 hechas, y una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Siguen: revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a); el requisito de S-39 (upstreams con el override de método desactivado, H-89); revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97).
- Se levanta la de la decimonovena (rate limit en las rutas `none` con body y `timeout_ms` holgado): T-94 cierra H-100.
- Se suma, hasta resolver H-109: `health_fail_threshold` bajo en los servicios con POST/PUT críticos, porque el health poller es lo único que saca de rotación una instancia que no acepta conexiones.
