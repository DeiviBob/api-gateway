# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-20
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, B-01 a B-45): HU-01 a HU-33, RN y RNF que aplican · Spec v2.2 · Última tarea incluida: B-45 (rama `claude/beautiful-bohr-fa5viz`, `35f8a1b`)

Vigesimosegunda verificación. Lo nuevo desde la vigesimoprimera (`9ca0c66`) son B-43 (se quita `Expect`; el timeout de conexión es `reason="connection"`), B-44 (recorte de `target` a 128 caracteres) y B-45 (auditar toda escritura de admin con status ≥ 400). Se suma, pedido por el usuario, la revisión de `X-Forwarded-*` del cliente. La vigesimoprimera (NO APTO) quedó en git.

**Base:** `main` sigue en `cc8c0e1` y no hay PR de esta rama, así que B-43 a B-45 todavía no están en `main`. Esta verificación corre sobre el HEAD de la rama. Las pruebas locales del usuario (§3) corrieron sobre `main`, sin B-43 a B-45; ninguno de los tres toca lo que prueban (proxy de un `GET` a HTTPS y el `go mod download` del Dockerfile).

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 365 tests de primer nivel pasan / 0 fallan (514 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 484 pasan / 0 fallan (670 con subtests). La primera corrida dio 119 fallas porque el daemon de Docker se cayó (`Cannot connect to the Docker daemon`); se levantó de nuevo y la segunda corrida quedó en verde |
| E2E (sandbox) | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_*` necesita internet. En local, con internet, pasa (§3) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 510 848 bytes (límite 20 MB). En el sandbox, con `go mod vendor` (H-47); en local, `go mod download` anda (§3) |
| Benchmark | — | No se corrió: el auditor de rendimiento solo podía leer. Estima +2 allocs por intento por el `GotConn` de B-43 y deja los comandos para medirlo (H-136) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `realnet_test.go`, integración | ✅ | H-118 cerrado: con `Expect`, la instancia sigue en rotación (§3) |
| CA-04.1 a 04.4, 04.7 | `TestCA_04_*` | ✅ | |
| CA-04.5 | `TestCA_04_5_*`, manual §3 | ✅ | Cumple la letra: XFF se agrega a la cadena del cliente, también desde un peer no confiable (H-130) |
| CA-04.6, S-06 | `TestCA_04_6_*`, manual §3 | ✅ | `X-Forwarded-Proto` se pisa con `http` desde un peer no confiable. Pero `X_Forwarded_Proto` (con `_`) llega intacto y los servidores CGI lo leen como el mismo header (H-128) |
| CA-05.1 a 05.6 | `websocket_test.go` | ✅ | Sigue H-120 |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-07.4 a 07.7 | `TestCA_07_*` | ✅ | Siguen H-84, H-85, H-89 (S-39) y H-104 |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_*` | ✅ | Siguen H-34, H-35 y el resto de H-64 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1, 11.3, 11.4, RN-09 | `filters_test.go` | ✅ | Sigue H-77 |
| CA-11.2 | `TestCA_11_1_IdentityThatCannotBeAHeaderIs401`, `TestCA_11_2_NoInjectUserHeadersAcceptsAnyIdentity` | ✅ | H-125 (A3) cerrado. Sigue H-122 |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | En IPv6 la clave es la /128 (H-134) |
| CA-13.1 a 13.6, 13.8 a 13.10, RN-10 | `retry_test.go`, `realnet_test.go` | ✅ | |
| CA-13.7 | `TestCA_13_7_*` (5), manual §3 | ✅ | H-118 cerrado (B-43): 6 × 200 con `Expect` en el compose. Con `timeout_ms` > 10 s, el handshake TLS lo corta antes el `TLSHandshakeTimeout` (H-131) |
| CA-14.1 a 14.4, 14.6, 14.7 | `TestC10_T*`, `breaker_test.go` | ✅ | |
| CA-14.5, RN-11 | `TestCA_14_5_*`, `TestRN_11_*`, manual §3 | ✅ | H-118 y H-125 (M1) cerrados |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` sigue frágil (H-106) |
| CA-16.1 a 16.14 | `TestCA_16_*`, integración | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-17.1 a 17.9 | `discovery_test.go`, `sync_integration_test.go`, `TestCA_17_*` | ✅ | Sigue H-97 |
| CA-18.1 a 18.8, 18.10 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | |
| CA-18.9, S-04 | `TestCA_18_9_*` (2) | ✅ | Si además falla `MarkAuditError`, la fila queda `ok` y no se agrega la de `error` (H-132) |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, CA-23.2, RN-14 | `TestCA_23_1_*` (4), `TestCA_23_2_*`, PoC de seguridad, manual §3 | ❌ | B-44 y B-45 cumplen (404, 409 y un `target` de 3000 caracteres dejan su fila en el compose). Pero un `target` con NUL o UTF-8 inválido (`%00`, `%FF`) hace fallar el `INSERT`: 401 anónimos, 403 y 400 sin fila (H-127) |
| CA-23.3 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | Sigue H-114 |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.5 | `logging_test.go`, `websocket_test.go` | ✅ | |
| CA-28.6 | `admin_test.go` | ✅ | Las escrituras de admin que fallan con 404, 409, 413 o 502 no tienen línea de log (H-133) |
| CA-29.1 a 29.3, 29.5, 29.6 | `metrics_test.go`, `breaker_test.go` | ✅ | |
| CA-29.4 | `TestCA_13_1_*`, `TestCA_13_7_RealTransport…`, `TestCA_29_4_*`, `TestV22_LongTimeoutTLSHangReason` | ❌ | Con `timeout_ms` ≤ 10 s, el timeout de conexión es `connection` (B-43). Con `timeout_ms` 15000 y un handshake TLS colgado, el transport corta a los 10 s y sale `reason="timeout"` (H-131) |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` en local (§3) | ✅ | H-10 cerrado por la prueba local del usuario |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió. Siguen H-74 y H-91 |
| RNF-04 | T-87 | ✅ | El `INSERT` de auditoría de B-45 sale del mismo pool (H-135) |
| RNF-06, RNF-07, RNF-10 | `shutdown_test.go`, `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 45 ✅ · 2 ❌ · 0 ⚠️.
- Los ❌ son CA-23.1/23.2/RN-14 (H-127, Alto) y CA-29.4 (H-131, Bajo).
- Los dos ⚠️ de la vigesimoprimera se cierran: CA-23.1 deja de esperar la decisión de H-38 (pero queda ❌ por H-127) y CA-33.1 pasa a ✅ por la prueba local.

## 3. Prueba manual
**En local, por el usuario** (macOS, Docker, con internet, sobre `main` `cc8c0e1`):

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `go test -tags e2e ./test/e2e/... -run TestCA_33_1 -v` (CA-33.1) | PASS | ✅ `--- PASS: TestCA_33_1_ProxiesToPublicHTTPSUpstream (0.89s)`; `ok test/e2e 34.590s`. Cierra H-10 |
| `docker build` con `go mod download` (H-47) | Funciona | ✅ 6,9 s. El problema es solo del sandbox: H-47 se cierra |

**En el sandbox:** compose (`gateway`, `echo`, `postgres`, `redis`, `prometheus`) con secretos de prueba (`openssl rand -hex 32`), y el upstream `scratchpad/v21/manual/nocontinue.py` en el host, que ignora `Expect`. Servicio `nc` (`cb_max_failures 5`) con la ruta `/nc/u` (`none`, `PUT`, `retry_count 2`, `timeout_ms 300`). Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `PUT /nc/u` con `Expect: 100-continue` ×6 (B-43, CA-13.7, CA-14.5) | 200 ×6; circuito cerrado | ✅ 200 ×6 en ~4 ms; estado 0; sin `upstream_errors_total`; el upstream recibió 6 `PUT` sin `Expect` (en la vigesimoprimera, 5 × 502 y circuito abierto) |
| `PATCH /gateway/routes/<uuid inexistente>/weight` con `ADMIN_TOKEN` (B-45) | 404 y una fila `denied` | ✅ |
| `POST /gateway/routes` duplicada (B-45) | 409 y una fila `denied` | ✅ |
| `DELETE /gateway/services/<3000 caracteres hex aleatorios>` sin token (B-44) | 401 y una fila con `target` de 128 + `…` | ✅ 129 caracteres |
| `DELETE /gateway/services/x%00y` sin token (H-127) | 401 y una fila | ❌ 0 filas; ERROR `audit of a failed write failed … 0x00 (SQLSTATE 22021)` |
| `DELETE /gateway/services/x%FFy` con el token readonly (H-127) | 403 y una fila | ❌ 0 filas |
| `DELETE /gateway/services/x%00y` con `ADMIN_TOKEN` | 404 y una fila | ❌ 500 `internal error` (la consulta del catálogo falla con 22021) y 0 filas (H-127) |
| `GET /echo/hello` con `Host: spoof.example`, `X-Forwarded-For: 6.6.6.6`, `X-Forwarded-Host: evil.example`, `X-Forwarded-Proto: https`, `X-Forwarded-Prefix: //evil.example/admin`, `X_Forwarded_Proto: https`, `X-Real-IP: 6.6.6.6`, `Forwarded: for=…` (pedido del usuario) | `-Host` y `-Proto` pisados; XFF con el peer agregado (CA-04.5) | ✅ `X-Forwarded-Host: spoof.example` (el `Host`), `X-Forwarded-Proto: http`, `X-Forwarded-For: 6.6.6.6, 172.18.0.1`, `Forwarded` borrado. Pero llegan intactos `X-Forwarded-Prefix: //evil.example/admin`, `X_forwarded_proto: https` y `X-Real-Ip: 6.6.6.6` (H-128, H-129, H-130) |

Además, en proceso (vía `-overlay`):
- `TestPoC_UnstorableTargetEvadesAudit` (auditor de seguridad, `scratchpad/v22/seguridad/`, Postgres real): 401 con NUL, 401 con `0xFF`, 403 con `0xFF`, 400 de `register` con `"name":"a\u0000b"`: 0 filas cada uno; admin con NUL: 500. Control: 1 fila. Un `target` con `\n` se guarda crudo. Lo corrí yo.
- `TestPoC_ForwardedHeadersFromClient` (socket real): con y sin `TRUSTED_PROXIES` llegan `X-Forwarded-Prefix`, `-Port`, `-Ssl`, `-Scheme`, `-Server`, `X-Real-Ip`, `True-Client-Ip` y las variantes con `_` de `-For`, `-Host` y `-Proto`. Lo corrí yo.
- `TestV22_LongTimeoutTLSHangReason` (`scratchpad/v22/conf/`): `hangingTLS`, `timeout_ms` 15000, plazo 20 s: 502 a los 10,01 s con `reason="timeout"` 1 (H-131).

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo marcado como confirmado, con las pruebas de §3.
- **General (`revisor`):** solo pudo leer; dejó cómo reproducir cada hallazgo.
  - B-43, B-44 y B-45 cumplen lo que dicen sus notas.
  - Alto: `clipTarget` solo recorta; un `target` con NUL o UTF-8 inválido hace fallar el `INSERT`, así que se pueden probar tokens en el 9090 sin dejar filas. Confirmado (H-127).
  - Medio: las variantes con `_` de `X-Forwarded-*` pasan intactas y anulan CA-04.6 en upstreams WSGI/PHP/Rack, la misma clase que B-25 cerró para la identidad. Confirmado (H-128).
  - Medio: `X-Forwarded-Prefix`, `-Port`, `-Ssl`, `-Server` y `X-Real-IP` del cliente pasan siempre; la spec no habla de ellos (H-129). XFF desde un peer no confiable conserva la cadena del cliente (H-130).
  - Bajo: el `TLSHandshakeTimeout` de 10 s del transport corta antes que un `timeout_ms` mayor, con `reason="timeout"`. Confirmado (H-131). Si falla `MarkAuditError`, el 500 queda auditado como `ok` (H-132, por lectura). El comentario "other errors already logged their cause" no es cierto para 404, 409, 413 y 502 (H-133). A los tests de B-45 les falta un 500 `internal error`, el 503 y mirar el `result` en el test de S-04 (H-137).
- **Tests (`revisor-tests`):** 30 mutaciones sobre B-43 a B-45 (`scratchpad/v22/tests/`), 25 mueren; de las 5 que sobreviven, 2 son equivalentes. Los tests nuevos, estables: `-race -count=20`, `-cpu 1` bajo carga y 3 corridas de integración, sin fallas.
  - Calificado Alto por el revisor: B3 (`>= 500` → `> 500`) y B3b (`>= 502`) sobreviven a todo el paquete `admin`: ningún test audita un 500 `internal error` como `error`; los tests de falla de base corren con `Audit` nil. Lo confirmé con B3b. El código hoy es correcto (el 502 de discovery va por la misma rama, verde en el compose), así que lo registro como Medio: es riesgo de regresión, no una falla (H-138).
  - Medio: ningún test manda un `X-Forwarded-Host` del cliente, así que nada prueba que se pise (G9 sobrevive); hoy lo pisa `ReverseProxy` en modo `Rewrite`, confirmado en el compose (§3). Los fakes de `breaker_test.go`, `breaker_table_test.go` y `upstream_fault_test.go` no llaman a `GotConn`: sus timeouts salen como `connection`, y G6 solo muere por ese artefacto. La lógica de `trackWrite` solo se prueba contra Postgres (H-139).
  - Bajo: `TestCA_18_9_RebuildFailureHasOneAuditRow` no mira `result` y falta el caso de `MarkAuditError` fallido (ya en H-137 y H-132); el `target` largo solo con 401 y 403 (falta un 404 con admin); sin casos de B-45 para `apikey.revoke` 404 y `apikey.create` 400; umbrales de tiempo ajustados en `TestRN_11_LocalError…` (50 ms) y `TestCA_13_7_ExpectContinue…` (1 s) (H-140).
- **Seguridad (`auditor-seguridad`):** sin Críticos ni Altos (al NUL lo calificó Medio; lo registro como Alto, ver H-127). `govulncheck`: ninguna vulnerabilidad; sin secretos en el diff ni en el historial.
  - Medio: el mismo de H-127, con PoC contra Postgres real.
  - Medio: headers de reenvío falsos que llegan al upstream (H-128, H-129), con PoC por socket real. Propone borrarlos en `Rewrite` con `equalFoldDash` y, opcional, fijar `X-Real-IP` con `httpx.ClientIP`.
  - Medio: el rate limit anónimo usa la IP completa; en IPv6 un cliente con un /64 rota de dirección y nunca llega al límite (H-134, por lectura).
  - Bajo: XFF y `X-Forwarded-Host` controlables por el cliente (H-130); la IP del rate limit no se puede falsear. La tabla de auditoría crece sin tope desde el 9090: 50 POST anónimos dejan 50 filas (H-135). Controles como `\n` o U+202E se guardan crudos en `target` (H-127).
  - B-43 y B-45 sin vías nuevas: `Del("Expect")` cubre todas las grafías; un cliente no puede provocar `errConnect` con el upstream sano; `setAudited` no deja filas dobles.
- **Rendimiento (`auditor-rendimiento`):** solo pudo leer; sin benchmarks.
  - Medio, ya existía y B-45 lo amplía: cada escritura fallida hace un `INSERT` síncrono del pool de 10 conexiones que usa también la validación de API keys con Redis caído (RNF-04), y el 9090 no tiene límite de tasa. Los 401 en masa ya podían saturarlo; lo nuevo pide un token válido (H-135).
  - Medio, ya existía: `audit_log` sin retención (T-95, v1.1).
  - Bajos: `clipTarget` achica el índice de `target` (≤ 515 B); `Del("Expect")` sin allocs; el `GotConn` suma ~2 allocs por intento, estimado (H-136). Con Postgres lento, un 500 espera hasta 5 s más por el `INSERT` de auditoría.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `9ca0c66..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-127 | Alto | B-44 incompleto: un `target` con NUL o UTF-8 inválido hace fallar el `INSERT` de auditoría (Postgres rechaza `0x00` y las secuencias inválidas en `text`, SQLSTATE 22021). El `target` sale de `PathValue`, ya decodificado (`%00`, `%FF`), o del `name` del JSON de `register`. Un cliente sin token prueba tokens en el 9090 con `%00` en el path y ningún 401 deja fila: incumple RN-14 y CA-23.2. Con `ADMIN_TOKEN`, el mismo path da 500 en vez de 404 (también falla la consulta del catálogo) y tampoco deja fila. Además, `\n` o U+202E se guardan crudos y pueden mostrar filas engañosas en una exportación | Compose §3 (0 filas, 22021 en el log). `TestPoC_UnstorableTargetEvadesAudit`. `audit/write.go:37`, `:57-66`, `admin/audit.go:91`, `admin/register.go:16` | B-xx (v1.0): en `clipTarget`, `strings.ToValidUTF8(t, "�")` y reemplazar los controles C0/C1 (NUL incluido) por `�` antes de recortar; en el catálogo, un nombre o id con NUL o UTF-8 inválido es 404 sin consultar la base. Test de integración con `%00`, `%FF` y `%C3%28` (401, 403, 400 y 404, una fila cada uno) |
| H-128 | Medio | Las variantes con `_` de `X-Forwarded-For`, `-Host` y `-Proto` llegan intactas al upstream: `ReverseProxy` y `setForwarded` solo tocan los nombres canónicos. WSGI, PHP y Rack las leen como la misma variable `HTTP_X_FORWARDED_*` y suelen dejar ganar a la con `_`, así que un cliente no confiable vuelve a fijar `https` o su IP. Anula S-06 en esos upstreams; es la misma clase que B-25 cerró para `X-User-ID` | Compose §3 (`X_forwarded_proto: https` en `echo`), `TestPoC_ForwardedHeadersFromClient`. `proxy.go:190-207` | B-xx: en `Rewrite`, borrar las claves que con `equalFoldDash` coincidan con `X-Forwarded-For`, `-Host`, `-Proto` y `Forwarded` antes de `setForwarded`. Test con las tres variantes |
| H-129 | Medio | Otros headers de reenvío del cliente llegan siempre al upstream, con o sin `TRUSTED_PROXIES`: `X-Forwarded-Prefix` (Spring arma redirects y links con `//evil.example/…`), `-Port`, `-Ssl` y `-Scheme` (Rails y Spring arman URLs `https` aunque el gateway mande `-Proto: http`), `-Server`, `X-Real-IP` y `True-Client-IP` (IP elegida por el cliente). La spec no los nombra; C-11 descartó el 400 por `X-Forwarded-Prefix` porque no enruta, sin evaluar el armado de URLs | Compose §3 y `TestPoC_ForwardedHeadersFromClient` | `/cambio` sobre CA-04.5: borrarlos salvo desde `TRUSTED_PROXIES`; opcional, fijar `X-Real-IP` con `httpx.ClientIP` y `X-Forwarded-Prefix` = `public_prefix` cuando hay `strip_prefix` |
| H-130 | Bajo | Desde un peer no confiable, `X-Forwarded-For` conserva la cadena del cliente (`6.6.6.6, <peer>`), como pide CA-04.5, y `X-Forwarded-Host` es el `Host` del cliente (S-06). Un upstream que lea la primera IP o arme links absolutos con el host queda expuesto. La IP del rate limit no se puede falsear (`ClientIP` lee de derecha a izquierda solo desde `TRUSTED_PROXIES`) | Compose §3 | `/cambio` sobre CA-04.5: con peer no confiable, XFF = solo el peer. El host, con HU-35 o una allowlist |
| H-131 | Bajo | `newTransport` hereda de `DefaultTransport` el `TLSHandshakeTimeout` de 10 s (y el dial de 30 s). Con `timeout_ms` > 10 s (se admite hasta 300 000), un handshake colgado se corta a los 10 s y net/http devuelve su propio timeout: no hay `errConnect` y sale `reason="timeout"`, contra CA-29.4. El intento tiene menos tiempo que el `timeout_ms` de CA-13.7 | `TestV22_LongTimeoutTLSHangReason` (502 a los 10,01 s, `reason="timeout"`). `transport.go:312-323`, `:218-231`, `proxy.go:23` | B-xx: clasificar `connection` por `asked && !connected` ante cualquier error, no solo cuando dispara el timer; en `newTransport`, `TLSHandshakeTimeout = 0` (manda `timeout_ms`) o documentar el tope como detalle |
| H-132 | Bajo | En S-04, `setAudited` se marca aunque `MarkAuditError` haya fallado: la fila queda `ok` mientras el cliente recibe 500, y `trackWrite` no agrega la de `error` | Revisor, por lectura (`server.go:191-194`) | Marcar solo si `MarkAuditError` devolvió nil |
| H-133 | Bajo | Las escrituras de admin que fallan con 404, 409, 413 o 502 de discovery no tienen línea de log: `written` no las loguea y el comentario de `trackWrite` (y la nota de B-45) dicen que ya lo hacen | Revisor (`admin/audit.go:110`, `server.go:166-175`) | WARN para todo 4xx en `trackWrite`, o corregir el comentario y la nota |
| H-134 | Medio | Rate limit anónimo por IP completa: en IPv6, un cliente con un /64 (lo normal) rota de dirección en cada request y nunca llega al límite de la ruta; además crea una clave de Redis por dirección. Ya existía | Auditor de seguridad, por lectura (`gateway/ratelimit.go:36`, `ratelimit/limiter.go:27`) | `/cambio` de CA-12.7: en IPv6, la clave es el /64. v1.1 |
| H-135 | Medio | El 9090 no tiene límite de tasa ni de concurrencia, y cada escritura que falla hace un `INSERT` síncrono de auditoría desde el pool de 10 conexiones que comparte con la validación de API keys con Redis caído (RNF-04). Los 401 en masa ya podían saturarlo; B-45 suma los fallos con token válido. Sin retención (T-95), la tabla crece sin tope: 50 POST anónimos, 50 filas. Depende de que el 9090 no esté expuesto (RNF-07) | Auditores de rendimiento y seguridad (`TestPoC_AnonymousRowsPerRequest`). `admin/audit.go:112-121`, `config.go:45` | Un semáforo de escrituras en vuelo en el 9090, o un pool chico propio para la auditoría de fallos; límite por IP para los 401. v1.1, con T-95 |
| H-136 | Bajo | Costo de B-43 sin medir: el `GotConn` suma un `atomic.Bool` y una closure por intento (~2 allocs, estimado) | Auditor de rendimiento, por lectura (`transport.go:290-294`) | Benchmark del handler contra `9ca0c66` (comandos en el informe del auditor). v1.1, con H-124 |
| H-138 | Medio | Ningún test audita un 500 `internal error` (falla de base, CA-18.9) como `error`: las mutaciones `>= 500` → `> 500` y `>= 502` sobreviven a todo el paquete `admin`, y los tests de falla de base corren con `Audit` nil. El código hoy es correcto. El revisor de tests lo calificó Alto; queda Medio porque no hay falla, solo riesgo de regresión | Revisor de tests (B3, B3b); B3b confirmado por mí: `ok` con la mutación | Test unitario con un Registry falso que devuelve `errors.New("db down")` y un `Auditor` falso: 500 y una entrada `error`; mismo test para el `default` de `keyResult`. Con la tarea de H-127 |
| H-139 | Medio | Huecos de test del reenvío y de los fakes: ningún test manda un `X-Forwarded-Host` del cliente (G9 sobrevive; hoy lo pisa `ReverseProxy` en `Rewrite`, confirmado en el compose); los fakes de upstream fuera de `fakeUpstream` no llaman a `GotConn` y clasifican los timeouts de headers como `connection`; la lógica pura de `trackWrite` solo se prueba con Postgres (~50 s) | Revisor de tests (`gateway_test.go:144`, `breaker_test.go:265/477`, `breaker_table_test.go:357/467`, `upstream_fault_test.go:39/161`) | `X-Forwarded-Host: evil.example` en `TestCA_04_5_…` (con H-128); un helper `traceConn` para todos los fakes y un unitario de `failReason` antes y después de `GotConn` (con H-131); tabla unitaria de `trackWrite` con un `Auditor` falso (con H-138) |
| H-140 | Bajo | Más huecos de test: el `target` largo solo con 401 y 403 (falta un 404 con admin), sin casos de B-45 para `apikey.revoke` 404 y `apikey.create` 400, y umbrales de tiempo ajustados en `TestRN_11_LocalErrorWithRetriesIsNotRetried` (50 ms con `-race`) y `TestCA_13_7_ExpectContinue…` (1 s), estables hoy | Revisor de tests | Con H-127 los de auditoría; los umbrales, medir intentos y `gateway_retries_total` en vez del tiempo. v1.1 |
| H-137 | Bajo | Huecos de test de B-45: falta un 500 `internal error` y el 503 `routes not loaded` en `TestCA_23_1_FailedWritesAreAudited`, y `TestCA_18_9_RebuildFailureHasOneAuditRow` cuenta filas sin mirar `result = error` | Revisor | Con la tarea de H-127 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-118 | — | Cerrado por B-43: 6 × 200 con `Expect` en el compose (§3) |
| H-125 | — | Cerrado por B-43 (A3 y M1 mueren) |
| H-126 | — | La parte del `reason` se cerró con B-43 para `timeout_ms` ≤ 10 s (ver H-131). El resto va a la v1.1 |
| H-38 | — | Cerrado por B-44 y B-45, salvo el `target` no almacenable (H-127). La retención queda en T-95 (v1.1, bloqueada hasta `/cambio` de RN-14) |
| H-10 | — | Cerrado: `TestCA_33_1_*` pasa en local con internet (§3) |
| H-47 | — | Cerrado: en local, `go mod download` anda en el `docker build` (6,9 s); es del sandbox |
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
| H-75 a | Medio | Sigue (necesita `/cambio` o riesgo aceptado) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37, H-39, H-42, H-43, H-46 | Medio | Siguen. H-46 espera la decisión del usuario |
| H-05, H-06, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 2 ❌ (CA-23.1/23.2/RN-14 por H-127 y CA-29.4 por H-131) y 1 Alto abierto (H-127).
- **Lo que se cerró:** H-118 y H-125 (B-43), H-38 salvo H-127 (B-44, B-45), y H-10 y H-47 por las pruebas locales del usuario. CA-13.7, CA-14.5 y CA-33.1 vuelven a ✅, confirmados contra el compose o en local.
- **Alto, nuevo:** H-127. B-44 acota el largo del `target`, pero no los bytes que Postgres no guarda en `text`: con `%00` en el path, un cliente sin token prueba tokens sin dejar filas.
- **❌ por un Bajo:** CA-29.4 (H-131), solo con `timeout_ms` > 10 s.
- **`X-Forwarded-*`, lo que pidió el usuario:** `-Host` y `-Proto` se pisan como dicen CA-04.5 y CA-04.6, y `Forwarded` se borra. XFF se agrega a la cadena del cliente, como dice CA-04.5 (H-130). Las variantes con `_` (H-128) y los no estándar como `X-Forwarded-Prefix` o `X-Real-IP` (H-129) pasan intactos.
- **Medios, propuesta:** H-128 como B-xx en la v1.0 (bug de la clase de B-25); H-138 y H-139 (tests) dentro de esas tareas; H-129 y H-130 a `/cambio` de CA-04.5; H-134 y H-135 a la v1.1.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-127, con H-137 y H-138 | Alto (❌ de CA-23.1/23.2) | B-46 (v1.0) |
| H-131, con los fakes de H-139 | Bajo (❌ de CA-29.4) | B-47 (v1.0) |
| H-128, con el test de `X-Forwarded-Host` de H-139 | Medio | B-48 (v1.0) |
| H-129, H-130 | Medio / Bajo | C-13 (spec v2.3: CA-04.5 y CA-04.8), aprobado: T-96 (v1.0), hecha el 2026-10-20. En Kubernetes, `TRUSTED_PROXIES` con el CIDR del Ingress o del balanceador |
| H-132 a H-136, H-140 | Bajo / Medio | v1.1 |

B-46, B-47 y B-48 quedaron hechas el 2026-10-20. Para volver a APTO falta una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Siguen: revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a); el requisito de S-39 (upstreams con el override de método desactivado, H-89); revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97).
- Se levanta la de la vigesimoprimera (rutas con body y `timeout_ms` < 1000 delante de upstreams que no mandan `100 Continue`): B-43 cierra H-118.
- Se suman, hasta resolver H-127 a H-129: el 9090 solo alcanzable desde la red de administración (RNF-07, también por H-135); un proxy delante del gateway que descarte las variantes con `_` y los `X-Forwarded-*` no estándar del cliente, o upstreams que no los lean; y `timeout_ms` ≤ 10 s en las rutas a upstreams `https://` (H-131).
