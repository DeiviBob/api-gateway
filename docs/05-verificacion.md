# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-18
> Alcance: todo lo implementado: Fases 0 a 5 (T-01 a T-48, T-64 a T-74, B-01 a B-22): HU-01 a HU-33, RN y RNF que aplican · Spec v1.4 · Última tarea incluida: T-48 (con B-21 y B-22)

Duodécima verificación. Lo nuevo desde la undécima (`807a267`) son 42 commits: T-15 a T-48, B-21 y B-22 (Fases 2 a 5 completas). La undécima (NO APTO por H-12) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 255 tests de primer nivel pasan / 0 fallan (365 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 340 pasan / 1 falla (471 con subtests). Falló `TestCA_25_3_ConcurrentReadersSeeWholeVersions` ("only 314 reloads", corriendo junto a los 4 revisores); pasa 3 de 3 cuando se corre solo (H-22) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla. `TestCA_33_1_ProxiesToPublicHTTPSUpstream` da 502 porque el contenedor no tiene salida a internet en el sandbox (H-10) |
| Alertas | `make rules` | `promtool test rules`: SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 375 680 bytes (límite 20 MB), usuario 65532, más de 100 CA y `-healthcheck` comprobado. En la undécima pesaba 4,4 MB (H-45) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 4,0 µs/op, 0 allocs con 1 000 rutas |

En la nube, `docker build` no confía en el CA del proxy del sandbox (`go mod download`: x509). El build y el e2e se corrieron sobre una copia `git archive HEAD` en el scratchpad, con dos cambios: el CA se pasa por `SSL_CERT_FILE` solo en el paso `go mod download` y el build usa `network: host`. La imagen final no cambia y el repo tampoco.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.8, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-02.1 | `TestCA_02_1_*` | ❌ | Si se intercala otro prefijo del mismo largo, el grupo canary se parte y una versión no recibe nada; reproducido (H-32) |
| CA-02.2 a 02.5 | `TestCA_02_*` | ✅ | El caso de CA-02.2 con la ruta de peso 0 primera tiene un hueco de test (H-40) |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, `health_integration_test.go` | ✅ | La parte de CA-03.7 en integración depende de un `Sleep` (H-40) |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1, 05.2, 05.4 a 05.6 | `websocket_test.go` | ✅ | CA-05.2 comprueba que los headers existan, no sus valores |
| CA-05.3 | `TestCA_05_3_BreakerAppliesToUpgrades` | ⚠️ | Sin test de un upgrade sin token, con un `Origin` no permitido ni con el límite agotado (H-40) |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go`, manual §3 | ✅ | |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go`, manual §3 | ✅ | El refresco del JWKS bloquea el tráfico JWT (H-37) |
| CA-09.1 a 09.6, 09.8, 09.9 | `apikey_test.go`, `lookup_integration_test.go`, manual §3 | ✅ | `X-API-Key` llega al upstream (H-35) |
| CA-09.7 | `TestCA_09_7_*`, manual §3 | ✅ | Carrera entre la caché y la revocación: hasta 60 s (H-34) |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | |
| CA-11.1 a 11.4, RN-09 | `filters_test.go`, manual §3 | ⚠️ | El CA se cumple tal como está escrito, pero `X_User_ID` y `X_User_Scopes` llegan al upstream; reproducido (H-33) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, `limiter_integration_test.go`, manual §3 | ✅ | Mutaciones vivas en CA-12.4 y en el redondeo de `Retry-After` (H-40) |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1 a 14.4, 14.6, 14.7 | `breaker_test.go` | ✅ | Mutación viva en el cooldown después de un probe fallido (H-40) |
| CA-14.5 | `TestCA_14_5_*` | ❌ | Un body de cliente que supera el límite o se corta cuenta como fallo: 5 POST anónimos abren el circuito, también contra el compose (H-31) |
| CA-15.1 a 15.8 | `poller_test.go`, `apply_test.go`, integración | ✅ | CA-15.1 prueba el cliente del test, no el de `defaults()`; CA-15.6 sin su id (H-40). `health_path` sin validar (H-36) |
| CA-16.1 a 16.9, RN-27 | `TestCA_16_*`, `TestRN_27_*` | ✅ | Siguen los huecos de H-04 (T-75) |
| CA-17.1 a 17.11 | `discovery_test.go`, `sync_integration_test.go`, `register_integration_test.go` | ✅ | CA-17.10 cierra H-27 |
| CA-18.1, 18.2 | `TestCA_18_1_*`, `TestCA_18_2_*` | ⚠️ | Siguen H-02 y H-03 (T-79); lo de T-49+ queda fuera |
| CA-18.3 a 18.10 | `TestCA_18_*`, manual §3 | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, `hot_integration_test.go`, e2e, manual §3 | ✅ | Los pesos 0 y 100 nunca se aceptan en un test (H-40). CA-19.3 sin su id |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go`, manual §3 | ✅ | Un `grace_seconds` enorme desborda (H-44) |
| CA-23.1, RN-14 | `audit_integration_test.go`, manual §3 | ⚠️ | Las escrituras que fallan con 404, 409, 413, 502 o 500 no dejan fila; D-15 solo audita 400, 401 y 403 (H-38) |
| CA-23.2 a 23.5 | `audit_integration_test.go`, manual §3 | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*`, manual §3 | ✅ | CA-24.3 y CA-24.4 sin su id |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, `TestCA_25_4_*` (e2e), manual §3 | ✅ | `TestCA_25_3` falló una vez con carga (H-22) |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go`, manual §3 | ✅ | El valor de 15 s de CA-26.6 no se comprueba y el test usa reloj real (H-40) |
| CA-27.1 a 27.9 | `config_test.go` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | Falta un caso con status 400 (H-40) |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | El valor 2 (semiabierto) del gauge no se comprueba (H-40) |
| CA-30.1 a 30.4 | `make rules` (promtool), `TestCA_30_4_*` (e2e), manual §3 | ✅ | WebSocket dispara las alertas de latencia (H-39) |
| CA-31.1 a 31.4 | `trace_test.go` (`gateway`, `obs`) | ✅ | El cliente decide el muestreo (H-43) |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go`, manual §3 | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La parte de la imagen está ✅; el e2e necesita internet y en el sandbox no hay (H-10) |
| CA-33.2, 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| CA-33.3 | Revisión de `README.md` y `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | Pipeline completo: 51 a 63 µs/op y 113 allocs (auditor) |
| RNF-04 | manual §3 (Redis detenido) | ✅ | Con Redis caído, la API key y el proxy siguen respondiendo 200 |
| RNF-07 | `TestConfig_*`, B-21, revisión de seguridad | ✅ | B-21 cierra H-12 |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 37 ✅ · 2 ❌ · 5 ⚠️. Los ❌ son CA-02.1 (H-32) y CA-14.5 (H-31). Los ⚠️ son CA-05.3, CA-11.1/RN-09, CA-18.1/18.2, CA-23.1/RN-14 y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` levantado con secretos generados (`openssl rand -hex 32`), `CORS_ORIGINS=https://app.example.com` y `MAX_BODY_BYTES=2048`; al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz`, `/healthz` | 200 / 200 | ✅ |
| `GET :8080/echo/hello`, `/nope`, `:8081/echo/items/7` | 200 / 404 / 200 | ✅ |
| Preflight CORS con origen permitido y con otro origen | 204 con `Access-Control-Allow-Origin` / 403 | ✅ |
| POST de 4 KB con `Content-Length` y chunked | 413 / 413 | ✅ |
| Rutas manuales `jwt` (con `InjectUserHeaders`) y `apikey` (`rate_limit_rpm: 3`) | 201 / 201 | ✅ |
| `jwt`: sin token, token inválido, HS256 válido con `X-User-ID: admin` falso | 401 / 401 / 200, el upstream recibe `X-User-Id: ana` | ✅ |
| `apikey`: sin clave, clave inválida, `X-API-Key`, `?api_key=` | 401 / 401 / 200 / 200; el parámetro no llega | ✅. Pero el header `X-Api-Key` sí llega al upstream (H-35) |
| Cuarta request a la ruta de 3 rpm | 429 con `Retry-After` y `X-RateLimit-Remaining: 0` | ✅ |
| Revocar la clave y usarla en `gateway-2` | 401 | ✅ |
| `X_User_ID: admin` hacia `/echo/hello` | No debería llegar (RN-09) | ❌ El upstream recibe `X_user_id: admin` (H-33) |
| PATCH de peso en `gateway-1` y lectura en `gateway-2` | Peso 40 en menos de 5 s | ✅ (1 s) |
| `/metrics` con el token de lectura y sin token | 200 con 79 series `gateway_` / 401 | ✅ |
| `DELETE` de ruta con el token de lectura y consulta de `/gateway/audit` | 403, con una fila `denied` del actor `readonly` | ✅ |
| Prometheus: reglas y targets | 10 reglas, target `up` | ✅ |
| Redis detenido: ruta `apikey`, `/echo/hello`, `/readyz` | 200 / 200 / 200 (RNF-04) | ✅ |
| 6 POST chunked de 4 KB sin token a `/echo/items/1`, después `GET /echo/hello` | 413 cada uno; el servicio sigue sano | ❌ Da `413 ×5`, después `503`, y `GET /echo/hello` también da 503 `service unavailable` hasta que vence el cooldown de 30 s (H-31) |
| `docker compose stop gateway-2` | `gateway shutting down` con grace de 15 s y salida limpia | ✅ (0,3 s sin tráfico en vuelo) |

## 4. Revisión de código
- **General (`revisor`):**
  - Respeta la estructura y depguard.
  - Tres Altos, dos de ellos reproducidos con test (§5): el canary con prefijos intercalados (H-32) y los errores del body del cliente contados como fallo (H-31). El tercero es el pool de Postgres (H-41).
  - Medios: la carrera de la caché de claves (H-34), las variantes de `X-User-*` (H-33), el JWKS que bloquea (H-37), las escrituras fallidas sin auditar (H-38), la falta de un middleware de `recover` (H-42) y el WebSocket en el histograma (H-39).
  - Bajos: en H-44.
- **Tests (`revisor-tests`):**
  - Los CA tienen test con su id (excepto CA-15.6, 19.3, 24.3 y 24.4) y los tiempos se prueban con synctest.
  - El revisor no tenía permiso para correr tests, así que las 11 mutaciones que propuso las corrí yo con `-overlay`. Sobreviven 10. Se cae una: `draw <= 0` en el peso muere en `TestCA_02_5`.
  - Marcó **Alto** la mutación que borra `lastFailure` en el probe fallido. La registro como **Medio** dentro de H-40, igual que hizo el usuario con H-04: el código actual hace bien el cooldown y lo que falta es el test.
  - `TestCA_14_2` depende de un `Sleep` (H-40).
- **Seguridad (`auditor-seguridad`):**
  - Cuatro Altos, reproducidos contra un gateway real con Postgres y Redis: el spoofing con `_` (H-33), el canary intruso con el token `register` (H-29), el SSRF por `health_path` (H-36) y las API keys falsificables desde Redis (H-46).
  - Medios: `X-API-Key` al upstream (H-35), auditoría inundable sin token (H-38), la carrera de revocación (H-34) y claves inválidas que llegan a la base (H-41).
  - Bajos en H-43 y H-44. Siguen H-13, H-20, H-29 y H-30.
  - Sin secretos en el repo ni en la historia; govulncheck limpio. Cierra H-07, H-09 (salvo admin) y H-12.
  - El auditor dejó un `gw` y un `echo` corriendo en el scratchpad (ocupaban el 9090). Los cerré yo antes del e2e.
- **Rendimiento (`auditor-rendimiento`):**
  - Midió el pipeline con un benchmark propio: 51 a 63 µs/op y 46 KB/op.
  - Dos Altos: un `UPDATE` y una goroutine por cada request con API key sobre un pool sin dimensionar (H-41), y los 32 KB por request sin `BufferPool`, que son el 71 % de los bytes asignados (H-11).
  - Medios: locks globales del breaker, el presupuesto y el ejector; bodies guardados sin tope global; muestreo de trazas forzado por el cliente; pool de Redis; ZSET grande por miembro; JWKS; WebSocket sin tope.
  - Falta la carga objetivo: es la pregunta abierta 3 de la spec.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `807a267..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-31 | Alto | Un body de cliente que supera `MAX_BODY_BYTES`, que se corta o que llega lento (pasa el `ReadTimeout`) cuenta como fallo del upstream: suma en el breaker, expulsa la instancia y cuenta `connection`. Cualquier cliente anónimo deja un servicio en 503 durante 30 s con 5 POST | Test temporal `TestVerif_OversizedClientBodyOpensBreaker`: el breaker queda Open; manual §3; `transport.go:69,87-91,151-159,259-264`; revisor | B-23: envolver `req.Body` para saber si el error vino del cliente y, en ese caso, `Abandoned` sin reportar al ejector ni a la métrica; test con 5 chunked que pasan el límite y breaker Closed |
| H-32 | Alto | Canary: `NewTable` ordena solo por largo y `groupEnds` supone que las rutas con el mismo prefijo quedan juntas. Con otro prefijo del mismo largo en el medio (`json_agg` sin `ORDER BY`), una versión recibe 0 % | Test temporal: `[v1 /api/v1/users, o /api/v1/items, v2 /api/v1/users]` → `map[v1:1000]`; `table.go:26`, `weight.go:45` | B-24: desempatar por prefijo (`cmp.Or(…, strings.Compare)`) más ese test |
| H-33 | Alto | `X_User_ID` y `X_User_Scopes` pasan el filtro de RN-09. WSGI, PHP y Rack los leen como `HTTP_X_USER_ID`, así que el cliente elige su identidad, también en rutas `none` | Test temporal y manual §3 (`X_user_id: admin` en el echo); `filters.go:20-21`; auditor y revisor | B-25: borrar todo header que, en minúsculas y con `_` cambiado por `-`, sea `x-user-id` o `x-user-scopes` (o rechazar con 400 los headers con `_`); test en CA-11.1 |
| H-36 | Alto | `health_path` no se valida: con `@127.0.0.1:18090/latest/meta-data/iam` el poller hace un GET a ese host cada 30 s y manda la URL de la instancia como `Basic`. Hace falta el token `register` | Auditor (reproducido); `register.go:51-78`, `poller.go:133` | B-26: exigir `/` inicial y rechazar `@ ? # \` y caracteres de control; armar la URL con `url.JoinPath` y comprobar el host; también en PATCH |
| H-41 | Alto | Pool de Postgres sin `MaxConns` (por defecto max(4, NumCPU)). Los dos `LISTEN` ocupan 2 conexiones para siempre, y `Touch` lanza un `UPDATE` en una goroutine por cada request con API key. `Lookup` va a la base también con claves basura. Con tráfico de API keys, `/readyz` puede dar 503 `database unavailable` y el orquestador saca las réplicas | Lectura del código (sin medir); `app.go:71`, `lookup.go:80-88`, `auth/apikey.go:41`, `admin/health.go:30`; revisor y rendimiento (Alto); la arquitectura decía "`last_used_at` en lote" | T-81: `MaxConns` explícito, `last_used_at` en lote cada 10 a 30 s, rechazar sin ir a la base lo que no cumpla `^gw_[0-9a-f]{64}$`; medir con k6 (`pool.Stat()`, p99) |
| H-34 | Medio | Carrera entre la caché de API keys y revocar o rotar: un `Lookup` que leyó la base antes del commit vuelve a cachear la clave activa por 60 s | `lookup.go:44-50`, `service.go:138`, `rotate.go:64`; revisor y auditor | `SET NX` en `Lookup`; en `Revoke` y `Rotate`, escribir el registro nuevo en vez de `DEL` |
| H-35 | Medio | El header `X-API-Key` llega al upstream (el parámetro `?api_key=` sí se quita) | Manual §3; `proxy.go:37-39` | `Del("X-API-Key")` en las rutas `apikey`; test |
| H-37 | Medio | Cuando vence el TTL del JWKS, todas las requests JWT esperan la descarga (hasta 5 s) y, si falla, siguen pasando por el mutex | `jwks.go:77-95`; revisor y rendimiento | Usar la clave vieja si el `kid` existe y refrescar en segundo plano con `TryLock` |
| H-38 | Medio | RN-14 pide auditar las escrituras "fallidas", pero 404, 409 (RN-27), 413, 502 y 500 no dejan fila: D-15 solo audita 400, 401 y 403. Además, un `target` de más de 2,7 kB hace fallar el `INSERT` y 200 401 sin token suman 2 MB que nunca se borran | `admin/audit.go:90-98`; auditor (reproducido) | Decidir con el usuario si 404 y 409 son "fallidas" (`/cambio` de D-15 o corrección de detalle); recortar `target` a 128 caracteres |
| H-39 | Medio | Las conexiones WebSocket entran en `gateway_request_duration_ms` con toda su duración (bucket +Inf): con más del 1 % de WS, `CriticalLatencyP99` queda disparada | `logging.go:51-52`, `alerts.yml` | No observar el histograma con status 101 |
| H-40 | Medio | Huecos de test (el código cumple). Mutaciones que sobreviven, corridas con `-overlay`: (1) borrar `lastFailure` del probe fallido; (2) `Ceil`→`Round` en `Retry-After`; (3) la IP siempre como cliente del rate limit (CA-12.4); (4) pesos 0 y 100 rechazados; (5) 500 sano en el poller; (6) `ShutdownGrace=60s` y `HealthCheckTimeout=30s`; (7) `>400` en el nivel de log; (8) `HalfOpen=3`; (9) sin el chequeo "breaker abierto entre reintentos". También: CA-05.3 sin auth, CORS ni límite sobre un upgrade; `TestCA_14_2` con `Sleep`; CA-03.7 de integración con `Sleep`; CA-15.1 con el cliente del test; CA-15.6, 19.3, 24.3 y 24.4 sin su id | Revisor de tests; mutaciones en el scratchpad (`mut/`) | T-82: un test por mutación (todas en rojo con `-overlay`) y los casos que faltan |
| H-42 | Medio | No hay middleware de `recover`: un panic cierra la conexión sin 500, sin línea `request` ni métrica (arquitectura §11) | `gateway/server.go:72`, `admin/server.go:96` | Middleware dentro de `logging`: 500, ERROR y relanzar `http.ErrAbortHandler` |
| H-43 | Medio | El cliente decide el muestreo con `traceparent …-01` (trazar duplica el costo por request, de unos 55 a unos 115 µs) y el `trace_id` que aparece en los logs | `obs/trace.go:24`; rendimiento y auditor | Respetar al padre solo si viene de `TRUSTED_PROXIES`, o hacerlo configurable |
| H-46 | Medio | Quien escribe en Redis falsifica API keys con cualquier scope (`SET apikey:<sha256>`): `Lookup` confía en el JSON de la caché, y `REDIS_PASS` es opcional | Auditor (reproducido: 200 con `gw_forged`); `lookup.go:38`, `compose.yaml:21-23` | Exigir `REDIS_PASS`/ACL fuera de compose y aislar Redis de los upstreams; opcional: firmar la entrada con HMAC. El auditor lo marcó **Alto**; lo dejo en **Medio** porque exige acceso de escritura a Redis, que ya controla el rate limit y la salud, y la defensa es de despliegue. Lo decide el usuario |
| H-44 | Bajo | Varios: `grace_seconds` enorme desborda `time.Duration`; `health:instances` y los mapas del breaker, el presupuesto y el ejector no se podan; `X-Forwarded-Host` se copia del cliente; admin sin `WriteTimeout`/`IdleTimeout`; WebSocket sin tope ni corte por inactividad; un cliente que corta da ERROR y 502 (infla `CanaryHighErrorRate`); 5xx sin 101 en el handshake WS no da 502; `budgetMinRetries=10` sin estar en la spec; `Retry-After` subestima si baja el `rpm`; el bucket de API key usa el nombre (no es único); `logging` con `time.Now` fijo; headers duplicados (`Add`) | Revisor, auditor y rendimiento | Tarea de pulido; `budgetMinRetries` va a confirmar con el usuario |
| H-45 | Bajo | La imagen pasó de 4,4 MB a 18,4 MB: queda 1,6 MB de margen hasta el límite de RNF-05 | `make build` | Ver qué paquete suma (`go version -m`, `goweight`) antes de la próxima dependencia |
| H-47 | Bajo | En la nube, `docker build` y el e2e fallan por el CA del proxy: `make build` y `go test -tags e2e` no se pueden correr tal cual | §1 | Documentar en `CLAUDE.md` § nube el procedimiento de §1, o un build arg opcional para el CA |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-29 | Alto (antes Medio) | Se amplía: con el token `register` se registra `intruder` con `public_prefix=/echo` (RN-27 lo acepta como canary) y se lleva parte de las requests con su `Authorization` y su `X-API-Key`, sin conocer el nombre de la víctima. Un token por servicio no lo cierra. El auditor lo marcó Alto. Va a T-77: `/cambio` para que un canary entre servicios distintos lo habilite un `admin` |
| H-11 | Medio | Sigue sin `BufferPool`: es el 71 % de los bytes por request. El auditor lo marcó Alto; lo dejo en Medio porque es eficiencia, no corrección. Se mide con T-60 |
| H-02, H-03, H-17 | Medio, Medio, Bajo | Siguen, en T-79 |
| H-04 | Medio | Sigue, en T-75 |
| H-05 | Medio | Sigue: las escrituras de admin usan `r.Context()` hasta el `COMMIT` |
| H-06, H-30 | Medio | Siguen: RN-27 recorre todo el catálogo con el lock global, y no hay tope de operaciones (T-78) |
| H-10 | Medio | Sigue: el e2e no corre en CI y `TestCA_33_1` necesita internet (§1) |
| H-13 | Medio | Sigue: SSRF del discovery (redirects, error de red en el 502, DNS rebinding) |
| H-15, H-16, H-18 a H-24, H-26 | Bajo/Medio | Siguen como estaban |
| H-25 | Bajo | Sigue: `03-arquitectura.md:262` dice que el `DELETE` solo da 404 |
| H-28 | Bajo | Sigue, en T-76 |
| H-07, H-08, H-09, H-12, H-14, H-27 | — | Cerrados por T-25 a T-31, T-43, T-38/T-47 (salvo admin, en H-44), B-21 y T-21 (CA-17.10) |
| H-01 de la décima | — | Cerrado desde la undécima |

## 6. Conclusión
**NO APTO**: hay 2 ❌ y 6 Altos abiertos.
- **Dos rompen la spec:**
  - H-31 (CA-14.5): cualquier cliente anónimo deja un servicio en 503 con 5 POST. Se comprobó contra el compose.
  - H-32 (CA-02.1): un canary pierde todo el tráfico según el orden de las filas.
- **Tres son de seguridad:**
  - H-33: identidad falsa con `X_User_ID`.
  - H-36: SSRF por `health_path`.
  - H-29: el token `register` toma el tráfico de otro servicio. Pide `/cambio`.
- **Uno es de capacidad:** H-41, el pool de Postgres y una escritura por cada uso de API key.

Lo demás funciona como pide la spec. Lo nuevo (auth, rate limit, resiliencia, salud, WebSocket, auditoría, observabilidad y apagado) tiene tests con el id del CA y pasó la prueba manual contra las dos instancias del compose, incluido Redis caído.

**Propuesta para volver a APTO:**

| ID | Hallazgo | Severidad |
|---|---|---|
| B-23 | H-31 | Alto |
| B-24 | H-32 | Alto |
| B-25 | H-33 | Alto |
| B-26 | H-36 | Alto |
| T-81 | H-41 | Alto |
| T-77 | H-29, después de un `/cambio` | Alto |

Los Medios entran en una tarea de tests (T-82, H-40) y en la Fase 8. H-38 pide una decisión del usuario; H-46 queda en Medio con su OK.

Las condiciones de entrega de la undécima (Auth y timeouts antes de exponer; no cambiar `public_prefix` antes de T-21) ya se cumplen. Se suma una nueva: no exponer a internet hasta B-23 y B-25.
