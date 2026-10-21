# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-21
> Alcance: toda la v1.0: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, T-96, B-01 a B-49): HU-01 a HU-33, RN y RNF que aplican · Spec v2.3 · Última tarea incluida: B-49 (`main` `93d8de4`, PR [DeiviBob/api-gateway#18](https://github.com/DeiviBob/api-gateway/pull/18))

Vigesimocuarta verificación, candidata a la 1.0.0. Lo nuevo desde la vigesimotercera es B-49 (`e567a1d`): el pool usa `REQUEST_DEADLINE_MS` como tope del dial y del handshake TLS, más los tests de H-149 y H-150. Los PR #17 y #18 están mergeados, así que esta verificación corre sobre `main`. La vigesimotercera (NO APTO por H-141) quedó en git.

**Criterio del usuario (de la vigesimotercera):** si no hay ❌ ni Críticos o Altos, los Medios y Bajos van a la v1.1 y el resultado es APTO para `/entregar` 1.0.0.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 375 tests de primer nivel pasan / 0 fallan (540 con subtests), 0 salteados |
| Integración | `go test -race -count=1 -tags integration ./...` | 495 pasan / 0 fallan (706 con subtests), 0 salteados. `droppingListener` no se salteó: el kernel del sandbox descarta los SYN |
| E2E (sandbox) | `go test -count=1 -tags e2e ./test/e2e/...` (copia vendorizada) | 3 pasan / 1 falla: `TestCA_33_1_*` necesita internet. En local pasó en la vigesimotercera, y B-49 no toca lo que prueba |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK sobre una copia vendorizada fuera del repo (`scratchpad/v24/copy`): imagen de 18 519 040 bytes (límite 20 MB). En el repo falla `go mod download` por la CA del proxy del sandbox (H-47) |
| Dependencias | `govulncheck ./...` | ❌ **1 vulnerabilidad alcanzable: GO-2026-6809** (`crypto/x509` de go1.27.2, se corrige en go1.27.3; traza `internal/obs/otlp.go:51` → `x509.Certificate.Verify`) (H-152) |
| CI | `ci` en `93d8de4` (`main`) y `e567a1d` (PR #18) | Verde. El aviso de la vulnerabilidad es posterior: el govulncheck del CI (`ci.yml:44`) va a fallar en el próximo PR o en la corrida semanal |
| Benchmark | — | No se corrió. El auditor de rendimiento solo podía leer, y B-49 no toca el camino caliente |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `realnet_test.go`, integración | ✅ | |
| CA-04.1 a 04.8 | `TestCA_04_*`, `TestS_06_*` | ✅ | Siguen H-142, H-144 a H-146 |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | Ver CA-13.7 en WebSocket. Siguen H-120 y H-156 |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4 a 07.7 | `TestCA_07_*` | ✅ | Siguen H-84, H-85, H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 (confirmado de nuevo por el auditor de seguridad) |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_*` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Siguen H-77 y H-122 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.6, 13.8 a 13.10, RN-10 | `retry_test.go`, `realnet_test.go` | ✅ | |
| CA-13.7 en HTTP | `TestCA_13_7_*` (6, incluido `DialGetsAllOfTimeoutMS`), `TestCA_29_4_HandshakePastTenSeconds…` | ✅ | En HTTP el plazo corta antes que el tope del pool, así que ningún `timeout_ms` queda recortado. El tope del dial solo lo cubre un test de Linux que puede saltearse (H-155) |
| CA-13.7 en WebSocket | PoC del revisor y del revisor de tests, manual §3 | ❌ | **H-153.** RN-26 exime a WebSocket de `REQUEST_DEADLINE_MS`, pero desde B-49 el pool corta el dial y el handshake TLS en ese plazo. Una ruta WebSocket con `timeout_ms` mayor que el plazo devuelve 502 al vencer el plazo y suma un fallo al breaker. En el compose, con `timeout_ms` 6000 y plazo 3000, el 502 llega a los 3,0 s. Antes de B-49 llegaba a los 6 s |
| CA-14.1 a 14.7, RN-11 | `TestC10_T*`, `breaker_test.go`, `TestCA_14_5_*`, `TestRN_11_*` | ✅ | |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` sigue frágil (H-106) |
| CA-16.1 a 16.14 | `TestCA_16_*`, integración | ✅ | Siguen H-13, H-73, H-75 a y H-84 |
| CA-17.1 a 17.9 | `discovery_test.go`, `sync_integration_test.go`, `TestCA_17_*` | ✅ | Sigue H-97 |
| CA-18.1 a 18.10, S-04 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | Sigue H-132 |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, CA-23.2, RN-14 | `TestCA_23_1_*` (con los casos 404 de admin `%FF` y `%C3%28`), `TestCA_23_2_*` | ✅ | H-149 cerrado: el revisor de tests confirmó que el caso nuevo mata C01 a C04 |
| CA-23.3 a 23.5 | `audit_integration_test.go` | ✅ | Siguen H-143 y H-147 |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | Sigue H-114 |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | Sigue H-133 |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, `TestCA_29_4_*`, `DialGetsAllOfTimeoutMS` (dial colgado → `connection`) | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39. Ninguna alerta cubre `process_open_fds` ni `go_goroutines` (H-157) |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` en local (vigesimotercera) | ✅ | La imagen pesa lo mismo que en la vigesimotercera |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió |
| RNF-04, RNF-06, RNF-07 | T-87, `shutdown_test.go`, `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_UpstreamPool`, `TestRNF_10_AbandonedHandshakesAreReleased`, `TestRNF_10_PoolDialIsCappedAtTheDeadline`, manual §3 | ✅ | **H-141 cerrado (B-49):** los descriptores vuelven a la base en el compose. El tope real es 2 × plazo y no 1 × como dicen la doc y el comentario (H-154). No hay techo por host (H-157) |

**Resumen:** 49 ✅ · 1 ❌ (CA-13.7 en WebSocket) · 0 ⚠️.

## 3. Prueba manual
**En el sandbox:** compose (`gateway`, `echo`, `postgres`, `redis`, `prometheus`), levantado desde la copia vendorizada. Secretos de prueba con `openssl rand -hex 32` y `REQUEST_DEADLINE_MS=3000`. En el host, un listener (`scratchpad/v24/manual/mute.py`, `:9443`) que acepta TCP y nunca contesta. Servicio `mute` (`https://host.docker.internal:9443`, `cb_max_failures` 1000) con dos rutas: `/mute/` (`timeout_ms` 200, `retry_count` 0) y `/mutews/` (`timeout_ms` 6000). Al final, `down -v`. Los descriptores y las goroutines salen de `/metrics` del gateway (`process_open_fds`, `go_goroutines`).

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| Base | — | 17 descriptores, 20 goroutines |
| 100 `GET /mute/x` concurrentes (H-141, B-49) | 100 × 502 a tiempo | ✅ 100 × 502 |
| Descriptores y goroutines justo después | Suben | 116 descriptores, 219 goroutines |
| Descriptores y goroutines después del plazo (3 s) | Vuelven a la base | ✅ A los 3 s: 16 descriptores y 19 goroutines, estables a los 8 s. En la vigesimotercera seguían en 116 a los 3 min |
| Handshake WebSocket a `/mutews/x` (`timeout_ms` 6000 > plazo 3000) | 502 a los ~6 s (CA-13.7, RN-26) | ❌ 502 a los 3,00 s (H-153) |

**En proceso**, con `go test -overlay` (los corrí yo):
- `TestReviewerWSHandshakeCappedAtDeadline` (`scratchpad/v24/revisor/`): WebSocket con `timeout_ms` 3000. Con plazo de 1 s, 502 a los 1,00 s; con plazo de 10 s, 502 a los 3,00 s (H-153).
- `TestPoC_DialPlusTLSIsTwiceTheLimit` (`scratchpad/v24/seguridad/`): con `newTransport(4s)`, un connect que sale a los 2 s seguido de un TLS colgado vive 6,03 s (H-154).

**En local, por el usuario:** no hace falta repetir CA-33.1, porque B-49 no toca la imagen ni el camino que prueba.

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo marcado como confirmado.
- **General (`revisor`):** B-49 cierra H-141 en HTTP; lo confirmó en `net/http` (`transport.go:1596`).
  - Medio: el tope del pool corta el dial y el TLS de WebSocket antes de `timeout_ms`. El comentario de `proxy.go:23-25`, D-08 y la nota de B-49 afirman que "ningún `timeout_ms` válido queda cortado". Confirmado (H-153).
  - Bajos:
    - el tope real es 2 × plazo (H-154);
    - falta el unitario de `Dialer.Timeout` (H-155);
    - `cmp.Or(opts.RequestDeadline, defaultRequestDeadline)` está duplicado en `server.go:78` y `:101` (H-160);
    - el pool hereda `Proxy: ProxyFromEnvironment` (H-159).
  - Sin hallazgos en el health poller ni en discovery: usan `DefaultTransport` con su dial de 30 s, acotado (ver H-158). gRPC (T-57, T-58) no está en el alcance de la v1.0.
- **Tests (`revisor-tests`):** 12 mutaciones sobre `newTransport` y `newRoundTripper` más C01 a C04 (`scratchpad/v24/tests/mut_summary.log`). Mueren todas menos M04 (dial con `limit + 1s`) y M05 (dial con `min(limit, 30s)`). M01 y M02 (el dial sin tope y el de 30 s) solo los mata `PoolDialIsCapped`, solo en Linux y si el kernel descarta el SYN: si lo saltea, no los mata nada. Los tests son estables: unas 150 corridas sin fallos con `-race -shuffle -cpu 1,4`, más 4 procesos en paralelo, y la integración con Postgres `-count=3`.
  - Lo califica Alto: la regresión de WebSocket sin test, con la PoC `scratchpad/v24/tests/probe/` (HEAD 502 a 1,00 s; sin tope, a 2,50 s) (H-153).
  - Medio: falta el unitario `Dialer.Timeout == limit` que pedía H-150, y la nota de B-49 en `04-tareas.md` dice que "el unitario" mata P02 a P04 (H-155).
  - Bajos:
    - la cota de 2 s del test del dial deja vivir a M04;
    - el test del dial no tiene vigilante (sin tope, bloquea 134 s);
    - el test de fugas solo cubre la fase TLS;
    - el `t.Skip` de `droppingListener` no avisa en el CI;
    - `openFDs` saltea todo el test fuera de Linux;
    - la guarda de `serviceWrite` solo tiene test de integración;
    - el test de fugas cuenta goroutines de todo el proceso (H-160).
- **Seguridad (`auditor-seguridad`):** sin Críticos y sin secretos en el código, el historial ni los archivos versionados.
  - Alto: GO-2026-6809 en la stdlib. Lo confirmé con `govulncheck` (H-152).
  - Medio: WebSocket no tiene tope de conexiones ni timeout de inactividad. Después del 101, cada conexión retiene 2 descriptores y 2 goroutines hasta que un lado cierra, al ritmo que permite el rate limit (H-156).
  - Bajos:
    - 2 × plazo, confirmado con PoC (H-154);
    - el poller, discovery y JWKS usan `DefaultTransport`, cuyo dial (30 s) y TLS (10 s) siguen después del `Client.Timeout` (H-158);
    - `ProxyFromEnvironment` en el pool (H-159);
    - el mutex del JWKS: ya era H-37;
    - el oráculo de errores y los redirects del discovery: ya era H-13.
- **Rendimiento (`auditor-rendimiento`):** solo pudo leer; no corrió benchmarks.
  - Medio: 2 × plazo (H-154).
  - Medio, sospecha: no hay `MaxConnsPerHost`. Contra un upstream colgado, hasta que abre el breaker (cerca del plazo) cada intento abre su propio dial. Estima entre 15 000 y 45 000 sockets de pico a 1 000 req/s con los defaults, sin medirlo. Con `cb_max_failures` 0 no hay corte. Tampoco hay alerta para `process_open_fds` ni `go_goroutines` (H-157).
  - Bajos:
    - el corte de WebSocket (H-153);
    - no hay benchmark del pipeline completo (H-160).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `35f8a1b..93d8de4`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-152 | Alto | GO-2026-6809: `crypto/x509` de go1.27.2 no desconfía de certificados intermedios comprometidos. El código llega a `Certificate.Verify` en todo cliente TLS: upstreams `https`, JWKS, discovery y OTLP. Quien tenga un certificado de un intermedio comprometido puede hacerse pasar por un upstream o por el IdP del JWKS e inyectar claves JWT. Además, el govulncheck del CI va a fallar en el próximo PR | `govulncheck ./...` (§1); `go.mod:3`, `Dockerfile:2` | B-xx (v1.0): subir a go1.27.3 en `go.mod` y en la imagen base del `Dockerfile`, con su digest. Actualizar "Stack y comandos" si cambia la versión anotada |
| H-153 | Alto | Regresión de B-49 que no cumple CA-13.7 en WebSocket. RN-26 exime a WebSocket de `REQUEST_DEADLINE_MS`, pero el pool corta el dial y el handshake TLS en ese plazo. Una ruta WebSocket con `timeout_ms` mayor que el plazo (se admiten hasta 300 000; el plazo por defecto es 15 000) devuelve 502 al vencer el plazo, y suma un fallo al breaker y a la instancia. El comentario de `proxy.go:23-25`, D-08 y la nota de B-49 dicen lo contrario. Lo califican Medio el revisor y Alto el revisor de tests; queda Alto porque rompe un CA aprobado | Compose §3 (502 a los 3,00 s con `timeout_ms` 6000), `TestReviewerWSHandshakeCappedAtDeadline`, `scratchpad/v24/tests/probe/` | Decidir: (a) tope = máx(plazo, `timeout_ms` máximo de 300 s), simple pero alarga la vida de un dial abandonado; (b) tope por intento: `attempt` guarda en el contexto su límite de conexión (los valores sobreviven a `WithoutCancel`) y un `DialContext`/`DialTLSContext` propio lo aplica; (c) `/cambio` de CA-13.7 o RN-26: en WebSocket, `timeout_ms` queda acotado por `REQUEST_DEADLINE_MS` (y se valida al guardar la ruta). En (a) y (b), test `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`. Corregir el comentario, D-08 y la nota de B-49 |
| H-154 | Bajo | El dial y el TLS tienen topes separados que corren uno después del otro: una conexión abandonada vive hasta 2 × `REQUEST_DEADLINE_MS` desde que empieza el intento (30 s con el default; el plazo admite hasta 1 h). La doc y el comentario dicen 1 ×. Está acotado | `TestPoC_DialPlusTLSIsTwiceTheLimit` (6,03 s con un límite de 4 s); `proxy.go:31-32`, `transport.go:1694` | Si se toma (b) de H-153, un solo contexto para el dial y el handshake. Si no, corregir el texto como detalle ("hasta 2 × plazo") |
| H-155 | Medio | El tope del dial solo lo cubre `TestRNF_10_PoolDialIsCappedAtTheDeadline`, que solo corre en Linux y se saltea sin aviso si el kernel no descarta los SYN. Falta el unitario `Dialer.Timeout == limit` que pedía H-150, y la nota de B-49 dice que "el unitario" mata P02 a P04. M04 y M05 sobreviven siempre | Revisor de tests y revisor (`gateway_test.go:473-477`, `04-tareas.md:767`, `mut_summary.log`) | Extraer `upstreamDialer(limit) *net.Dialer` y comprobarlo en `TestRNF_10_UpstreamPool` con un `limit` > 30 s, para matar M05 y M08 sin tiempo real. Corregir la nota. Con la tarea de H-153 |
| H-156 | Medio | WebSocket no tiene tope de conexiones ni timeout de inactividad: después del 101, cada conexión retiene 2 descriptores y 2 goroutines hasta que un lado cierra. Un cliente con acceso a una ruta WebSocket las abre al ritmo del rate limit y las deja quietas, hasta agotar `ulimit -n`. RN-26 lo permite | Auditor de seguridad, por lectura (`websocket.go:34`, `hijack.go:39`) | `/cambio` (v1.1): timeout de inactividad configurable, y tope global y por cliente de conexiones hijacked, con 503 o 429 al pasarlo |
| H-157 | Medio | No hay techo de dials en vuelo por host (`MaxConnsPerHost` 0): contra un upstream colgado, cada intento abre su propio socket hasta que abre el breaker, y con `cb_max_failures` 0 no hay corte. Ninguna alerta mira `process_open_fds` ni `go_goroutines`. Es una sospecha sin medir | Auditor de rendimiento, por lectura | v1.1: prueba de carga (500 y 1 000 req/s contra un upstream mudo) y, si hace falta, `/cambio` de RNF-10 con `MaxConnsPerHost` y una alerta de descriptores |
| H-158 | Bajo | El health poller (5 s), discovery (10 s) y JWKS (5 s) usan `DefaultTransport`: el dial (30 s) y el TLS (10 s) siguen después del `Client.Timeout`. El rol `register` puede dar de alta muchos servicios contra hosts que descartan los SYN | Auditor de seguridad (`poller.go:71`, `register.go:169`, `jwks.go:61`) | v1.1: transporte propio con los topes iguales al timeout del cliente; un semáforo en el poller |
| H-159 | Bajo | El pool hereda `Proxy: http.ProxyFromEnvironment` de `DefaultTransport.Clone()`. Con `HTTPS_PROXY` definido, el tráfico a los upstreams pasa por ese proxy y el CONNECT tiene su propio tope de 1 min, fuera de `limit` | Revisor y auditor de seguridad (`proxy.go:27`) | v1.1: `tr.Proxy = nil`, salvo que la arquitectura pida salir por un proxy |
| H-160 | Bajo | Más huecos de test y de código: la cota del test del dial deja vivir a M04; el test del dial no tiene vigilante; el test de fugas solo cubre la fase TLS y fuera de Linux se saltea entero; el `t.Skip` no avisa en el CI; la guarda de `serviceWrite` solo tiene test de integración; el `cmp.Or` del plazo está duplicado en `server.go:78` y `:101`; no hay benchmark del pipeline completo | Revisor de tests, revisor y auditor de rendimiento | v1.1, salvo lo que entre con la tarea de H-153 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-141 | — | Cerrado por B-49 (compose §3), que trajo H-153 y H-154 |
| H-149, H-150 | — | Cerrados por B-49. Lo que quedó de H-150 pasa a H-155 |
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
**NO APTO**: hay 1 ❌ (CA-13.7 en WebSocket) y 2 Altos abiertos (H-152 y H-153).
- **Lo que se cerró:** H-141. B-49 libera los dials y handshakes abandonados: en el compose, los descriptores vuelven de 116 a la base cuando vence el plazo. También se cerraron H-149 y H-150, con los tests de B-49 (estables, y matan las mutaciones pedidas salvo las del dial).
- **Altos, nuevos:**
  - H-152: vulnerabilidad de la stdlib de Go publicada después del último CI. Se arregla subiendo a go1.27.3, y sin eso el próximo PR queda en rojo.
  - H-153: regresión de B-49 en WebSocket que rompe CA-13.7, porque el tope elegido supone que el plazo de la request siempre corta antes, y RN-26 exime a WebSocket del plazo.
- **Medios y Bajos, nuevos:** H-154 a H-160. Por el criterio del usuario van a la v1.1, salvo H-154 y H-155, que conviene resolver junto con H-153 porque tocan el mismo código.

**Propuesta para volver a APTO** (pendiente de decisión del usuario):

| Hallazgo | Severidad | Propuesta |
|---|---|---|
| H-152 | Alto | B-50 (v1.0): go1.27.3 en `go.mod` y en el `Dockerfile`, con el digest nuevo; `govulncheck` limpio |
| H-153, con H-154 y H-155 | Alto | B-51 (v1.0), según la opción que elija el usuario: (a) tope = máx(plazo, 300 s); (b) tope por intento con un solo contexto para el dial y el TLS, que también cierra H-154; o (c) `/cambio` que acote `timeout_ms` de WebSocket al plazo. Las tres incluyen el test de WebSocket, el unitario del dialer y la corrección del comentario, D-08 y la nota de B-49 |
| H-156 a H-160 | Medio / Bajo | v1.1 |

Después, una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Siguen:
  - revisar a mano los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a);
  - el requisito de S-39: upstreams con el override de método desactivado (H-89);
  - revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97);
  - el 9090 solo desde la red de administración (H-135);
  - `TRUSTED_PROXIES` con el CIDR del Ingress (S-06);
  - hasta el `/cambio` de H-142, upstreams que no lean los headers de reenvío fuera de CA-04.8, o un proxy que los descarte.
- Se levanta la de monitorear `process_open_fds` y `go_goroutines` por H-141. Se recomienda igual, por H-156 y H-157.
- Se suma, hasta resolver H-153: ninguna ruta WebSocket con `timeout_ms` mayor que `REQUEST_DEADLINE_MS`.
