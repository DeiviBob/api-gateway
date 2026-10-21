# Verificación — API Gateway

> Resultado: APTO | Fecha: 2026-10-21
> Alcance: toda la v1.0: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, T-96, B-01 a B-52): HU-01 a HU-33, RN y RNF que aplican · Spec v2.3 · Última tarea incluida: B-52 (rama `claude/eager-edison-icisgt` `5214e03`, PR [DeiviBob/api-gateway#20](https://github.com/DeiviBob/api-gateway/pull/20), abierto: `main` + B-52)

Vigesimosexta verificación, candidata a la 1.0.0. Lo nuevo desde la vigesimoquinta es B-52 (`5214e03`): cuando falla un intento HTTP con el plazo vencido, `attempt()` espera a que el timer del plazo cancele la request, así que el error es del plazo. Suma además los tests de H-162 y H-163. Esta verificación corre sobre la cabeza del PR #20, que todavía no está mergeado; su CI está en verde (`test`, `lint`, `image`, `rules`). La vigesimoquinta (NO APTO por H-161) quedó en git.

**Criterio del usuario:** si no hay ❌ ni Críticos o Altos, los Medios y Bajos van a la v1.1 y el resultado es APTO para `/entregar` 1.0.0.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 383 tests de primer nivel pasan / 0 fallan (548 con subtests), 0 salteados |
| Integración | `go test -race -count=1 -tags integration ./...` | 503 pasan / 0 fallan (714 con subtests), 0 salteados |
| E2E (sandbox) | `go test -count=1 -tags e2e ./test/e2e/...` (copia vendorizada) | 3 pasan / 1 falla: `TestCA_33_1_*` necesita internet. En local, por el usuario: PASS sobre `84f9cf4` (0,89 s). B-52 solo toca el camino de error |
| Alertas | `make rules` | SUCCESS (10 reglas) |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK sobre una copia vendorizada de `5214e03` (`scratchpad/v26/copy`): 18 516 480 bytes (límite 20 MB). En el repo, `go mod download` falla solo por la CA del proxy del sandbox (H-47; en local funciona, según el usuario) |
| Dependencias | `govulncheck ./...` | No vulnerabilities found |
| CI | PR #20, `5214e03` | Verde: `test`, `lint`, `image`, `rules` |
| Mutaciones | `go test -overlay` sobre `transport.go` (`scratchpad/v26/mut/`, `scratchpad/v25/mut52/`) | Mueren M1, M3, M4, M5 y M6 (B-52), M7 y M8 (sin el arreglo y con `deadlineHit`), M11 (`Sleep` en vez de la espera) y M13 (`report` sin la guarda del contexto). Sobreviven M10 (esperar también con respuesta) y M12 (el plazo después de un reintento como sin resultado) ante los tests nuevos; a M12 lo mata `TestC12_HangingUpstreamOpensWithTheDefaults`. M9 (sin `!ws`) solo se detecta porque el paquete se cuelga hasta el `-timeout` (H-168, H-169, H-171) |
| Sensibilidad | `TestCA_13_6_DeadlineWinsOverConnectLimit*` con `-race` sin el arreglo (M7), 3 corridas | Rojo 3 de 3, con 2 a 7 de 200 en 502 (sin `-race`, de 49 a 91). El de reintento, de 1 a 2 de 10 (H-168) |
| Benchmark | — | No se corrió: `internal/gateway` no tiene benchmarks (H-160, H-166) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `realnet_test.go`, integración | ✅ | Con el plazo vencido la instancia no se reporta (B-52; M13 muere) |
| CA-04.1 a 04.8 | `TestCA_04_*`, `TestS_06_*` | ✅ | Siguen H-142, H-144 a H-146 |
| CA-05.1 a 05.4, 05.6 | `websocket_test.go`, `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`, manual §3 | ✅ | Siguen H-120, H-156 y H-165 |
| CA-05.5 | `TestCA_05_5_*`, `TestRNF_10_AttemptLeavesItsConnectLimit` | ✅ | **H-163 cerrado.** El test de h2 se puede colgar en vez de fallar (H-173) |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4 a 07.7 | `TestCA_07_*` | ✅ | Siguen H-84, H-85, H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_*` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go` | ✅ | Siguen H-77 y H-122 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | |
| CA-13.1 a 13.5, 13.8 a 13.10, RN-10 | `retry_test.go`, `realnet_test.go` | ✅ | |
| CA-13.6 | `TestCA_13_6_DeadlineWinsOverConnectLimit*`, `TestCA_13_6_*`, manual §3 | ✅ | **H-161 cerrado (B-52):** 200 de 200 con 504 en el compose y en el test. El test lo detecta por probabilidad (H-168). Un 5xx que llega al vencer el plazo todavía depende de cuál gana (H-171) |
| CA-13.7 en HTTP | `TestCA_13_7_*`, `TestCA_29_4_*`, `TestRNF_10_AttemptLeavesItsConnectLimit`, manual §3 | ✅ | `timeout_ms` 200 contra el upstream mudo: 502 a los 0,20 s, `reason="connection"`. El texto no menciona la excepción del plazo vencido (H-170) |
| CA-13.7 en WebSocket | `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`, manual §3 | ✅ | 502 a los 6,00 s con `timeout_ms` 6000 y plazo 3000 |
| CA-14.1 a 14.7, RN-11 | `TestC10_T*`, `breaker_test.go`, `TestCA_14_5_*`, `TestRN_11_*`, `TestC12_*` | ✅ | El test de reintento nuevo no comprueba la falla por el intento anterior (H-168) |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` sigue frágil (H-106) |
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
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, `TestCA_29_4_*`, `TestCA_13_6_DeadlineWinsOverConnectLimit` | ✅ | En el compose, `reason="deadline"` 201 y `connection` 3, uno por cada caso de conexión. El texto de CA-29.4 no menciona la excepción (H-170) |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Siguen H-39 y H-157 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` en local (usuario, `84f9cf4`) | ✅ | Imagen de 18,5 MB |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió |
| RNF-04, RNF-06, RNF-07 | T-87, `shutdown_test.go`, `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_*`, manual §3 | ✅ | Los descriptores y las goroutines vuelven a la base después de 200 requests colgadas. Sigue H-164 |

**Resumen:** 51 ✅ · 0 ❌ · 0 ⚠️.

## 3. Prueba manual
**En el sandbox:** compose (`gateway`, `echo`, `postgres`, `redis`, `prometheus`) desde la copia vendorizada de `5214e03`, con secretos de prueba (`openssl rand -hex 32`) y `REQUEST_DEADLINE_MS=3000`. En el host: `scratchpad/v25/manual/mute.py` (`:9443`, acepta TCP y nunca contesta) y un `openapi.json` vacío en `:3000` para registrar el servicio. Servicio `mute` (`cb_max_failures` 1000) con cuatro rutas manuales a `https://host.docker.internal:9443`: `/mute/http` (`timeout_ms` 6000), `/mute/ws` (6000), `/mute/short` (200) y `/mute/retry` (2000, `retry_count` 1). Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| Base | — | 17 descriptores, 19 goroutines |
| 100 `GET /mute/http/x` concurrentes (H-161) | 100 × 504 a los 3 s | ✅ 100 × 504, el último a los 3,06 s |
| Otra vez | Igual | ✅ 100 × 504, el último a los 3,03 s. Métricas: `reason="deadline"` 200, sin `connection` |
| Descriptores y goroutines después | Vuelven a la base | ✅ 18 y 20 |
| Handshake WebSocket a `/mute/ws/x` (`timeout_ms` 6000 > plazo) | 502 a los ~6 s (CA-13.7, RN-26) | ✅ 502 a los 6,00 s |
| `GET /mute/short/x` (`timeout_ms` 200) | 502 a los 0,2 s, `reason="connection"` (CA-13.7, CA-29.4) | ✅ 502 a los 0,20 s |
| `GET /mute/retry/x` (falla el 1.er intento a los 2 s y el 2.º vence con el plazo) | 504 a los 3 s; el 1.er intento es `connection` (CA-13.6, C-12) | ✅ 504 a los 3,00 s; `gateway_retries_total` 1; `connection` +1 y `deadline` +1 |
| Totales | `connection` 3 (ws, short y el 1.er intento de retry), `deadline` 201 | ✅ Exacto |

**En proceso:** la PoC del auditor de seguridad (`scratchpad/v26/seguridad/`): un upstream que devuelve "connection reset" 5 ms después de un plazo de 200 ms, 3000 requests con `GOMAXPROCS=1`. Da 3000 × 504, peor latencia de 276 ms, sin fugas de goroutines, breaker cerrado y ninguna instancia expulsada.

**En local, por el usuario:** `TestCA_33_1` PASS sobre `84f9cf4`. No hace falta repetirlo para B-52, que no toca el camino de una respuesta exitosa.

## 4. Revisión de código
Ningún revisor modificó el repo. Los que no podían ejecutar razonaron las mutaciones; las corrí yo (§1).
- **General (`revisor`):** sin Críticos ni Altos. B-52 hace lo que promete: el tope de conexión se arma cuando empieza el dial, así que nunca vence antes que el plazo, y la espera dura microsegundos. No altera WebSocket, los probes (T11 pasa a T12), los reintentos ni los 413/400.
  - Medio: el test de reintento no comprueba la falla por el intento anterior (C-12) y casi no detecta la regresión. Confirmado: sin el arreglo falla 1 o 2 de 10, y M12 sobrevive (H-168).
  - Medio, que acá queda Bajo: la decisión de esperar usa el reloj inyectable (`Options.Now`), mientras que el timer es de tiempo real. En producción `now` es `time.Now`, y ningún test adelanta el reloj durante un intento (H-169).
  - Bajos:
    - CA-13.7 y CA-29.4 no mencionan la excepción del plazo vencido (H-170);
    - "cualquiera sea el error" incluye fallas reales que llegan al mismo tiempo que el plazo (H-172);
    - con body en streaming, un corte al vencer el plazo puede pasar de 502 a 408, lo que entra en CA-13.6 (H-173);
    - el test de h2 se puede colgar (H-173);
    - el margen de 500 ms del unitario (H-173).
- **Tests (`revisor-tests`):** no pudo ejecutar. Sin Críticos ni Altos.
  - Medio: el arreglo solo lo detecta una carrera de tiempo real. Propone un unitario determinista con reloj falso: un upstream que adelanta el reloj y devuelve un error de dial. Medio: el test de reintento no prueba que hubo reintento ni C-12. Medio: falta el probe en half-open con la misma carrera (todo en H-168). Medio: un 5xx que llega al vencer el plazo sigue en carrera (M10 sobrevive). Lo dejo Bajo, porque el breaker cuenta falla en los dos casos y solo cambian el código y la métrica, y además es una duda de spec (H-171).
  - Bajos: quitar `!ws` solo se nota porque el paquete se cuelga 10 min, y la espera no tiene tope propio (H-169); el test de h2 sin timeout y sin el eco; falta la variante con body; las 10 rondas cuestan 3 s (H-173).
- **Seguridad (`auditor-seguridad`):** sin Críticos, Altos ni Medios. La espera no se puede colgar desde un cliente ni desde un upstream, y no retiene la conexión. `govulncheck` limpio. Sin secretos en el árbol ni en el historial.
  - Bajo: B-52 amplía en la práctica el riesgo aceptado S-41(1). Un upstream que demora cada falla hasta pasado el plazo, en una ruta con `timeout_ms` ≥ plazo, ya no abre el breaker ni queda expulsado; antes, una parte de esas fallas se contaba como conexión. Lo saca el health poller (H-172).
- **Rendimiento (`auditor-rendimiento`):** sin hallazgos en el camino feliz. La espera tiene tope y no crea goroutines.
  - Bajos: los tests nuevos suman ~3,5 s en serie; la latencia de los 504 bajo carga extrema, sin medir; el acople con el reloj inyectable (H-169, H-173).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `35f8a1b..5214e03`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-168 | Medio | Los tests de B-52 detectan el arreglo por probabilidad. Sin él, y con `-race`, el principal da entre 2 y 7 respuestas 502 de 200: rojo, pero con poco margen. El de reintento no comprueba que haya habido un segundo intento ni la falla del breaker por el intento anterior (C-12): M12 sobrevive y sin el arreglo falla 1 o 2 de 10. Tampoco hay un caso de probe en half-open con la misma carrera | §1 (M7, M12, sensibilidad); revisor y revisor de tests | v1.1: unitario determinista con `Options.Now` falso. El upstream llama a `GetConn`, adelanta el reloj más allá del plazo y devuelve un error de dial; se espera 504, breaker cerrado y `reason="deadline"`. Con variantes de reintento (breaker abierto) y de probe (sigue en half-open). Después, bajar las 10 rondas |
| H-169 | Bajo | La espera de B-52 depende de dos supuestos que no se comprueban: que `t.now` sea el reloj del timer (con un `Now` falso que avanza durante un intento, se bloquea hasta el plazo real) y que todo intento HTTP tenga el timer de `RoundTrip`. Quitar `!ws` solo se nota porque el paquete se cuelga hasta el `-timeout` (M9) | §1 (M9); revisor, revisor de tests y auditor de rendimiento (`transport.go:320-324`) | v1.1: esperar con `select` sobre `Done()` y un tope corto, o decidir con `time.Now()` contra el vencimiento guardado en `RoundTrip`. En `TestCA_13_7_WebSocketConnectGetsTimeoutMSPastDeadline`, un límite de tiempo propio |
| H-170 | Bajo | CA-13.7 ("un timeout de conexión es un error de conexión") y CA-29.4 no mencionan la excepción de B-52: con el plazo vencido, el error es del plazo (CA-13.6). Solo lo dicen D-08 y la nota de B-52 | `02-spec.md` CA-13.7 y CA-29.4 | Corrección de detalle en la spec, con su historial: "salvo que ya haya vencido `REQUEST_DEADLINE_MS`: es `deadline` (CA-13.6)" |
| H-171 | Bajo | Un 5xx que llega con el plazo ya vencido, antes de que dispare su timer, todavía depende de cuál gana: 502 con `reason="5xx"` o 504 con `deadline`. El breaker cuenta falla en los dos casos, así que C-12 se cumple; cambian el código y la métrica. B-52 no dice si un 5xx es "un error". M10 sobrevive | Revisor de tests (`transport.go:320`) | v1.1: decidir si una respuesta con el plazo vencido también es del plazo y fijarlo con un test |
| H-172 | Bajo | B-52 amplía en la práctica el riesgo aceptado S-41(1): un upstream roto o malicioso que demora cada falla hasta pasado el plazo, en una ruta con `timeout_ms` ≥ plazo, nunca abre el breaker ni queda expulsado. Lo mismo vale para una falla real que coincide con el plazo. Lo saca el health poller (HU-15) | Auditor de seguridad, revisor | Condición de entrega: alerta sobre `gateway_upstream_errors_total{reason="deadline"}` sostenido por servicio. v1.1, por `/cambio`: avisar o rechazar `timeout_ms` ≥ `REQUEST_DEADLINE_MS` |
| H-173 | Bajo | Higiene de los tests nuevos. `TestCA_05_5_WebSocketToAnH2UpstreamStaysOnHTTP1` lee `<-protos` sin timeout ni chequeo de status (puede colgarse) y no prueba el eco que pedía H-163. El caso "http past the deadline" del unitario exige ≥ 500 ms de plazo restante en tiempo real. Faltan las variantes con body en streaming (504, no 408 ni 502). Las 10 rondas del test de reintento cuestan ~3 s | Revisor, revisor de tests y auditor de rendimiento | v1.1 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-161 | — | Cerrado por B-52: 200 de 200 con 504 en el compose y en `TestCA_13_6_DeadlineWinsOverConnectLimit` (§3) |
| H-162 | — | Cerrado por B-52: M1 y M5 mueren con `TestRNF_10_AttemptLeavesItsConnectLimit` |
| H-163 | — | Cerrado por B-52: M3 y M4 mueren con el unitario y con `TestCA_05_5_WebSocketToAnH2UpstreamStaysOnHTTP1`. Falta el eco (H-173) |
| H-164 a H-167 | Medio/Bajo | Siguen; van a la v1.1 |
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
**APTO** para `/entregar` 1.0.0, por el criterio del usuario: 51 ✅, 0 ❌, 0 ⚠️ y ningún Crítico ni Alto abierto.
- **Requisito previo:** mergear el PR [DeiviBob/api-gateway#20](https://github.com/DeiviBob/api-gateway/pull/20) (CI en verde, mergeable). Esta verificación es sobre su cabeza `5214e03`; lo que no está en `main` no se entrega.
- **Lo que se cerró:** H-161 (❌ CA-13.6). Con B-52, en el compose, 200 de 200 dan 504 sin fallas del breaker, y los casos de conexión (WebSocket, `timeout_ms` corto, primer intento de un reintento) se siguen clasificando como conexión. También H-162 y H-163: sus tests matan las mutaciones pedidas.
- **Medios y Bajos nuevos:** H-168 a H-173. Por el criterio del usuario van a la v1.1, junto con los que siguen de antes (§5.2).
- **Ponytail:** queda para correrlo en local (`/ponytail:ponytail-review` sobre `35f8a1b..5214e03`).

**Condiciones de entrega** (para `docs/06-entrega.md`):
- revisar a mano los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a);
- el requisito de S-39: upstreams con el override de método desactivado (H-89);
- revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97);
- el 9090 solo desde la red de administración (H-135);
- `TRUSTED_PROXIES` con el CIDR del Ingress (S-06);
- hasta el `/cambio` de H-142, upstreams que no lean los headers de reenvío fuera de CA-04.8, o un proxy que los descarte;
- en Kubernetes, sin `HTTP_PROXY`/`HTTPS_PROXY` en el pod del gateway, o con los upstreams en `NO_PROXY` (H-159: por un proxy, el CONNECT y el TLS no respetan `timeout_ms`);
- monitorear `process_open_fds` y `go_goroutines`, con alerta (H-156, H-157, H-164);
- rutas WebSocket con `timeout_ms` corto, porque es lo que vive un handshake abandonado (H-164);
- alerta sobre `gateway_upstream_errors_total{reason="deadline"}` sostenido por servicio, y `timeout_ms` menor que `REQUEST_DEADLINE_MS` en las rutas HTTP (H-172).
