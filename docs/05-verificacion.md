# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-21
> Alcance: toda la v1.0: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, T-96, B-01 a B-51): HU-01 a HU-33, RN y RNF que aplican · Spec v2.3 · Última tarea incluida: B-51 (`main` `84f9cf4`, PR [DeiviBob/api-gateway#19](https://github.com/DeiviBob/api-gateway/pull/19))

Vigesimoquinta verificación, candidata a la 1.0.0. Lo nuevo desde la vigesimocuarta: B-50 (`c4b59d5`, go1.27.3) y B-51 (`de7676a`, tope de conexión por intento = `timeout_ms`, con un solo contexto para el dial y el TLS). Corre sobre `main`. La vigesimocuarta (NO APTO por H-152 y H-153) quedó en git.

**Criterio del usuario:** si no hay ❌ ni Críticos o Altos, los Medios y Bajos van a la v1.1 y el resultado es APTO para `/entregar` 1.0.0.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 379 tests de primer nivel pasan / 0 fallan (544 con subtests), 0 salteados |
| Integración | `go test -race -count=1 -tags integration ./...` | 499 pasan / 0 fallan (710 con subtests), 0 salteados |
| Estabilidad | `go test -race -shuffle on -count 5 -run 'RNF_10\|CA_13_7\|CA_05_5\|CA_29_4' ./internal/gateway/` | OK (79,7 s) |
| E2E (sandbox) | `go test -count=1 -tags e2e ./test/e2e/...` (copia vendorizada) | 3 pasan / 1 falla: `TestCA_33_1_*` necesita internet. **En local, por el usuario: PASS** (`TestCA_33_1`, 0,89 s) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK sobre una copia vendorizada (`scratchpad/v25/copy`): imagen de 18 516 480 bytes (límite 20 MB), usuario 65532. En el repo, `go mod download` falla solo por la CA del proxy del sandbox (H-47; en local funciona, según el usuario) |
| Dependencias | `govulncheck ./...` | No vulnerabilities found (H-152 cerrado) |
| Mutaciones | `go test -overlay` sobre `transport.go` (`scratchpad/v25/mut/`) | 1 de 5 muere. Sobreviven M1 (tope = 1 h), M3 (`onlyH1` = false), M4 (`ws := true`) y M5 (sin el `min` en HTTP), también con `-tags integration`. Muere M6 (`min` también en WebSocket) (H-162, H-163) |
| Benchmark | — | No se corrió: `internal/gateway` no tiene benchmarks (H-160, H-166) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `realnet_test.go`, integración | ✅ | |
| CA-04.1 a 04.8 | `TestCA_04_*`, `TestS_06_*` | ✅ | Siguen H-142, H-144 a H-146 |
| CA-05.1 a 05.4, 05.6 | `websocket_test.go`, `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`, manual §3 | ✅ | Siguen H-120 y H-156. El test de WebSocket no mira el cuerpo ni el breaker de CA-05.4 (H-165) |
| CA-05.5 | `TestCA_05_5_*`, PoC del revisor | ✅ | El código cumple (PoC contra un upstream con h2: 101), pero ningún test del repo detecta que `attempt()` deje de pedir HTTP/1.1 (H-163) |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4 a 07.7 | `TestCA_07_*` | ✅ | Siguen H-84, H-85, H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_*` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Siguen H-77 y H-122 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.5, 13.8 a 13.10, RN-10 | `retry_test.go`, `realnet_test.go` | ✅ | |
| CA-13.6 | `TestCA_13_6_*`, PoC `TestV25_DeadlineVsConnectLimitRace`, manual §3 | ❌ | **H-161.** Con `timeout_ms` mayor que lo que queda del plazo y un upstream que no completa el TLS, el tope de conexión (`min(timeout_ms, restante)`) vence en el mismo instante que el plazo y le gana una parte de las veces: 502 `upstream unavailable` con `reason="connection"`, falla del breaker y error de la instancia, en vez de 504 `gateway timeout` sin resultado. En el compose, 31 de 100 |
| CA-13.7 en HTTP | `TestCA_13_7_*`, `TestCA_29_4_HandshakePastTenSeconds…` | ✅ | El tope por intento que fija `attempt()` no tiene test que lo distinga de uno mayor (H-162) |
| CA-13.7 en WebSocket | `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`, manual §3 | ✅ | **H-153 cerrado (B-51):** con `timeout_ms` 6000 y plazo 3000, 502 a los 6,00 s |
| CA-14.1 a 14.7, RN-11 | `TestC10_T*`, `breaker_test.go`, `TestCA_14_5_*`, `TestRN_11_*` | ✅ | Salvo la falla de más que cuenta H-161 |
| CA-15.1 a 15.8 | `poller_test.go`, integración, manual §3 | ✅ | En el compose el servicio mudo se desactivó por health al 3.er fallo. `TestCA_15_5_*` sigue frágil (H-106) |
| CA-16.1 a 16.14 | `TestCA_16_*`, integración | ✅ | Siguen H-13, H-73, H-75 a y H-84 |
| CA-17.1 a 17.9 | `discovery_test.go`, `sync_integration_test.go`, `TestCA_17_*` | ✅ | Sigue H-97 |
| CA-18.1 a 18.10, S-04 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | Sigue H-132 |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, CA-23.2, RN-14 | `TestCA_23_1_*`, `TestCA_23_2_*` | ✅ | |
| CA-23.3 a 23.5 | `audit_integration_test.go` | ✅ | Siguen H-143 y H-147 |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | Sigue H-114 |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | Sigue H-133 |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, `TestCA_29_4_*` | ✅ | Salvo el `reason="connection"` de más de H-161 |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Siguen H-39 y H-157 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` en local (usuario, sobre la v1.0) | ✅ | Imagen de 18,5 MB |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió |
| RNF-04, RNF-06, RNF-07 | T-87, `shutdown_test.go`, `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_*`, manual §3 | ✅ | En HTTP los descriptores vuelven a la base al vencer el plazo. Un handshake WebSocket abandonado retiene su socket hasta `timeout_ms` (H-164) |

**Resumen:** 50 ✅ · 1 ❌ (CA-13.6) · 0 ⚠️.

## 3. Prueba manual
**En el sandbox:** compose (`gateway`, `echo`, `postgres`, `redis`, `prometheus`) desde la copia vendorizada, con secretos de prueba (`openssl rand -hex 32`) y `REQUEST_DEADLINE_MS=3000`. En el host: `scratchpad/v25/manual/mute.py` (`:9443`, acepta TCP y nunca contesta) y un `openapi.json` vacío en `:3000` para registrar el servicio. Servicio `mute` (`cb_max_failures` 1000) con dos rutas manuales a `https://host.docker.internal:9443`, ambas con `timeout_ms` 6000 y `retry_count` 0: `/mute/http` y `/mute/ws`. Descriptores y goroutines de `/metrics`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| Base | — | 17 descriptores, 19 goroutines |
| Handshake WebSocket a `/mute/ws/x` (`timeout_ms` 6000 > plazo 3000) | 502 a los ~6 s (CA-13.7, RN-26; H-153) | ✅ 502 `websocket proxy failed` a los 6,00 s |
| `GET /mute/http/x` (`timeout_ms` 6000 > plazo 3000) | 504 a los 3 s (CA-13.6) | ✅ 504 `gateway timeout` a los 3,00 s |
| 100 `GET /mute/http/x` concurrentes | 100 × 504 a los 3 s, `reason="deadline"` | ❌ 69 × 504 y 31 × 502, todos a los 3,00–3,07 s. Los 31 logean `upstream attempts exhausted: connect timeout: context deadline exceeded` y suman `reason="connection"` (H-161). Repetido: otra vez 69/31 |
| Descriptores después de las 100 | Vuelven a la base | ✅ 218 a los 0,5 s; 19 al terminar |
| 20 handshakes WebSocket abandonados por el cliente a los 0,2 s | — | Descriptores 39 a los 0, 2 y 4 s; 18 a los ~7 s: cada uno vive hasta `timeout_ms` (H-164) |
| Health del servicio mudo | Se desactiva al 3.er fallo (CA-15) | ✅ `service deactivated by health`; las rutas dan 404 hasta reactivarlo con `ADMIN_TOKEN` |

**En proceso**, con `go test -overlay` (los corrí yo):
- `TestV25_DeadlineVsConnectLimitRace` (`scratchpad/v25/race/`): 200 requests concurrentes, `timeout_ms` 6000, plazo 300 ms, upstream mudo. En `84f9cf4`: 51, 13 y 19 × 502 en tres corridas. En `93d8de4` (antes de B-51): 0, 13 y 0. La carrera existía, pero B-51 la volvió la regla bajo carga (H-161).
- `TestReviewerWSOverH2CapableUpstream` (`scratchpad/v25/revisor/`): WebSocket contra un upstream TLS con h2. Pasa en HEAD; con `withConnectLimit(ctx, limit, false)` da 502 y los dos `TestCA_05_5_*` siguen en verde (H-163).
- `TestPoC25_AbandonedWSDialOutlivesDeadline` (`scratchpad/v25/seguridad/`): plazo 1 s, `timeout_ms` 6 s, 20 handshakes cancelados a los 50 ms. El upstream sigue con 20 y 19 conexiones a los ~2 y ~5 s; 0 recién pasados los 6 s (H-164).

**En local, por el usuario:** `TestCA_33_1` PASS (0,89 s).

## 4. Revisión de código
Ningún revisor modificó el repo. Los que no podían ejecutar razonaron las mutaciones leyendo; las corrí yo (§1).
- **General (`revisor`):** B-50 completo (go1.27.3 en `go.mod`, `Dockerfile` con digest y `setup.sh`; el CI toma la de `go.mod`). B-51 cumple CA-13.7 y RN-26 en WebSocket y cierra H-154. El `DialTLSContext` propio hace lo mismo que `net/http` (`ServerName`, `TLSClientConfig` clonado con h2, mínimo TLS 1.2).
  - Medio: el `onlyH1` que pasa `attempt()` no tiene test; lo demostró con una PoC. Confirmado (H-163).
  - Bajos:
    - en HTTP el tope es `min(timeout_ms, restante)`, anotado como supuesto, y no "`timeout_ms`" como decidió el usuario. Es la causa de H-161;
    - el dial WebSocket abandonado vive hasta `timeout_ms` (H-164).
- **Tests (`revisor-tests`):** no pudo ejecutar.
  - Lo califica Alto: el tope por intento de `attempt()` no tiene test que lo detecte. Confirmado con M1 y M5 (§1). Queda Medio (H-162): el código cumple, y ninguna mutación sobreviviente rompe un CA visible, solo alarga la retención de un dial abandonado. Mismo criterio que H-155.
  - Alto en su informe, Medio acá: `onlyH1` sin test de punta a punta. Confirmado con M3 y M4 (H-163).
  - Medio: `LateConnect…` puede pasar sin que haya habido conexión, y es solo de Linux. Medio: el test de fugas no distingue un tope de 100 ms de uno de 1 s, y el `min` no tiene test.
  - Bajos: el test de WebSocket no mira el cuerpo ni el breaker de CA-05.4; `TLSHandshakeTimeout = fallback` sin test; falta WebSocket con `timeout_ms` ≤ 0; ~17 s de guardas de tiempo real (todo en H-165).
- **Seguridad (`auditor-seguridad`):** sin Críticos ni Altos. `govulncheck` limpio. Sin secretos en el código, el historial ni los archivos versionados.
  - Medio: un handshake WebSocket abandonado deja el dial y el TLS vivos hasta `timeout_ms` (≤ 300 s), y como el resultado es `Abandoned` no suma al breaker. Cualquier request con `Upgrade: websocket` cuenta como WebSocket para el tope. Confirmado con su PoC y en el compose (H-164).
  - Bajo: `isWebSocket` y `requiresHTTP1()` de `net/http` deciden distinto con varios valores de `Connection`; hoy `ReverseProxy` lo normaliza (H-167).
- **Rendimiento (`auditor-rendimiento`):** sin Críticos ni Altos; no pudo correr benchmarks.
  - Medio: sin `MaxConnsPerHost`, un dial por request concurrente contra un upstream colgado. Ya es H-157; en WebSocket se agrava (H-164).
  - Bajos: +2 asignaciones por intento (`WithValue` y el boxing de `connectLimit`); `url.Parse(inst)` en cada intento; sin `ClientSessionCache`, cada conexión TLS nueva hace el handshake completo; con `HTTPS_PROXY`, el TLS queda acotado por `TLSHandshakeTimeout` = plazo y no por `timeout_ms` (refuerza H-159); el dial de fondo retiene los valores del contexto de la request (H-166).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `35f8a1b..84f9cf4`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-161 | Alto | ❌ CA-13.6 (y RN-11, CA-29.4). En HTTP, B-51 pone como tope de conexión `min(timeout_ms, restante)`: cuando `timeout_ms` es mayor que lo que queda del plazo, el tope vence en el mismo instante que el plazo. Si el upstream no completó la conexión, a veces gana el tope: 502 `upstream unavailable`, `reason="connection"`, falla del breaker y error de la instancia, en vez de 504 `gateway timeout` sin resultado (C-12). Pasa en el primer intento con `timeout_ms` > plazo (se admite hasta 300 000) y, más seguido, en el último reintento, cuando queda menos plazo que `timeout_ms`. Ya ocurría antes de B-51, pero rara vez; el `min` es un supuesto de B-51, no lo que decidió el usuario | Compose §3: 31 de 100, dos veces. `TestV25_DeadlineVsConnectLimitRace`: 13 a 51 de 200 en HEAD, 0 a 13 en `93d8de4` | B-xx (v1.0). Opciones: (a) que el plazo gane siempre: si el plazo de la request ya venció cuando falla el intento, se clasifica como plazo, cualquiera sea el error (lo más robusto; no depende de tiempos); (b) tope HTTP = `timeout_ms`, como decidió el usuario (el plazo siempre corta antes, pero un dial abandonado vive hasta `timeout_ms`); (c) `min(timeout_ms, restante + margen)`. Test: `TestCA_13_6_DeadlineWinsOverConnectLimit` (200 concurrentes contra un upstream mudo: todos 504, 0 fallas del breaker, `reason="deadline"`) |
| H-162 | Medio | El tope que deja `attempt()` en el contexto no tiene test que lo distinga de uno mayor: sobreviven M1 (1 h) y M5 (sin el `min`). El test de WebSocket da 502 por el timer del intento, no por el tope, y el de fugas tolera hasta 4 s. La nota de B-51 da por muerta "tope del intento ignorado", que solo vale para la mutación en `proxy.go`. El revisor de tests lo califica Alto | §1 (`scratchpad/v25/mut/`) | Unitario sin red: un RoundTripper de borde que guarde `out.Context()` y compruebe el deadline de `connectContext` en WebSocket (> plazo), en HTTP con `timeout_ms` < restante y con `timeout_ms` > restante. Más una guarda de fugas para WebSocket. Corregir la nota |
| H-163 | Medio | El `onlyH1` que pasa `attempt()` no se prueba de punta a punta: con el `DialTLSContext` propio, que `net/http` ya no quite h2 del ALPN depende solo de ese flag. Sobreviven M3 y M4. Un WebSocket contra un upstream TLS con h2 (nginx, envoy) fallaría sin que ningún test lo note | PoC del revisor (`scratchpad/v25/revisor/`): con la mutación, 502 y los `TestCA_05_5_*` en verde | Sumar a `websocket_test.go` el test de la PoC (upstream TLS con `EnableHTTP2`, esperar 101) y un request HTTP al mismo upstream con `ProtoMajor == 2` |
| H-164 | Medio | Un handshake WebSocket abandonado por el cliente retiene el dial y el TLS hasta `timeout_ms` (≤ 300 s; antes de B-51, ≤ 2 × plazo), y no suma al breaker (`Abandoned`). Basta `Upgrade: websocket` en cualquier ruta. Lo permiten RN-26 y la opción (b) de B-51 | PoC del auditor de seguridad; compose §3 (20 abandonados: 39 descriptores hasta los ~6 s) | v1.1, con H-156 y H-157: cortar el dial cuando el intento termina sin conexión, o un tope de respaldo para el dial abandonado, o `MaxConnsPerHost`. Mientras tanto, condición de entrega |
| H-165 | Bajo | Más huecos de test de B-51: `LateConnect…` es solo de Linux y puede pasar sin que haya habido conexión (no mira `ConnectDone`); el test de WebSocket no mira el cuerpo `websocket proxy failed` ni el breaker de CA-05.4; `TLSHandshakeTimeout = fallback` sin test; falta WebSocket con `timeout_ms` ≤ 0; ~17 s de guardas de tiempo real | Revisor de tests | v1.1, salvo lo que entre con la tarea de H-161 |
| H-166 | Bajo | Rendimiento por leer: +2 asignaciones por intento; `url.Parse(inst)` en cada intento; sin `ClientSessionCache` (cada conexión TLS nueva hace el handshake completo); el dial de fondo retiene el contexto de la request. Sin benchmark del pipeline | Auditor de rendimiento | v1.1: `BenchmarkAttempt` con `-benchmem` como línea base y después decidir |
| H-167 | Bajo | `isWebSocket` y `requiresHTTP1()` de `net/http` pueden decidir distinto con varios valores de `Connection`. Hoy no se aprovecha porque `ReverseProxy` normaliza el header | Auditor de seguridad (`transport.go:298`) | v1.1: un solo criterio, o un test con la request ya reescrita |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-152 | — | Cerrado por B-50: `govulncheck ./...` limpio con go1.27.3 |
| H-153 | — | Cerrado por B-51: en el compose, WebSocket con `timeout_ms` 6000 y plazo 3000 da 502 a los 6,00 s (§3) |
| H-154 | — | Cerrado por B-51: el dial y el TLS comparten un contexto. Su test es solo de Linux y puede pasar sin probar nada (H-165) |
| H-155 | — | Parcial: el unitario de `connectContext` no depende de Linux. Lo que no cubre `attempt()` pasa a H-162 |
| H-156 a H-160 | Medio/Bajo | Siguen; van a la v1.1. H-164 agrava H-156, y H-159 suma que con proxy el TLS no respeta `timeout_ms` |
| H-141, H-149, H-150 | — | Cerrados (vigesimocuarta) |
| H-151 | Bajo | Parcial: la parte de P03 se cerró con el unitario de B-49. El resto va a la v1.1 |
| H-142 a H-148 | Medio/Bajo | Siguen; van a la v1.1 (H-142 con su `/cambio` de CA-04.8) |
| H-132 a H-136, H-140 | Bajo/Medio | Siguen; van a la v1.1 |
| H-126 | — | La parte del `reason` se cerró con B-43 y B-47. El resto va a la v1.1 |
| H-38 | — | Cerrado (B-44 a B-46). La retención queda en T-95 (v1.1, bloqueada hasta `/cambio` de RN-14) |
| H-119 a H-124 | Bajo/Medio | Siguen; van a la v1.1 |
| H-112, H-114 a H-117 | Bajo | Siguen; van a la v1.1 |
| H-105 | Medio | Parcial; el resto va a la v1.1 |
| H-103, H-104, H-106, H-107, H-108 | Bajo | Siguen; van a la v1.1 |
| H-99 | Bajo | Parcial; sigue `PatternShape` en el registro |
| H-89 | Medio | Riesgo aceptado por el usuario y anotado en S-39 |
| H-97, H-98 | Bajo/Medio | Siguen; van a la v1.1 |
| H-91, H-92, H-93, H-94 a | Medio/Bajo | Siguen; van a la v1.1 |
| H-82, H-83, H-84, H-85, H-86 a–e | Medio/Bajo | Siguen; van a la v1.1 |
| H-73, H-74 | Medio | Siguen; van con H-84 a la v1.1 |
| H-75 a | Medio | Riesgo para la v1.1, por el criterio del usuario |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37, H-39, H-42, H-43, H-46 | Medio | Siguen; van a la v1.1 por el criterio del usuario. El auditor de seguridad volvió a encontrar H-37 (mutex del JWKS) |
| H-05, H-06, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45 | Bajo/Medio | Siguen como estaban. El auditor de seguridad volvió a encontrar H-13 (oráculo de errores y redirects del discovery) |

## 6. Conclusión
**NO APTO**: hay 1 ❌ (CA-13.6) y 1 Alto abierto (H-161).
- **Lo que se cerró:** H-152 (go1.27.3, `govulncheck` limpio) y H-153 (WebSocket llega a `timeout_ms` pasado el plazo, en el compose y en el test). También H-154; H-155 queda parcial.
- **Alto, nuevo:** H-161. Con `timeout_ms` mayor que lo que queda del plazo, el tope de conexión y el plazo vencen juntos, y en casi un tercio de las requests bajo carga gana el tope: 502 y una falla del breaker donde CA-13.6 pide 504 sin resultado. Lo trae el `min` que B-51 tomó como supuesto. En la práctica pega en los reintentos contra un upstream que no completa la conexión, y puede abrir el breaker con plazos vencidos, que C-12 excluyó a propósito.
- **Medios y Bajos, nuevos:** H-162 a H-167. Por el criterio del usuario van a la v1.1, salvo H-162, que conviene cerrar junto con H-161 porque los tests tocan el mismo código.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-161 | Alto | B-52 (v1.0), opción (a): si el plazo de la request ya venció cuando falla el intento, se clasifica como plazo (504, sin resultado para el breaker), cualquiera sea el error. Con `TestCA_13_6_DeadlineWinsOverConnectLimit` |
| H-162, H-163 | Medio | En B-52: tests que maten M1, M3, M4 y M5 (tope de `attempt()` y `onlyH1`) |
| H-164 a H-167 | Medio / Bajo | v1.1 |

Después, una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Siguen:
  - revisar a mano los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a);
  - el requisito de S-39: upstreams con el override de método desactivado (H-89);
  - revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97);
  - el 9090 solo desde la red de administración (H-135);
  - `TRUSTED_PROXIES` con el CIDR del Ingress (S-06);
  - hasta el `/cambio` de H-142, upstreams que no lean los headers de reenvío fuera de CA-04.8, o un proxy que los descarte.
- Se levanta la de H-153 (WebSocket con `timeout_ms` mayor que `REQUEST_DEADLINE_MS`): B-51 la cerró.
- Se suman:
  - en Kubernetes, sin `HTTP_PROXY`/`HTTPS_PROXY` en el pod del gateway, o con los upstreams en `NO_PROXY` (H-159: por un proxy, el CONNECT y el TLS no respetan `timeout_ms`);
  - monitorear `process_open_fds` y `go_goroutines`, con alerta (H-156, H-157, H-164);
  - rutas WebSocket con `timeout_ms` corto, porque es lo que vive un handshake abandonado (H-164).
