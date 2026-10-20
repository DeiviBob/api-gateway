# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-20
> Alcance: toda la v1.0: Fases 0 a 5 y Fase 8 (T-01 a T-48, T-64 a T-79, T-81 a T-91, T-93, T-94, T-96, B-01 a B-48): HU-01 a HU-33, RN y RNF que aplican · Spec v2.3 · Última tarea incluida: T-96 (rama `claude/beautiful-bohr-fa5viz`, `258b25a`)

Vigesimotercera verificación, candidata a la 1.0.0. Lo nuevo desde la vigesimosegunda (`35f8a1b` en código) son B-46 (saneo del `target` de auditoría), B-47 (`timeout_ms` manda sobre los timeouts de conexión del pool), B-48 (grafías con `_` de los headers de reenvío) y T-96 (C-13: headers de reenvío y de IP, CA-04.5 y CA-04.8). La vigesimosegunda (NO APTO) quedó en git.

**Base:** el PR [DeiviBob/api-gateway#17](https://github.com/DeiviBob/api-gateway/pull/17) no está mergeado: `main` sigue en `cc8c0e1`. Esta verificación corre sobre el HEAD de la rama. Las pruebas locales del usuario (CA-33.1 y el `go mod download`) corrieron sobre `main`; ninguna tarea nueva toca lo que prueban.

**Criterio del usuario para esta verificación:** si no hay Críticos ni Altos, los Medios y Bajos van a la v1.1 y el resultado es APTO para `/entregar` 1.0.0.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 372 tests de primer nivel pasan / 0 fallan (537 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 492 pasan / 0 fallan (701 con subtests) |
| E2E (sandbox) | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_*` necesita internet. En local, con internet, pasa (§3) |
| Alertas | `make rules` | SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 519 040 bytes (límite 20 MB). En el sandbox con `go mod vendor`; en local `go mod download` anda (§3) |
| CI del PR #17 | `test`, `lint`, `image`, `rules` en `258b25a` | Todo en verde |
| Benchmark | — | No se corrió: el auditor de rendimiento solo podía leer. Estima 2 o 3 allocs más por request por T-96 (H-148) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.9, 01.11, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.10, CA-01.12, RN-29, CA-18.11 | `TestRN_29_*`, `ambiguity_integration_test.go` | ✅ | Siguen los pares de antes de C-09 (H-94 a) |
| CA-01.13 | `TestCA_01_13_*` | ✅ | |
| CA-02.1 a 02.5 | `weight_test.go`, `TestCA_02_*`, discovery | ✅ | |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `realnet_test.go`, integración | ✅ | |
| CA-04.1 a 04.4, 04.7 | `TestCA_04_*` | ✅ | |
| CA-04.5 | `TestCA_04_5_*` (4), `TestCA_04_8_*` (2), manual §3 | ✅ | H-130 cerrado (T-96): desde un peer no confiable, XFF y `X-Real-IP` son el peer; `X-Forwarded-Prefix` es el prefijo quitado. Compose sin y con `TRUSTED_PROXIES` |
| CA-04.6, S-06 | `TestCA_04_6_*`, `TestS_06_*`, manual §3 | ✅ | H-128 cerrado (B-48). Desde un proxy confiable, `-Proto` toma el primer valor (H-146) |
| CA-04.8 | `TestCA_04_8_*` (2), PoC de seguridad, manual §3 | ✅ | H-129 cerrado (T-96) para la lista de CA-04.8. Fuera de la lista pasan 18 headers de reenvío o de IP del cliente (`X-Client-IP`, `X-Forwarded-Uri`, `X-Original-Host`…; H-142) |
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
| CA-13.7 | `TestCA_13_7_*` (5), `TestCA_29_4_HandshakePastTenSeconds…` | ✅ | H-131 cerrado (B-47): `timeout_ms` manda sobre el handshake. Pero el dial y el handshake del intento cortado siguen vivos sin límite (H-141) |
| CA-14.1 a 14.4, 14.6, 14.7 | `TestC10_T*`, `breaker_test.go` | ✅ | |
| CA-14.5, RN-11 | `TestCA_14_5_*`, `TestRN_11_*` | ✅ | |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | `TestCA_15_5_*` sigue frágil (H-106) |
| CA-16.1 a 16.14 | `TestCA_16_*`, integración | ✅ | Siguen H-73, H-75 a y H-84 |
| CA-17.1 a 17.9 | `discovery_test.go`, `sync_integration_test.go`, `TestCA_17_*` | ✅ | Sigue H-97 |
| CA-18.1 a 18.8, 18.10 | `TestCA_18_*`, `routes_integration_test.go` | ✅ | |
| CA-18.9, S-04 | `TestCA_18_9_*` (2) | ✅ | Si además falla `MarkAuditError`, la fila queda `ok` y no se agrega la de `error` (H-132) |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, CA-23.2, RN-14 | `TestCA_23_1_*` (6), `TestCA_23_2_*`, manual §3 | ✅ | H-127 cerrado (B-46): `%00`, `%FF` y `%0A` dejan su fila saneada en el compose (401, 403 y 404). Los caracteres de formato Unicode (U+202E) se guardan crudos (H-147) |
| CA-23.3 a 23.5 | `audit_integration_test.go`, manual §3 | ✅ | `GET /gateway/audit?target=%00` da 500 (H-143) |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e | ✅ | |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go` | ✅ | Sigue H-114 |
| CA-27.1 a 27.9 | `config_test.go`, `TestB_31_*` | ✅ | |
| CA-28.1 a 28.5 | `logging_test.go`, `websocket_test.go` | ✅ | |
| CA-28.6 | `admin_test.go` | ✅ | Las escrituras de admin que fallan con 404, 409, 413 o 502 no tienen línea de log (H-133) |
| CA-29.1 a 29.3, 29.5, 29.6 | `metrics_test.go`, `breaker_test.go` | ✅ | |
| CA-29.4 | `TestCA_29_4_*` (incluye `tlsTimeout` y `HandshakePastTenSeconds…`), `TestCA_13_1_*` | ✅ | H-131 cerrado (B-47) |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` en local (§3) | ✅ | Prueba local del usuario |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, depguard | ✅ | `internal/routing` no cambió. Siguen H-74 y H-91 |
| RNF-04 | T-87 | ✅ | El `INSERT` de auditoría de B-45 sale del mismo pool (H-135) |
| RNF-06, RNF-07 | `shutdown_test.go`, `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | Cumple la configuración del pool. Pero desde B-47 los dials y handshakes TLS colgados no se liberan nunca (H-141) |


**Resumen:** 49 ✅ · 0 ❌ · 0 ⚠️.

## 3. Prueba manual
**En local, por el usuario** (macOS, Docker, con internet, sobre `main` `cc8c0e1`):

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `go test -tags e2e ./test/e2e/... -run TestCA_33_1 -v` (CA-33.1) | PASS | ✅ `TestCA_33_1_ProxiesToPublicHTTPSUpstream` en 0,89 s |
| `docker build` con `go mod download` (H-47) | Funciona | ✅ Solo falla en el sandbox |

**En el sandbox:** compose (`gateway`, `echo`, `postgres`, `redis`, `prometheus`) con secretos de prueba (`openssl rand -hex 32`). Para H-141, un listener en el host (`scratchpad/v23/manual/mute.py`, `:9443`) que acepta TCP y nunca contesta, y un servicio `mute` con la ruta `/mute/x` (`timeout_ms 200`, `retry_count 0`, `cb_max_failures 1000`) contra `https://host.docker.internal:9443`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `DELETE /gateway/services/x%00y` sin token (B-46) | 401 y una fila | ✅ 401, una fila `denied` con `target` `x�y` |
| `DELETE /gateway/services/x%FFy` con el token readonly | 403 y una fila | ✅ |
| `DELETE /gateway/services/x%00y` con `ADMIN_TOKEN` | 404 y una fila | ✅ 404 (en la vigesimosegunda, 500 y 0 filas) |
| `POST /gateway/services/a%0Aadmin/deactivate` sin token | 401 y una fila sin el salto de línea | ✅ `target` `a�admin` |
| `GET /gateway/audit?target=x%00y` | 400 o una página vacía | ❌ 500 (H-143) |
| `GET /echo/hello` desde un peer no confiable con `X-Forwarded-For`, `X-Real-IP`, `X_Real_IP`, `X-Forwarded-Prefix: //evil.example`, `X-Forwarded-Ssl`, `X_Forwarded_Proto` (T-96, B-48) | Solo los del gateway | ✅ `X-Forwarded-For` y `X-Real-Ip` = `172.18.0.1`, `X-Forwarded-Prefix: /echo`, `-Proto: http`; ninguno del cliente |
| Lo mismo con `X-Client-IP`, `X-Forwarded-Uri: /admin` y `X-Original-Host: evil.example` | No están en CA-04.8 | Llegan intactos (H-142) |
| 100 `GET /mute/x` concurrentes contra el upstream colgado (H-141) | 502 a tiempo, y los descriptores vuelven a la base | 100 × 502 a tiempo; el proceso del gateway pasa de 15 a 116 descriptores abiertos y sigue en 116 unos 3 minutos después |

Además, en proceso (vía `-overlay`):
- `TestV23_HangingHandshakeLeak` (`scratchpad/v23/conf/`): pool real contra `hangingTLS`, `timeout_ms` 100, 50 requests (5 llegan al upstream antes de que abra el circuito). En HEAD quedan 10 goroutines vivas a los 12 s. Con los timeouts de `DefaultTransport` de antes de B-47, vuelven a la base a los 10 s.
- `TestReviewerHandshakeLeak` (revisor) y `TestPoC23_TLSHandshakeRetention` (auditor de seguridad): 30 requests concurrentes dejan 30 sockets y 93 goroutines vivos a los 14 s (3 antes de empezar). Los corrí yo.
- `TestPoC23_UnlistedForwardingHeaders`: 18 headers fuera de la lista de CA-04.8 llegan con el valor del cliente. Lo corrí yo.

## 4. Revisión de código
Ningún revisor modificó el repo. Confirmé yo cada hallazgo marcado como confirmado.
- **General (`revisor`):** B-46 y T-96 cumplen CA-23.1, CA-23.2, CA-04.5 y CA-04.8 en el camino normal.
  - Alto: B-47 quitó los timeouts del dial y del handshake TLS creyendo que el contexto de la request los corta, pero `net/http` hace el dial con `context.WithoutCancel` (`transport.go:1596` de go1.27): el intento devuelve 502 a tiempo y el dial sigue. Un upstream que acepta TCP y no contesta deja sockets y goroutines para siempre; con un SYN descartado, hasta ~127 s. La nota de B-47 ("el plazo de la request sigue acotando todo") es incorrecta. Confirmado en proceso y en el compose (H-141).
  - Bajo: `GET /gateway/audit?target=%00` da 500 (H-143); un `AddRequestHeader` del operador con un nombre de CA-04.8 se pisa en silencio (H-144); los trailers gRPC de request no pasan por el saneo de CA-04.8 y llegan con valor vacío (H-145).
- **Tests (`revisor-tests`):** 32 mutaciones sobre B-46 a B-48 y T-96 (`scratchpad/v23/tests/`): 22 mueren, 4 sobreviven y son equivalentes, 6 sobreviven con hueco real. Docker anduvo: la integración corrió contra Postgres real. Los tests nuevos, estables: `-race -count=50 -shuffle=on -cpu 1,4`, integración `-count=5 -shuffle=on` y el realnet de 10,5 s `-count=3`.
  - Medio: C01 (sin la guarda de UTF-8 inválido de `serviceWrite`) sobrevive, porque el único caso con UTF-8 inválido usa el token readonly, que se rechaza antes del registro. Sin la guarda, `DELETE /gateway/services/x%FF` con admin vuelve a dar 500. Confirmé el test propuesto: pasa en HEAD y con C01 da 500 (H-149).
  - Medio: ningún test hace un dial que tarde (todos los listeners locales aceptan al instante): sobreviven un dialer con `Timeout` de 50 ms (P04) y el dial de 30 s de antes (P02). Propone `TestCA_13_7_DialGetsAllOfTimeoutMS` con un listener de backlog 0 que descarta los SYN (H-150).
  - Bajo: `TLSHandshakeTimeout` finito mayor que `timeout_ms` no se detecta (P03); falta el caso de proxy confiable sin XFF; la cadena del test de proxy confiable no distingue "primera IP" de "primera no confiable desde la derecha"; el comentario de `TestCA_29_4_UpstreamErrorReasons` atribuye a B-47 un caso que ya pasaba con B-43 (H-151).
- **Seguridad (`auditor-seguridad`):** sin Críticos ni Altos (a la fuga la califica Medio; la registro como Alto, ver H-141). `govulncheck`: ninguna vulnerabilidad; sin secretos en el diff, el historial ni los archivos versionados. La IP del rate limit y `X-Real-IP` no se pueden falsear.
  - Medio: el mismo de H-141, con PoC.
  - Medio: CA-04.8 es una lista cerrada; 18 headers de reenvío o de IP fuera de ella llegan con el valor del cliente (`Client-IP`, `X-Client-IP`, `X-Cluster-Client-IP`, `CF-Connecting-IP`, `X-Forwarded-Uri`, `-Method`, `X-Original-Host`, `X-Host`, `Front-End-Https`…). Un forward-auth que lea `X-Forwarded-Uri` o `-Method` decide sobre algo falso (H-142).
  - Bajo: desde un proxy confiable se conserva lo que el proxy deja pasar (nginx-ingress no toca `True-Client-IP`) y `-Proto` toma el primer valor (H-146); `clipTarget` deja pasar caracteres de formato Unicode como U+202E (H-147); trailers gRPC (H-145).
- **Rendimiento (`auditor-rendimiento`):** solo pudo leer; sin benchmarks.
  - Medio: el mismo de H-141, desde la operación: no ocupa el pool (`MaxConnsPerHost` 0), pero cada intento que vence conectando pierde una o dos goroutines y un descriptor, y crece sin techo hasta `ulimit -n`.
  - Bajos: `X-Real-IP` no está en forma canónica (un alloc por request), `RemoteAddr` se parsea 3 veces y `ClientIP` corre dos veces detrás de un proxy confiable, y el recorrido de headers contra dos listas; todo estimado (H-148). B-46 sin costo.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `35f8a1b..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-141 | Alto | Regresión de B-47: el pool ya no tiene timeout de dial ni de handshake TLS, y `net/http` hace el dial con `context.WithoutCancel` (solo `CloseIdleConnections` lo cancela, y el gateway no la llama). `timeout_ms` y el plazo cortan el intento a tiempo, pero el dial y el handshake siguen: un upstream `https://` que acepta TCP y no contesta deja un socket y dos o tres goroutines **para siempre** por cada intento que llegó a conectar; con un SYN descartado, hasta el tope del kernel (~127 s, antes 30 s). El breaker no frena las requests ya en vuelo: una ráfaga contra un upstream colgado retiene un descriptor por request, y cada sondeo del semiabierto suma otro. Con el tiempo agota `ulimit -n` y tumba todas las rutas. Lo califica Alto el revisor y Medio los auditores; queda Alto por no tener techo | Compose §3: 15 → 116 descriptores, sin bajar a los 3 min. `TestV23_HangingHandshakeLeak` (HEAD: 10 goroutines vivas a los 12 s; con los timeouts de antes, 0 a los 10 s), `TestReviewerHandshakeLeak`, `TestPoC23_TLSHandshakeRetention` (30 sockets y 93 goroutines a los 14 s). `proxy.go:30-31` | B-xx (v1.0): `Dialer.Timeout` y `TLSHandshakeTimeout` con un tope ≥ cualquier `timeout_ms` efectivo: el plazo de la request (`Options.RequestDeadline`, ningún intento vive más) o el máximo de `timeout_ms` (300 s, pasando la constante a `config`). Así CA-13.7 y CA-29.4 siguen como están y el dial huérfano termina. Test con el pool real que mida goroutines y sockets después del tope. Corregir la nota de B-47 y D-08 |
| H-142 | Medio | CA-04.8 es una lista cerrada, y otros 18 headers de reenvío o de IP llegan al upstream con el valor del cliente, también con `_`: de IP (`Client-IP`, `X-Client-IP`, `X-Cluster-Client-IP`, `CF-Connecting-IP`, `Fastly-Client-IP`, `X-ProxyUser-Ip`, `X-Original-Forwarded-For`, `X-Forwarded`, `Forwarded-For`, `X-Forwarded-By`), de host (`X-Original-Host`, `X-Host`), de URL y método (`X-Forwarded-Uri`, `-Path`, `-Method`) y de esquema (`X-Forwarded-Protocol`, `X-Url-Scheme`, `Front-End-Https`). Cumple la letra de CA-04.8 | Compose §3 (`X-Client-IP`, `X-Forwarded-Uri`, `X-Original-Host`), `TestPoC23_UnlistedForwardingHeaders` | `/cambio` de CA-04.8: regla por patrón (todo nombre con `forwarded`, `client-ip`, `real-ip` o `connecting-ip`, todo `x-original-*`, más `x-host`, `x-url-scheme`, `front-end-https` y `x-proxyuser-ip`), conservando solo los canónicos de `proxyHeaders` desde un proxy confiable |
| H-143 | Bajo | `GET /gateway/audit?target=%00` (o `%FF`, también en `actor` y `action`) da 500: el filtro llega crudo a Postgres (22021). Y como el `target` se guarda saneado o recortado, filtrar por el valor original no encuentra la fila | Compose §3; revisor (`admin/audit.go:146`, `audit/query.go:66`) | Aplicar `clipTarget` al filtro (así coincide con lo guardado), o 400 si no es UTF-8 válido |
| H-144 | Bajo | `applyFilters` corre antes que `setForwarded`: un `AddRequestHeader` del operador con un nombre de CA-04.8 se borra o se pisa en silencio, y un `RemoveRequestHeader X-Real-IP` no tiene efecto. CA-04.8 habla del valor "del cliente" | Revisor (`proxy.go:64`, `:219-228`) | Rechazar esos nombres al validar los filtros (CA-11.4) o documentar que los fija el gateway |
| H-145 | Bajo | En gRPC, los trailers de request solo pierden los de identidad: `X-Real-IP`, `X-Forwarded-For`, `X_Forwarded_Proto`… llegan al upstream como claves con valor vacío. Hoy no es explotable porque `Clone` no propaga los valores, lo que además indica que los trailers gRPC de request no llegan con su valor (a revisar contra CA-41.3) | Revisor (`trailer_test.go`) y auditor de seguridad (`TestPoC23_GRPCTrailerForwarded`); `proxy.go:67-72` | En gRPC, aplicar a los trailers el borrado de `gatewayHeaders` y `proxyHeaders`; revisar el reenvío de trailers |
| H-146 | Bajo | Desde un proxy confiable se conservan `True-Client-IP`, `X-Forwarded-Port` y demás con todos sus valores (nginx-ingress no toca `True-Client-IP`, así que llega el del cliente), y `X-Forwarded-Proto` toma el primer valor: un proxy que agrega en vez de pisar deja ganar al cliente. Riesgo aceptado por la spec | Auditor de seguridad (`proxy.go:223-226`, `:245`) | Documentar en S-06 que el proxy debe pisar estos headers; para `-Proto`, tomar el último valor |
| H-147 | Bajo | `clipTarget` usa `unicode.IsControl` (solo Cc): U+202E, U+2066 a U+2069, U+200B, U+2028 y U+2029 se guardan crudos y sirven para filas engañosas en una vista o exportación | Auditor de seguridad (`audit/write.go:64`) | Reemplazar también `unicode.Cf`, `Zl` y `Zp` por U+FFFD |
| H-149 | Medio | La guarda de UTF-8 inválido de `serviceWrite` (B-46) no tiene test: su único caso usa el token readonly y no llega al registro. Sin la guarda, `DELETE /gateway/services/x%FF` con `ADMIN_TOKEN` da 500, el síntoma de H-127. El código hoy es correcto | Revisor de tests (C01); el test propuesto pasa en HEAD y con C01 da 500, lo corrí yo | Sumar a `TestCA_23_1_UnstorableTargetIsAudited` los casos 404 de admin con `%FF` y con `%C3%28` en `deactivate` (`scratchpad/v23/tests/prop/`). Con la tarea de H-141 |
| H-150 | Medio | Ningún test hace un dial que tarde: un dialer con `Timeout` de 50 ms o el de 30 s de antes de B-47 pasan toda la suite. CA-13.7 (la conexión cuenta en `timeout_ms`) solo está probado para el handshake TLS | Revisor de tests (P02, P04) | `TestCA_13_7_DialGetsAllOfTimeoutMS` (listener de backlog 0, `//go:build linux`, `t.Skip` si el kernel no descarta el SYN) y un unitario que fije los timeouts de `newTransport`. Con la tarea de H-141, que cambia esos mismos valores |
| H-151 | Bajo | Más huecos de test: un `TLSHandshakeTimeout` finito mayor que `timeout_ms` no se detecta (P03); falta proxy confiable sin XFF (XFF y `X-Real-IP` = peer); la cadena `198.51.100.1, 10.0.0.9` no distingue la primera IP de la primera no confiable desde la derecha; un comentario de `TestCA_29_4_UpstreamErrorReasons` atribuye a B-47 un caso de B-43 | Revisor de tests | v1.1, salvo lo que entre con la tarea de H-141 |
| H-148 | Bajo | Costo de T-96 sin medir: `X-Real-IP` no está en forma canónica (un alloc), `RemoteAddr` se parsea 3 veces y `ClientIP` corre dos veces por request anónima detrás de un proxy confiable; de 2 a 3 allocs más por request, estimado | Auditor de rendimiento, por lectura (`proxy.go:216`, `:236-239`, `ratelimit.go:36`) | Escribir `X-Real-Ip`; medir con el benchmark del informe del auditor y, si pesa, calcular la IP una vez. v1.1, con H-124 y H-136 |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-127 | — | Cerrado por B-46 (compose §3). Quedan H-143 y H-147 |
| H-128 | — | Cerrado por B-48 |
| H-129, H-130 | — | Cerrados por T-96 (C-13) para la lista de CA-04.8 (compose §3). Queda H-142 |
| H-131 | — | Cerrado por B-47, que trajo H-141 |
| H-137, H-138, H-139 | — | Cerrados (B-46, B-47, B-48) |
| H-132 a H-136, H-140 | Bajo/Medio | Siguen; van a la v1.1 |
| H-126 | — | La parte del `reason` se cerró con B-43 para `timeout_ms` ≤ 10 s (ver H-131). El resto va a la v1.1 |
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
| H-75 a | Medio | Riesgo para la v1.1, por el criterio del usuario (Medios y Bajos a la v1.1) |
| H-76, H-77, H-78 | Bajo | Siguen; van a la v1.1 |
| H-64 | Medio | Parcial; sigue el lookup de API key antes del rate limit |
| H-34, H-35, H-37, H-39, H-42, H-43, H-46 | Medio | Siguen; van a la v1.1 por el criterio del usuario (H-46 incluido) |
| H-05, H-06, H-11, H-13, H-15, H-16, H-18 a H-21, H-23 a H-26, H-44, H-45 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: la matriz no tiene ❌ ni ⚠️ (49 ✅), pero hay 1 Alto abierto (H-141). Con el criterio del usuario, alcanza con que se cierre H-141 para que el resto (Medios y Bajos) vaya a la v1.1 y la versión quede APTA para `/entregar` 1.0.0.
- **Lo que se cerró:** H-127 (B-46), H-128 (B-48), H-129 y H-130 (T-96), H-131 (B-47) y los huecos de test de H-137 a H-139. Confirmado contra el compose.
- **Alto, nuevo:** H-141. B-47 quitó los timeouts de conexión del pool suponiendo que el contexto de la request corta el dial, y `net/http` no lo hace: un upstream colgado retiene descriptores y goroutines sin techo. Es una regresión con evidencia en proceso y en el compose, y se arregla con un tope en el pool sin tocar la spec.
- **Medios, nuevos:** H-142 (headers de reenvío fuera de la lista de CA-04.8), que pide `/cambio`, y H-149 y H-150 (huecos de test de B-46 y B-47), que conviene sumar a la tarea de H-141.
- **Para la v1.1, por el criterio del usuario:** H-142 a H-148, H-151 y todos los Medios y Bajos de §5.2. Eso incluye los que esperaban decisión: H-46 y H-75 a quedan como riesgo para la v1.1.

**Plan decidido por el usuario:**

| Hallazgo | Severidad | Decisión |
|---|---|---|
| H-141, con H-149 y H-150 | Alto | B-49 (v1.0): tope de dial y de `TLSHandshakeTimeout` del pool = `REQUEST_DEADLINE_MS` (lo máximo que vive una request), no el `timeout_ms` de la ruta. Con un test permanente de fugas: goroutines y descriptores contra un upstream que acepta TCP y no contesta, que vuelven a la base después del tope |
| H-142 a H-148, H-151 | Medio / Bajo | v1.1 (H-142 con su `/cambio` de CA-04.8) |
| Medios y Bajos de §5.2 (H-46 y H-75 a incluidos) | Medio / Bajo | v1.1 |

Para volver a APTO: B-49 hecha y una nueva `/verificar`.

**Condiciones de entrega** (si se entregara así):
- Siguen: revisión manual de los pares HEAD/GET de distinta auth guardados antes de C-09 (H-94 a); el requisito de S-39 (upstreams con el override de método desactivado, H-89); revisar a mano las duplicadas de antes de C-08 con `pinned_fields` antes de re-registrar (H-97); el 9090 solo desde la red de administración (H-135).
- En Kubernetes, `TRUSTED_PROXIES` con el CIDR del Ingress o del balanceador (S-06).
- Se levanta la del proxy que descarte los `X-Forwarded-*` no estándar y `X-Real-IP` (T-96), salvo para los headers de H-142: hasta su `/cambio`, upstreams que no los lean o un proxy que los descarte.
- Se suma, hasta resolver H-141: monitorear `process_open_fds` y `go_goroutines` del gateway, y reiniciarlo si crecen con un upstream caído.
