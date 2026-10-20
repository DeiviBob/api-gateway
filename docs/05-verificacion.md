# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-20
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, B-01 a B-42): HU-01 a HU-33, RN y RNF que aplican · Spec v2.2 · Última tarea incluida: B-42

Vigesimoprimera verificación. Lo nuevo desde la vigésima (`acf0add`) son B-40 (la conexión cuenta en `timeout_ms`, con o sin body), B-41 (carrera del timer con los headers) y B-42 (identidad que no puede ir en un header: 401; error local del transport sin resultado). La vigésima (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 361 tests de primer nivel pasan / 0 fallan (503 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 477 pasan / 0 fallan (649 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 510 848 bytes (límite 20 MB) |
| Benchmark | handler completo, HEAD contra `acf0add` (auditor de rendimiento) | +4 allocs por intento en GET y +5 en POST; ns/op dentro del ruido (H-124) |

Notas del entorno:
- `make build` sigue fallando en el sandbox en `go mod download` (H-47). Se construyó como antes, sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`; la imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1, 03.3, 03.5 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | |
| CA-03.2, CA-03.4 | `TestCA_03_4_ConnectTimeoutRetriesOnTheOtherInstance`, `TestRN_11_*`, manual §3 | ✅ | H-109 cerrado (B-40). Con `Expect: 100-continue`, una instancia sana se expulsa (H-118, se cuenta en CA-14.5) |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | `errLocal` en el handshake cuenta como `reason="connection"` (H-120) |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4, CA-07.5 | `TestCA_07_4_*`, `TestCA_07_5_*` | ✅ | Siguen H-84 y H-85 |
| CA-07.6, CA-07.7 | `TestCA_07_6_*`, `TestCA_07_7_*` | ✅ | Siguen H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `touch_integration_test.go` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1, 11.3, 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-11.2 | `TestCA_11_1_IdentityThatCannotBeAHeaderIs401`, manual §3 | ✅ | H-111 cerrado (B-42): 401 sin llamar al upstream. Un scope con espacio se parte en dos del lado del upstream (H-122). El test lleva el número de CA-11.1 (H-123) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 | `TestCA_13_1_ConnectTimeoutIsRetriedWithABody`, manual §3 | ✅ | H-109 cerrado (B-40): `PUT` con body contra una instancia que no acepta la conexión, 502 en 1,06 s (antes 504 a los 15 s) |
| CA-13.2 a 13.5, 13.8 a 13.10, RN-10 | `retry_test.go` | ✅ | |
| CA-13.6 | `TestCA_13_6_*`, `TestCA_13_6_NoAttemptWithExactlyNothingLeft` | ✅ | M7 y M23 de H-112 cerrados |
| CA-13.7 | `TestCA_13_7_*` (4), `TestRev_ExpectContinueIsNotTheUpstreamsFailure` (revisor), manual §3 | ❌ | H-110 y H-113 cerrados (B-40, B-41). Pero con `Expect: 100-continue`, la espera del `100 Continue` (hasta 1 s) cuenta en `timeout_ms`, y CA-13.7 dice que no cubre el envío del body (H-118, regresión de B-40) |
| CA-14.1 a 14.4 | `TestC10_T*`, manual §3 | ✅ | |
| CA-14.5, RN-11 | `TestCA_14_5_*`, `TestRN_11_*`, `TestRev_ExpectContinue…`, manual §3 | ❌ | H-111 cerrado. Con el upstream sano, 5 `PUT` con `Expect: 100-continue` y `timeout_ms` 300 abren el circuito y expulsan la instancia (H-118). `errLocal` cubre solo lo anterior a `GetConn` (H-121) |
| CA-14.6, CA-14.7 | `breaker_test.go` | ✅ | |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` sigue frágil (H-106) |
| CA-16.1 a 16.13 | `TestCA_16_*`, `register_limits_integration_test.go`, `conflict_*` | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-16.14 | `TestCA_16_14_*`, `TestCA_17_9_*` | ✅ | |
| CA-17.1 a 17.6, 17.8 | `discovery_test.go`, `sync_integration_test.go` | ✅ | |
| CA-17.7 | `TestCA_17_7_*` | ✅ | Sigue H-97 |
| CA-17.9 | `TestCA_17_9_*` | ✅ | |
| CA-18.1 a 18.10 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | H-38: decidido por el usuario (opción 1); lo cierran B-44 y B-45 |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | Sigue H-114 |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go`, manual §3 | ✅ | El 200 cortado de H-110 ya no existe |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | `reason="deadline"` con test (M23). Ver H-120 |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió. Siguen H-74 y H-91; H-124 |
| RNF-04 | T-87 | ✅ | Sigue el resto de H-64 |
| RNF-06 | `shutdown_test.go` | ✅ | Ver H-114 |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 47 ✅ · 2 ❌ · 2 ⚠️.
- Los ❌ son CA-13.7 y CA-14.5/RN-11, los dos por H-118, nuevo y que viene de B-40.
- Los ⚠️ son CA-23.1/RN-14 (decisión del usuario) y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose (`gateway`, `echo`, `postgres`, `redis` y `prometheus`) con secretos de prueba (`openssl rand -hex 32`), y un upstream en el host (`scratchpad/v21/manual/nocontinue.py`, `host.docker.internal:3000`) que lee el body por `Content-Length` sin mandar `100 Continue`, como permite RFC 9110 §10.1.1, y contesta 200 al instante. Servicios creados con `ADMIN_TOKEN`:
- `nc` (`cb_max_failures 5`, `cb_cooldown_seconds 30`): ruta `/nc/u` (`none`, `GET`/`PUT`, `retry_count 2`, `timeout_ms 300`) y `/nc/me` (`jwt`, `InjectUserHeaders`, `retry_count 0`).
- `hang`: ruta `/hang/x` (`GET`, `PUT`, `retry_count 2`, `timeout_ms 300`) con la instancia `http://10.255.255.1:8080`, que no responde al SYN.

Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090) | 200 | ✅ |
| `GET /hang/x` (CA-13.1, sin body) | 3 intentos de 300 ms; 502 en ~1 s | ✅ 502 en 1,06 s |
| `PUT /hang/x` con body de 10 bytes (CA-13.1, B-40) | 3 intentos; 502 en ~1 s | ✅ 502 en 1,06 s (en la vigésima, 504 a los 15 s) |
| `PUT /nc/u` con body de 10 bytes, sin `Expect` | 200 | ✅ 200 en 0,002 s |
| `PUT /nc/u` con `Expect: 100-continue` ×6 (CA-13.7, CA-14.5) | 200 ×6; circuito cerrado | ❌ 502 ×5 (1,06 s cada una) y 503; `gateway_circuit_breaker_state{service="nc"} 1`, `upstream_errors_total{reason="timeout"}` 15. El upstream recibió y procesó los 15 `PUT` (H-118) |
| `GET /nc/u` justo después | 200 | ❌ 503 (circuito abierto por el paso anterior) |
| `GET /nc/me` con JWT HS256 real: `sub` con `\n`, `scopes` con `\r`, `scope` con `\x00` (×6 cada uno, B-42) | 401 sin llamar al upstream; circuito cerrado | ✅ 401 ×18; ninguna llegó al upstream; estado 0 |
| `GET /nc/me` con `sub` `a\tb` y con `sub` `u1` (×6 cada uno) | 200 con `X-User-ID` | ✅ 200 ×12; el upstream recibió `X-User-ID: u1` |

Además, en proceso (vía `-overlay`):
- `TestRev_ExpectContinueIsNotTheUpstreamsFailure` (revisor, `scratchpad/v21/revisor/`): pool real y upstream que no manda 100, `retry_count 0`, `timeout_ms` 300. En HEAD: 5 × 502 a los 300 ms, breaker abierto e instancia expulsada. Con el `transport.go` de `acf0add` (`overlay_old.json`): 5 × 200, breaker cerrado. Lo confirmé yo. La PoC del auditor de seguridad (`scratchpad/v21/seguridad/`) da lo mismo con `retry_count 2`.

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo marcado como confirmado, con las pruebas de §3.
- **General (`revisor`):**
  - B-40, B-41 y B-42 hacen lo que dicen; `go test -race ./internal/gateway/...` y 8 corridas seguidas de `realnet_test.go` en verde.
  - Alto: con `Expect: 100-continue`, el transport espera el 100 hasta 1 s (`ExpectContinueTimeout` de `DefaultTransport.Clone()`) antes de leer el body, y el timer de B-40 corre sin pausa. Un upstream que no manda 100 falla en cada intento si `timeout_ms` < 1000. En `acf0add` no pasaba. Confirmado en proceso y en el compose (H-118).
  - Bajo: un reenvío por `GetBody` después de un body leído a medias deja el dial nuevo sin `timeout_ms`, porque el timer quedó en pausa (H-119, por lectura de net/http).
  - Bajo: el handshake WebSocket cuenta `errLocal` como `reason="connection"` (H-120, por lectura; hoy casi inalcanzable por `sendable`).
  - Bajo: el doc comment de `bodyUpstream` quedó encima de `stallingUpstream` (`breaker_test.go:258-262`), y el test de CA-11.2 se llama `TestCA_11_1_…` (H-123).
- **Tests (`revisor-tests`):** 25 mutaciones sobre B-40 a B-42 (`scratchpad/v21/tests/mut/`), 19 mueren. Los 10 tests de `realnet_test.go` con `-race -count=15` y con hasta 12 binarios en paralelo en 4 CPU: cero fallas (en la carrera de B-41, el lado "200 entera" baja a 94 de 1200 con la máquina saturada; alcanza).
  - Alto: el mismo de H-118, sin test. `TestProbe_ExpectContinueWaitIsNotTimeout` (`scratchpad/v21/tests/probe/`) falla en HEAD y pasa en `acf0add`; lo corrí yo. `TestProbe_ExpectReachesUpstreamThroughRealServer` confirma que `Expect` pasa por el servidor público real.
  - Medio: sobreviven A3 (`sendable` sin mirar si la ruta tiene `InjectUserHeaders`: rechazaría con 401 tokens válidos en las demás rutas) y M1 (`errLocal` reintentado y contado en métricas: `TestRN_11_…` usa `retry_count` 0). Sus tests propuestos pasan hoy; los corrí yo (H-125).
  - Bajo: A5 (el texto `invalid token` no se mira), el `reason` de un timeout de conexión sin test (CA-29.4), M7 y M16 (un `cancel` y un `Close` que faltan, fugas sin test), el `Sleep` de 50 ms de `TestCA_13_6_NoAttempt…` y el puerto `127.0.0.1:1` de `TestRN_11_…`, y el dial TCP sin respuesta no cubierto (solo TLS colgado) (H-126).
  - Bien: un `RST_STREAM` en una conexión h2 reusada cuenta como falla y expulsa (`errLocal` no lo tapa).
- **Seguridad (`auditor-seguridad`):** `govulncheck`: ninguna vulnerabilidad; sin secretos en el diff ni en el historial (el secreto HS256 de `realnet_test.go:314` es de prueba).
  - Alto: el mismo de H-118, desde el ataque: `Expect` no es hop-by-hop y `Rewrite` no lo saca; cualquier cliente, incluso en rutas `none`, tumba un servicio durante `cb_cooldown_seconds` y saca sus instancias de rotación con 5 requests.
  - B-41 y B-42 sin vías nuevas: ningún header del cliente provoca `errLocal`; `GetConn` también se dispara con conexiones h2 cacheadas.
  - Bajo: `errLocal` cubre solo lo anterior a `GetConn`; un `EMFILE`/`EADDRNOTAVAIL` del propio gateway al conectar, o `errRequestHeaderListSize` con un upstream h2, siguen contando contra la instancia (H-121, por lectura).
  - Bajo: un scope con espacio (`["read admin"]`) es uno para el gateway y dos para el upstream, que lee `X-User-Scopes: read admin` (H-122; anterior a B-42; lo confirmé por lectura en `filters.go:38`).
- **Rendimiento (`auditor-rendimiento`):** midió esta vez, con benchmarks del handler en copias de HEAD y `acf0add` (`scratchpad/v21/rendimiento/`). Sin hallazgos bloqueantes ni fugas (500 POST correctos y 40 con el timer disparado: las goroutines vuelven a la base).
  - Bajos, todos en H-124: un segundo `httptrace.WithClientTrace` por intento (~3 allocs); dos timers por intento con body (`Reset` en vez de un `AfterFunc` nuevo); `strings.Join` de los scopes dos veces (`sendable` y `applyFilters`); y la conexión que se cierra en vez de volver al pool en la carrera de B-41 (despreciable).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `acf0add..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-118 | Alto | Regresión de B-40: con `Expect: 100-continue`, un upstream sano falla. `Expect` no es hop-by-hop y `Rewrite` lo reenvía; `http.Transport` manda los headers y espera el `100 Continue` hasta `ExpectContinueTimeout` (1 s) antes de leer el body. B-40 arranca `timeout_ms` al empezar el intento y lo pausa recién en la primera lectura del body, así que esa espera cuenta. Un upstream que no manda 100 (RFC 9110 §10.1.1 lo permite) da timeout en cada intento con `timeout_ms` < 1000: reintento, `Failure` y error de la instancia. Un cliente cualquiera, incluso en rutas `none`, abre el circuito y expulsa instancias con 5 requests. El upstream además procesa cada intento (el `PUT` le llega entero). Incumple CA-13.7 (no cubre el envío del body), CA-14.5 y S-41 (con el upstream sano, el cliente no provoca fallas). En `acf0add` no pasaba (era parte de H-116, Bajo) | Compose §3: 5 × 502 y circuito abierto. `TestRev_ExpectContinueIsNotTheUpstreamsFailure` (HEAD rojo, `acf0add` verde) y la PoC de seguridad. `transport.go:290`, `:397-401`, `proxy.go:23`, `proxy.go:56-77` | B-xx: quitar `Expect` en `Rewrite` (`pr.Out.Header.Del("Expect")`, como nginx; el server del gateway ya le contesta 100 al cliente cuando el transport lee el body) o, si se quiere conservar, pausar el timer en `WroteHeaders` cuando la request lleva `Expect`. Test con el pool real y un upstream que no manda 100: 200, circuito cerrado, instancia en rotación |
| H-119 | Bajo | Si el transport empezó a leer el body (el timer queda en pausa) y la conexión reusada se cae con un error que net/http reintenta, el `GetBody` arma un `sentBody` nuevo con el timer todavía en pausa: el dial nuevo queda cubierto solo por el plazo, sin resultado, como el B-40 original. Raro: pide un body ≤ 1 MB que no entre en los buffers del socket | Revisor, por lectura (`transport.go:296-300`, `rewindBody` de net/http) | En el wrapper de `GetBody`, `timeout.start()` antes de devolver. v1.1 |
| H-120 | Bajo | `webSocket` usa `failReason(resp, err)`, que da `connection` para un `errLocal`: sube `gateway_upstream_errors_total{reason="connection"}`, contra lo que dice B-42. Hoy casi inalcanzable (el 401 de `sendable` lo ataja) | Revisor, por lectura (`websocket.go:41`) | `&& !errors.Is(err, errLocal)`. v1.1 |
| H-121 | Bajo | `errLocal` cubre solo los errores anteriores a `GetConn`. Un error local posterior cuenta contra la instancia en todos los servicios: `EMFILE`/`EADDRNOTAVAIL` con FDs o puertos agotados, o `errRequestHeaderListSize` con un upstream h2 cuyo `SETTINGS_MAX_HEADER_LIST_SIZE` sea menor que los headers que acepta el puerto público | Auditor de seguridad, por lectura (`transport.go:288`, `:319-321`) | Tratar esos errores como `errLocal`; evaluar `MaxConnsPerHost`. v1.1 |
| H-122 | Bajo | `X-User-Scopes` une los scopes con espacio sin rechazar los que lo contienen: con `"scopes": ["read admin"]`, el gateway ve un scope (no pasa una ruta que exige `admin`) y el upstream lee dos. Solo explotable si el IdP deja que el usuario influya en los valores. Anterior a B-42 | Auditor de seguridad; lo confirmé por lectura (`filters.go:38`, `jwt.go:73`) | 401 `invalid token` si un scope tiene espacios, en `sendable` o en `jwt.go`. v1.1 |
| H-123 | Bajo | Trazabilidad: el doc comment de `bodyUpstream` quedó encima de `stallingUpstream` (`breaker_test.go:258-262`), y el test de CA-11.2 se llama `TestCA_11_1_IdentityThatCannotBeAHeaderIs401` | Revisor | Mover el comentario y renombrar el test a `TestCA_11_2_…`. v1.1, o con la tarea de H-118 si toca esos archivos |
| H-125 | Medio | Huecos de test de B-42: sobreviven A3 (quitar el chequeo del filtro en `sendable`: las rutas sin `InjectUserHeaders` rechazarían identidades que hoy aceptan) y M1 (`errLocal` reintentado y contado en `gateway_upstream_errors_total` y `gateway_retries_total`, CA-29.x) | Mutaciones del revisor de tests; `TestProbe_NoInjectUserHeadersAcceptsAnyIdentity` y `TestProbe_LocalErrorWithRetriesIsNotRetried` pasan hoy y matan A3 y M1 | Sumar los dos tests con la tarea de H-118 |
| H-126 | Bajo | Más huecos de test: A5 (texto del 401), `reason` del timeout de conexión (CA-29.4; hoy `timeout`, y CA-13.7 lo llama error de conexión: fijar cuál), M7 y M16 (fugas de `cancel` y `Body.Close` sin test; `goleak` o contar conexiones), `Sleep` de 50 ms en `TestCA_13_6_NoAttemptWithExactlyNothingLeft:434`, puerto `127.0.0.1:1` en `TestRN_11_…:364`, y sin caso de dial TCP sin respuesta | Revisor de tests (`scratchpad/v21/tests/`) | v1.1, con el resto de H-112 |
| H-124 | Bajo | B-40 a B-42 suman 4 allocs por intento en GET y 5 en POST (ns/op dentro del ruido): un segundo `ClientTrace` por intento, dos timers por intento con body y el `Join` de los scopes dos veces. En la carrera de B-41, la conexión se cierra en vez de volver al pool | Auditor de rendimiento, medido contra `acf0add` (`scratchpad/v21/rendimiento/`) | Un solo `ClientTrace` en `attempts`, `Reset` del timer en el EOF y validar los scopes uno por uno. v1.1, con H-91 y H-115 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-109 | — | Cerrado por B-40: `PUT /hang/x` con body, 502 en 1,06 s en el compose (§3) |
| H-110 | — | Cerrado por B-41 (`TestCA_13_7_HeadersAtTheTimeoutAreNeverCut`, transport real) |
| H-111 | — | Cerrado por B-42: 401 sin llamar al upstream y circuito cerrado en el compose (§3). Quedan H-121 y H-122 |
| H-113 | — | Cerrado: CA-13.7 y D-27 alineados con el código (B-40) |
| H-112 | Bajo | M3, M7, M11, M12, M23 y el transport real cerrados (B-40 a B-42). El resto (M22, la aserción del ejector de `breaker_test.go:347`, los 3 intentos de `TestC12_HangingUpstreamOpensWithTheDefaults`, la línea `request` en el camino de B-39 y la red real de `TestC10_T11_…`) va a la v1.1 |
| H-116 | Bajo | La parte de `Expect: 100-continue` pasa a H-118. Sigue la del handshake WebSocket con body; v1.1 |
| H-114, H-115, H-117 | Bajo | Siguen; van a la v1.1 |
| H-105 | Medio | Parcial; el resto va a la v1.1, con H-112 |
| H-103, H-104, H-106, H-107, H-108 | Bajo | Siguen; van a la v1.1 |
| H-99 | Bajo | Parcial; sigue `PatternShape` en el registro |
| H-89 | Medio | Riesgo aceptado por el usuario y anotado en S-39 |
| H-97, H-98 | Bajo/Medio | Siguen; van a la v1.1 |
| H-91, H-92, H-93, H-94 a | Medio/Bajo | Siguen; van a la v1.1 |
| H-82, H-83, H-84, H-85, H-86 a–e | Medio/Bajo | Siguen; van a la v1.1 |
| H-73, H-74 | Medio | Siguen; van con H-84 a la v1.1 |
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37 a H-39, H-42, H-43, H-46 | Medio | Siguen. H-38: decidido (B-44, B-45, T-95). H-46 espera la decisión del usuario |
| H-05, H-06, H-10, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 2 ❌ (CA-13.7 y CA-14.5/RN-11, los dos por H-118) y 1 Alto abierto (H-118).
- **Lo que se cerró:** H-109 (B-40), H-110 (B-41), H-111 (B-42) y H-113, y los huecos de test de H-112 que iban a la v1.0. CA-13.1 vuelve a ✅, confirmado contra el compose.
- **Alto, nuevo:** H-118. B-40 arranca `timeout_ms` al empezar el intento, y con eso la espera del `100 Continue` quedó adentro: un header del cliente hace fallar a un upstream sano. Es la misma clase de problema que H-100. Lo encontraron por separado el revisor y el auditor de seguridad.
- **Medio, nuevo:** H-125 (A3 y M1 sin test), propuesto para la v1.0 con H-118.
- **Para la v1.1 (propuesta):** H-119 a H-124 y H-126.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-118 | Alto (❌ de CA-13.7 y CA-14.5) | B-43 (v1.0) |
| H-125 | Medio | Tests dentro de B-43 |
| H-126: `reason` del timeout de conexión | Bajo | Dentro de B-43: `reason="connection"`, como dice CA-13.7; `timeout` queda para los headers que no llegan |
| H-119 a H-124 y el resto de H-126 | Bajo | v1.1 |
| H-38 (CA-23.1, RN-14) | Medio | Opción 1: B-44 (recorte de `target` a 128 caracteres con `…`, v1.0), B-45 (auditar toda escritura con status ≥ 400: 4xx `denied`, 5xx `error`, v1.0) y T-95 (retención de `audit_log`, 90 días por defecto, v1.1, bloqueada hasta `/cambio` de RN-14) |

Para volver a APTO: B-43 hecha y una nueva `/verificar`. Con B-44 y B-45, CA-23.1 pasa a ✅.

**Condiciones de entrega** (si se entregara así):
- Siguen: revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a); el requisito de S-39 (upstreams con el override de método desactivado, H-89); revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97).
- Se levanta la de la vigésima (`health_fail_threshold` bajo en los servicios con POST/PUT críticos): B-40 cierra H-109.
- Se suma, hasta resolver H-118: no exponer a internet rutas con body y `timeout_ms` < 1000 delante de upstreams que no mandan `100 Continue`, o quitar `Expect` en un proxy delante del gateway.
