# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-18
> Alcance: todo lo implementado: Fases 0 a 5 (T-01 a T-48, T-64 a T-74, B-01 a B-26): HU-01 a HU-33, RN y RNF que aplican · Spec v1.4 · Última tarea incluida: T-48 (con B-23 a B-26)

Decimotercera verificación. Lo nuevo desde la duodécima (`aa460aa`) son B-23 a B-26, los arreglos de H-31, H-32, H-33 y H-36. La duodécima (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 259 tests de primer nivel pasan / 0 fallan (372 con subtests). En la primera corrida, con los 4 revisores en paralelo, falló `TestCA_25_3` (H-22) |
| Integración | `go test -race -count=1 -tags integration ./...` | 344 pasan / 1 falla (477 con subtests). Falló `TestCA_25_3_ConcurrentReadersSeeWholeVersions` ("only 241 reloads") con la máquina cargada; solo pasa 6 de 6 con unos 975 reloads (H-22) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | `promtool test rules`: SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 379 776 bytes (límite 20 MB), usuario 65532 y más de 100 CA |
| Vulnerabilidades | `govulncheck ./...` (v1.9.0 instalado) | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 4,7 µs/op y 0 allocs con 1 000 rutas (antes 4,0 µs; el `Lookup` no cambió) |

El build y el e2e se corrieron igual que en la duodécima (H-47): sobre una copia `git archive HEAD` en el scratchpad, con el CA del proxy solo en `go mod download`. La imagen final no cambia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.8, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | Se cumplen tal como están escritos; ver la fila de RN-01/RN-02 |
| RN-01/RN-02 con auth distinta bajo un mismo prefijo | Test temporal y manual §3 | ❌ | `/x/{id}` (`none`) y `/x/{id}/secret` (`jwt`) comparten el prefijo `/x/` y se reparten por peso: 22 de 40 GET anónimos a la ruta `jwt` reciben 200 (H-50). Es un hueco de la spec |
| CA-02.1 | `TestCA_02_1_*`, `TestCA_02_1_GroupSurvivesInterleavedPrefix` | ✅ | B-24 cierra H-32. Sobreviven dos mutaciones (H-53) |
| CA-02.2 a 02.5 | `TestCA_02_*` | ✅ | Sigue el hueco de test de H-40 |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | Siguen los `Sleep` de H-40 |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1, 05.2, 05.4 a 05.6 | `websocket_test.go` | ✅ | |
| CA-05.3 | `TestCA_05_3_BreakerAppliesToUpgrades` | ⚠️ | Sigue H-40 |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go`, manual §3 | ✅ | |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Salvo H-50. Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `lookup_integration_test.go` | ✅ | Salvo H-50. Siguen H-34 y H-35 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | Salvo H-50 (con scopes distintos pasa lo mismo) |
| CA-11.1 a 11.4, RN-09 | `filters_test.go`, `TestCA_11_1_UnderscoreIdentityVariantsRemoved`, manual §3 | ⚠️ | B-25 cierra H-33 en los headers. Pero `X-User-ID` enviado como **trailer** llega al upstream (H-51) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | Sigue H-40 |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1 a 14.4, 14.6, 14.7 | `breaker_test.go` | ✅ | Sigue H-40 |
| CA-14.5 | `TestCA_14_5_*`, `TestCA_14_5_ClientBodyErrorIsNotAFailure`, manual §3 | ❌ | El body grande o cortado ya no abre el circuito (B-23). Pero sí lo abren un body que **gotea** (H-48, reproducido contra el compose) y un handshake WebSocket con body (H-49) |
| CA-15.1 a 15.8 | `poller_test.go`, `TestCA_15_1_HealthPathCannotChangeHost`, integración | ✅ | B-26 cierra H-36. `JoinPath` limpia `..` y `%zz` cae en la raíz (H-54) |
| CA-16.1 a 16.9, RN-27 | `TestCA_16_*` (incluye `health_path` inválido), `TestRN_27_*` | ✅ | Sigue H-04 (T-75) |
| CA-17.1 a 17.11 | `discovery_test.go`, integración | ✅ | |
| CA-18.1, 18.2 | `TestCA_18_1_*`, `TestCA_18_2_*` | ⚠️ | Siguen H-02 y H-03 (T-79) |
| CA-18.3 a 18.10 | `TestCA_18_*`, manual §3 | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e, manual §3 | ✅ | Sigue H-40 |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go`, manual §3 | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go`, manual §3 | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*` | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e, manual §3 | ✅ | `TestCA_25_3` falló 3 veces con carga (H-22) |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go`, manual §3 | ✅ | |
| CA-27.1 a 27.9 | `config_test.go` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Siguen H-39 y H-52 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2, 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e) | ✅ | |
| CA-33.3 | Revisión de `README.md` y `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | |
| RNF-04 | Manual de la duodécima (Redis detenido) | ✅ | Los cambios no tocan Redis |
| RNF-07 | `TestConfig_*`, revisión de seguridad | ✅ | |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 38 ✅ · 2 ❌ · 5 ⚠️.
- Los ❌ son CA-14.5 (H-48, H-49) y RN-01/RN-02 con auth mixta (H-50).
- Los ⚠️ son CA-05.3, CA-11.1/RN-09, CA-18.1/18.2, CA-23.1/RN-14 y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` levantado con secretos de prueba (`openssl rand -hex 32`), `CORS_ORIGINS=https://app.example.com` y `MAX_BODY_BYTES=2048`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090 y 9092), `/healthz` | 200 / 200 / 200 | ✅ |
| `GET :8080/echo/hello`, `/nope`, `:8081/echo/items/7` | 200 / 404 / 200 | ✅ |
| `X_User_ID: admin`, `x_user_scopes`, `X-User_Id` y `X-User-Name` hacia `/echo/hello` (B-25) | Llega solo `X-User-Name` | ✅ El echo ve `User-Agent` y `X-User-Name` |
| 6 POST chunked de 4 KB a `/echo/items/1`, después `GET /echo/hello` (B-23) | 413 ×6 y después 200 | ✅ (en la duodécima: 413 ×5 y después 503) |
| 5 POST chunked concurrentes que mandan 1 byte por segundo durante 8 s, después 3 `GET /echo/hello` | El servicio sigue sano | ❌ 502 ×5, después 503 ×3. `/metrics`: `circuit_breaker_state{service="echo"} 1` y `upstream_errors_total{reason="timeout"} 5` (H-48) |
| Ruta manual `/echo/items/{id}/secret` con `auth_type: jwt` y 40 GET anónimos | 401 ×40 | ❌ 200 ×22 / 401 ×18 (H-50) |
| Preflight CORS con origen permitido y con otro origen | 204 / 403 | ✅ |
| `/metrics` con el token de lectura y sin token | 200 / 401 | ✅ |
| `DELETE` de ruta con el token de lectura y con `admin` en `gateway-1`; requests a `gateway-2` | 403 / 200; `gateway-2` deja de ver la ruta | ✅ |
| `register` con `health_path: "@127.0.0.1:1/x"` (B-26) | 400 | ✅ |
| `docker compose stop gateway-2` | `gateway shutting down` con grace de 15 s y salida limpia | ✅ (0,4 s) |

## 4. Revisión de código
- **General (`revisor`):**
  - B-24 y B-25 cierran lo que prometen, y B-26 cierra el cambio de host.
  - B-23 queda incompleto: con el body goteando, el timer del intento (5 s) vence antes que el `ReadTimeout` (10 s), así que `clientBody` no ve ningún error (H-48).
  - Reportó además los trailers (H-51), el 502 con ERROR (H-52), `..` y `%zz` en `health_path` (H-54) y el contador de `04-tareas.md` (H-56).
  - Comprobó que un reset real del upstream no queda enmascarado como error del cliente.
- **Tests (`revisor-tests`):**
  - Los 5 tests nuevos fallan con la regresión principal de cada bug.
  - No podía correr comandos. Corrí yo las mutaciones con `-overlay`, y sobreviven las tres:
    - M1: desempatar por `ID` en vez de por prefijo.
    - M2: `groupEnds` comparando el largo del prefijo y no el prefijo. Así, `/api/v1/items` reparte entre las rutas de users.
    - M3: borrar todo header que empiece con `x-user`.
  - Además:
    - El test de B-25 pasa sin comprobar nada si la request no llega al upstream.
    - No hay test del falso positivo de B-23 (upstream que contesta 503 sin leer el body).
    - Los casos "cut" de B-23 aceptan cualquier status.
    - `count` del poller no se ejercita con un `health_path` que `JoinPath` normaliza.
    - El test de B-23 usa reloj real y justo 5 iteraciones (el umbral).
  - Todo esto va en H-53. El revisor marcó Alto la falta del caso "lento"; ese caso es H-48.
- **Seguridad (`auditor-seguridad`):**
  - Reprodujo en proceso, con upstream `httptest`, H-48, H-49 (handshake WebSocket con body cortado: breaker Open e instancia expulsada) y H-50 (`map[200:25 401:15]`).
  - Yo los volví a correr: `map[200:22 401:18]`, y H-48 y H-50 también contra el compose (§3).
  - B-25 resiste `_`, mayúsculas, duplicados y `Connection: X-User-ID`; los trailers son H-51 (del revisor general).
  - `health_path` no cambia el host con `//evil.com`, `@evil`, `%2F%2F` ni `%2e%2e`.
  - Sin secretos en el diff ni en la historia; govulncheck limpio.
- **Rendimiento (`auditor-rendimiento`):**
  - No pudo correr benchmarks; los corrí yo con `-overlay`:
    - `clientBody.Read`: 35 allocs para 1 MB (`moved to heap: err`, confirmado con `-gcflags=-m`).
    - Filtro de identidad: 1,26 µs y 0 allocs con 20 headers; 100 allocs con 100 headers con `_`.
    - `Lookup` sin cambios (4,7 µs, 0 allocs).
  - Todo es Bajo (H-55). El orden nuevo de la tabla solo cuesta al recargar.
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `aa460aa..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-50 | Crítico | Bypass de autenticación y de scopes por diseño de RN-01/RN-02: `/x/{id}` y `/x/{id}/orders` tienen el mismo prefijo estático (`/x/`, CA-01.5), forman un grupo de canary y `pick` las sortea por peso sin mirar el resto del patrón. Si una es `none` y la otra `jwt`, un anónimo entra a la `jwt` en la mitad de los intentos, y reintentando entra siempre. Con scopes distintos pasa lo mismo, y también afecta `rate_limit_rpm`, `timeout_ms` y `filters`. Es un diseño de OpenAPI muy común | Manual §3 (22 de 40 GET anónimos con 200); test temporal `TestAuditSamePrefixAuthMix`; `table.go:41-46`, `weight.go:12-40`; auditor (lo marcó Alto). Lo subo a Crítico: es acceso anónimo a rutas protegidas sin ninguna condición previa del atacante | `/cambio` de RN-01/RN-02: solo compiten por peso las rutas con `path_pattern` idéntico, y entre las demás gana el patrón que coincide por segmentos. Alternativa más chica: 409 en `register`/`POST`/`PATCH` si comparten prefijo con distinto `auth_type`, `auth_scopes` u otras políticas. Tarea T-83, bloqueada hasta el `/cambio` |
| H-48 | Alto | B-23 incompleto: un body que gotea (bytes lentos, sin cortar) sigue contando como fallo del upstream. El timer del intento (`timeout_ms`, 5 s) vence antes que `ReadTimeout` (10 s); `clientBody` no registró error, así que `report` expulsa la instancia, `failReason` cuenta `timeout` y `outcome` da `Failure`. Con 5 clientes anónimos el servicio queda en 503 durante el cooldown. No afecta el camino con reintento y body de 1 MB o menos (`ReadAll`) | Manual §3 contra el compose; tests temporales del revisor (`TestReview_TrickleClientBody`) y del auditor (`TestAuditSlowBodyOpensBreaker`); `transport.go:117-131,159,266` | B-27: si el intento falla y el body del cliente no llegó a EOF, tratarlo como `Abandoned`, sin ejector ni métrica; o arrancar el timer del intento en `WroteRequest`. Test con body goteando y `synctest` |
| H-49 | Alto | Un handshake WebSocket con body se salta B-23: `RoundTrip` sale por `webSocket` antes de envolver el body. Con un body cortado o lento, 5 requests abren el breaker y expulsan la instancia | Test temporal `TestAuditSlowBodyWebSocket` (breaker Open, instancia expulsada); `transport.go:63-69`, `websocket.go:34-36` | En B-27: 400 si un upgrade trae body (`ContentLength != 0` o `Transfer-Encoding`); test |
| H-51 | Medio | RN-09: las identidades enviadas como trailer (`Trailer: X-User-ID` en un body chunked) llegan al upstream. Tomcat (`allowedTrailerHeaders`) y algunas pasarelas mezclan los trailers con los headers | Test temporal `TestReview_IdentityTrailer`: el upstream recibe `X-User-Id: admin` y `X-User-Scopes: everything` como trailers; `filters.go:20-24`, `proxy.go:40` | B-28: aplicar `isIdentityHeader` también a `pr.Out.Trailer`, o descartar los trailers de request; test |
| H-52 | Medio | Un body de cliente cortado o con timeout responde 502 `upstream unavailable` y loguea ERROR: suma en `gateway_requests_total{status="502"}` y un cliente puede disparar `CanaryHighErrorRate` (5xx con el breaker cerrado). Antes estaba dentro de H-44; lo subo porque B-23 hizo el camino accesible sin abrir el breaker | Revisor y revisor de tests; `proxy.go:60,72`, `alerts.yml:82-88` | En B-27: exponer el error del cliente desde `transport` y responder 400 (o lo que fije un `/cambio`) con nivel WARN; test que afirme el status |
| H-53 | Medio | Huecos de test de B-23 a B-26 (el código cumple): sobreviven las mutaciones M1, M2 y M3 de §4; el test de B-25 pasa sin comprobar nada si la request no llega al upstream; no hay test del falso positivo de B-23; los casos "cut" aceptan cualquier status; `count` del poller sin el `health_path` normalizado; no se afirma la URL exacta; B-23 usa reloj real y justo el umbral; no hay caso con espacio en `health_path` | Revisor de tests; mutaciones corridas con `-overlay` (`scratchpad/mut13/`) | Sumarlo a T-82: un test por mutación (en rojo con `-overlay`) y los casos que faltan |
| H-54 | Bajo | `health_path` acepta `..` y escapes inválidos: `/../../admin` sobre `http://h/base/` da `http://h/admin`, y `/h%zz` chequea la raíz en silencio (`JoinPath` descarta el error). El host nunca cambia | Revisor y auditor (`scratchpad/rev13/jp/main.go`); `register.go:94-98`, `poller.go:153-160` | En `validHealthPath`: `url.PathUnescape` sin error y `path.Clean(s) == s`; anotar en CA-15.1 que el GET usa la URL normalizada |
| H-55 | Bajo | Rendimiento: `err` se va al heap en cada `clientBody.Read` (35 allocs por MB); el filtro de identidad ahora recorre todos los headers (1,26 µs con 20 headers y 100 allocs con 100 headers con `_`) | Benchmarks con `-overlay` (`scratchpad/perf/`); `-gcflags=-m` | Copiar el error solo en la rama de error; descartar por largo (9 o 13) y comparar sin `ReplaceAll` |
| H-56 | Bajo | `docs/04-tareas.md` desfasado: el progreso dice 81/108 y hay 85 hechas; el requisito de la Fase 8 da B-23 por hecha, y por H-48 no cierra la condición de entrega | `04-tareas.md:6` y Fase 8 | Corregirlo al sumar las tareas de esta verificación |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-31 | — | Cerrado en parte por B-23 (body grande o cortado, comprobado contra el compose). Lo que queda pasa a H-48 y H-49 |
| H-32 | — | Cerrado por B-24. Los huecos de test van a H-53 |
| H-33 | — | Cerrado por B-25 en los headers. Los trailers pasan a H-51 |
| H-36 | — | Cerrado por B-26 (el host ya no cambia). Lo que queda pasa a H-54 |
| H-29 | Alto | Sigue, en T-77 (bloqueada hasta `/cambio`) |
| H-41 | Alto | Sigue, en T-81 (pool de Postgres y `last_used_at` en lote) |
| H-34, H-35, H-37 a H-40, H-42, H-43, H-46 | Medio | Siguen como en la duodécima. H-38 y H-46 esperan la decisión del usuario; H-40 está en T-82 |
| H-22 | Medio (antes Bajo) | `TestCA_25_3` falló 3 veces con la máquina cargada: una en la suite unitaria y otra en integración, con "only 241 a 388 reloads" cuando pide 500. Solo pasa 6 de 6. Puede dar rojo en CI. Propuesta: bajar el umbral o contar ticks en vez de reloj real (con T-82) |
| H-11, H-02 a H-06, H-10, H-13, H-15 a H-21, H-23 a H-26, H-28, H-30 | Bajo/Medio | Siguen como estaban |
| H-44, H-45, H-47 | Bajo | Siguen (de H-44 sale H-52) |

## 6. Conclusión
**NO APTO**: hay 2 ❌, 1 Crítico y 5 Altos abiertos.
- **Lo que se cerró:** B-24, B-25 y B-26 cierran H-32, H-33 y H-36, comprobado con tests y contra el compose. B-23 cierra el caso de la duodécima (body grande o cortado).
- **Crítico, nuevo:** H-50. Con rutas de auth distinta bajo un mismo prefijo estático, un anónimo entra a la ruta protegida. Es un hueco de la spec (RN-01/RN-02), así que pide `/cambio`.
- **Altos:**
  - H-48 y H-49: B-23 incompleto. Un cliente anónimo todavía abre el breaker con un body que gotea o con un upgrade con body. Comprobado contra el compose.
  - H-29 (T-77) y H-41 (T-81) siguen abiertos.

**Propuesta para volver a APTO:**

| ID | Hallazgo | Severidad |
|---|---|---|
| T-83 | H-50, después de un `/cambio` de RN-01/RN-02 | Crítico |
| B-27 | H-48, H-49 y H-52 | Alto |
| T-77 | H-29, después de un `/cambio` | Alto |
| T-81 | H-41 | Alto |
| B-28 | H-51 | Medio |

H-53 y H-22 se suman a T-82; H-54 y H-55 van a una tarea de pulido.

**Condiciones de entrega:**
- La condición "no exponer a internet hasta B-23 y B-25" queda así: B-25 está cumplida, y la parte de B-23 pasa a B-27.
- Se suma una, hasta T-83: no declarar rutas con distinto `auth_type`, `auth_scopes` o `rate_limit_rpm` bajo el mismo prefijo estático.
