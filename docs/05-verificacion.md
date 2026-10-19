# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-19
> Alcance: todo lo implementado: Fases 0 a 5 y Fase 8 hecha (T-01 a T-48, T-64 a T-74, T-77, T-81, T-83, B-01 a B-28): HU-01 a HU-33, RN y RNF que aplican · Spec v1.6 · Última tarea incluida: T-77 (con B-27, B-28, T-81 y T-83)

Decimocuarta verificación. Lo nuevo desde la decimotercera (`067db85`) es B-27, B-28, T-81, T-83 (C-05) y T-77 (C-06). La decimotercera (NO APTO) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 271 tests de primer nivel pasan / 0 fallan (390 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 359 pasan / 1 falla (499 con subtests). Falló `TestCA_25_3_ConcurrentReadersSeeWholeVersions` ("only 380 reloads"); solo pasa 3 de 3 (H-22) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 3 pasan / 1 falla: `TestCA_33_1_ProxiesToPublicHTTPSUpstream` necesita internet y el sandbox no tiene (H-10) |
| Alertas | `make rules` | `promtool test rules`: SUCCESS |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK: imagen de 18 400 256 bytes (límite 20 MB), usuario 65532, más de 100 CA y `-healthcheck` |
| Vulnerabilidades | `govulncheck ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 4,3 µs/op y 0 allocs con 1 000 rutas. Con 1 000 rutas bajo el mismo prefijo, unos 50 µs (auditor) |

`make build` falla en el sandbox en `go mod download` (H-47). Esta vez no se inyectó el CA del proxy en el build, porque la sesión lo bloqueó. Se construyó sobre una copia `git archive HEAD` con `go mod vendor` y `GOFLAGS=-mod=vendor`, sin red. La imagen final no cambia. El e2e y el compose usaron esa copia.

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.8, RN-25 | `TestCA_01_*`, `TestRN_25_*` | ✅ | |
| CA-01.9, CA-01.11 | `TestCA_01_9_*` (routing y gateway), `TestCA_01_11_*`, manual §3 | ✅ | H-50 cerrado: 40 de 40 GET anónimos a `/echo/items/7/secret` dan 401 |
| CA-01.10 | `TestCA_01_10_*`, mutaciones §4 | ✅ | Se cumple como está escrito; ver las filas de CA-02.1 y RN-27. Sobrevive la mutación m3 (H-63). Un patrón con `/` final se esquiva sin la barra (H-61) |
| CA-02.1 | `TestCA_02_1_OnlyTheSamePatternCompetes`, test temporal y manual §3 | ❌ | Agrupa por forma, no por `path_pattern`. `/r/{id}` (`jwt`) y `/r/{id}.pdf` (`none`) compiten por peso: 24 de 40 GET anónimos a `/echo/r/42` dan 200 (H-57) |
| CA-02.2 a 02.5 | `TestCA_02_*` | ✅ | Sigue el hueco de test de H-40 |
| CA-03.1 a 03.7 | `balancer_test.go`, `ejector_test.go`, `health_test.go`, integración | ✅ | Siguen los `Sleep` de H-40 |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-05.1 a 05.6 | `websocket_test.go`, `TestCA_14_5_SlowClientBodyIsNotAFailure` (WebSocket), manual §3 | ✅ | H-49 cerrado; un upgrade con body da 101 (B-27 eligió no rechazarlo). Sigue H-40 en CA-05.3 |
| CA-06.1 a 06.6, 07.1 a 07.3 | `cors_test.go` | ✅ | |
| CA-08.1 a 08.7 | `jwt_test.go`, `jwks_test.go` | ✅ | Salvo H-57. Sigue H-37 |
| CA-09.1 a 09.9 | `apikey_test.go`, `touch_test.go`, `lookup_integration_test.go` | ✅ | H-41 cerrado (T-81). Sin test del cableado de `RunTouches` (H-63). Siguen H-34 y H-35 |
| CA-10.1 a 10.5 | `registry_test.go`, `auth_test.go` | ✅ | Salvo H-57 (con scopes distintos pasa lo mismo) |
| CA-11.1 a 11.4, RN-09 | `filters_test.go`, `TestCA_11_1_IdentityTrailersRemoved` | ✅ | B-28 cierra H-51. El test solo mira las claves (H-63) |
| CA-12.1 a 12.8 | `limiter_test.go`, `ratelimit_test.go`, integración | ✅ | Sigue H-40 |
| CA-13.1 a 13.10 | `retry_test.go`, `balancer_test.go` | ✅ | |
| CA-14.1 a 14.4, 14.6, 14.7 | `breaker_test.go` | ✅ | Sigue H-40. Probe de half-open acaparable (H-62) |
| CA-14.5 | `TestCA_14_5_*`, manual §3 | ✅ | B-27 cierra H-48, H-49 y H-52. Contra el compose, 10 POST que gotean dan 408, el breaker sigue en 0 y no suma `upstream_errors_total` |
| CA-15.1 a 15.8 | `poller_test.go`, integración | ✅ | Sigue H-54 |
| CA-16.1 a 16.9, RN-27 | `TestCA_16_*`, `TestRN_27_*` | ✅ | Salvo el `{` a mitad de segmento (fila siguiente). Sigue H-04 (T-75) |
| RN-27/RN-28 con `{` a mitad de segmento | Test temporal y manual §3 | ❌ | Con el token `register`, un servicio nuevo con `public_prefix: /echo/v1/orders` toma `/echo/v1/orders/...` de la ruta `jwt` `/echo/v{n}/orders`: los GET anónimos pasan de 401 ×10 a 200 ×20 (H-58) |
| CA-16.10 | `TestCA_16_10_*`, test temporal y manual §3 | ❌ | El 403 secuencial se cumple. Pero dos primeros registros concurrentes del mismo `name` con URLs distintas se aceptan los dos, y el segundo pisa la URL: 30 de 30 intentos (H-59) |
| CA-16.11 | `TestCA_16_11_*` | ✅ | Sin el 403 por HTTP con fila `denied` (H-63) |
| CA-16.12 | `TestCA_16_12_*` | ✅ | Solo con prefijo idéntico. El límite es por servicio y no por prefijo (H-60) |
| CA-17.1 a 17.11 | `discovery_test.go`, integración | ✅ | |
| CA-18.1, 18.2 | `TestCA_18_1_*`, `TestCA_18_2_*` | ⚠️ | Siguen H-02 y H-03 (T-79) |
| CA-18.3 a 18.10 | `TestCA_18_*`, manual §3 | ✅ | |
| CA-19.1 a 19.5 | `hot_test.go`, integración, e2e | ✅ | Sigue H-40 |
| CA-20.1 a 20.4 | `services_integration_test.go` | ✅ | |
| CA-21.1 a 21.4, 22.1 a 22.4 | `apikeys_integration_test.go`, `rotate_integration_test.go` | ✅ | Sigue H-44 |
| CA-23.1, RN-14 | `audit_integration_test.go` | ⚠️ | Sigue H-38 (decisión del usuario) |
| CA-23.2 a 23.5 | `audit_integration_test.go` | ✅ | |
| CA-24.1 a 24.7 | `TestCA_24_*`, manual §3 | ✅ | |
| CA-25.1 a 25.6 | `reloader_test.go`, `poll_test.go`, e2e, manual §3 | ✅ | `TestCA_25_3` volvió a fallar en integración (H-22) |
| CA-26.1 a 26.7 | `TestCA_26_*`, `shutdown_test.go`, manual §3 | ✅ | |
| CA-27.1 a 27.9 | `config_test.go` | ✅ | |
| CA-28.1 a 28.6 | `logging_test.go`, `websocket_test.go`, `admin_test.go` | ✅ | |
| CA-29.1 a 29.6 | `metrics_test.go`, `breaker_test.go`, manual §3 | ✅ | |
| CA-30.1 a 30.4 | `make rules`, `TestCA_30_4_*` (e2e) | ✅ | Sigue H-39 |
| CA-31.1 a 31.4 | `trace_test.go` | ✅ | Sigue H-43 |
| CA-32.1 a 32.4 | `TestCA_32_*`, `redisx/client_test.go` | ✅ | El pool de T-81 solo se prueba en `poolConfig` (H-63) |
| CA-33.1 | `make build`, `TestCA_33_1_*` | ⚠️ | La imagen está ✅; el e2e necesita internet (H-10) |
| CA-33.2 a 33.4 | `TestCA_33_2_*`, `TestCA_25_4_*` (e2e), revisión de `README.md` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | El benchmark no mide el peor caso de T-83 (H-65) |
| RNF-04 | Manual de la duodécima | ✅ | Lookup de API key sin timeout (H-64) |
| RNF-07, RNF-10 | `TestConfig_*`, `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 41 ✅ · 3 ❌ · 3 ⚠️.
- Los ❌ son CA-02.1 (H-57), RN-27/RN-28 con `{` a mitad de segmento (H-58) y CA-16.10 concurrente (H-59).
- Los ⚠️ son CA-18.1/18.2, CA-23.1/RN-14 y CA-33.1 (por el entorno).

## 3. Prueba manual
Compose `--profile multi` levantado con secretos de prueba (`openssl rand -hex 32`), `CORS_ORIGINS=https://app.example.com` y `MAX_BODY_BYTES=2048`. Al final, `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `/readyz` (9090 y 9092), `/healthz`, `GET :8080/echo/hello`, `/nope`, `:8081/echo/hello` | 200 ×3, 200 / 404 / 200 | ✅ |
| Ruta `/echo/items/{id}/secret` (`jwt`) y 40 GET anónimos; 40 GET a `/echo/items/7` (CA-01.9) | 401 ×40 / 200 ×40 | ✅ |
| Rutas `/echo/r/{id}` (`jwt`) y `/echo/r/{id}.pdf` (`none`); 40 GET anónimos a `/echo/r/42` | 401 ×40 | ❌ 200 ×24 / 401 ×16 (H-57) |
| `/echo/t/{id}` (`none`) y `/echo/t/{id}/orders/` (`jwt`); 40 GET anónimos a `/echo/t/1/orders` y `/echo/t/1/orders/` | 401 en los dos | ⚠️ 200 ×40 sin barra y 401 ×40 con barra (H-61) |
| Ruta `jwt` `/echo/v{n}/orders`. Después, con `REGISTER_TOKEN`, registro de `evil2` con `public_prefix: /echo/v1/orders` (discovery del echo) | 403 o 409, y `/echo/v1/orders/items/1` sigue en 401 | ❌ 201 `routes: 4`. Los GET anónimos pasan de 401 ×10 a 200 ×20 (H-58) |
| `register` de `echo` con `REGISTER_TOKEN` y otro `upstream_url` (CA-16.10) | 403 | ✅ `forbidden: upstream_url change needs admin` |
| 5 POST chunked concurrentes que mandan 1 byte por segundo durante 8 s y después 14 s (por socket), y 3 GET (B-27) | 408, y el servicio sigue sano | ✅ 408 ×10 (a 8,4 s y a 10,5 s), GET 200, `circuit_breaker_state{service="echo"} 0`, sin `upstream_errors_total`, `requests_total{status="408"} 10` |
| Upgrade WebSocket con body de 3 bytes | Que no cuente como fallo | ✅ 101 (B-27 no lo rechaza) |
| `docker compose stop gateway-2` | `gateway shutting down` con grace de 15 s | ✅ |

`curl --data-binary @-` y `curl -T -` no sirven para gotear: el primero lee todo antes de enviar, y con el segundo el echo contesta sin esperar el body. Por eso el goteo se hizo con un script de socket (`scratchpad/trickle.py`).

## 4. Revisión de código
- **General (`revisor`):** sin permiso para correr tests; corrí yo sus reproducciones.
  - Carrera en el primer registro (H-59), reproducida 30 de 30.
  - Grupo por forma (H-57) y canary por servicio en vez de por prefijo (H-60).
  - Bajos (H-66): `stall` culpa al cliente si el upstream se cuelga durante un upload en streaming. El `ReadAll` del camino con reintento da 504 en vez de 408. B-28 deja pasar como trailer otros headers (`X-Forwarded-For`, `traceparent`) sin valor. `pool_min_conns > 12` en el DSN rompe el arranque con un error poco claro. `adminActor` es un string duplicado del rol. `upstream_url` se compara literal (con o sin `/` final).
- **Tests (`revisor-tests`):** no podía correr comandos; corrí yo 4 mutaciones de `route.go` con `-overlay` (`scratchpad/mut14/`).
  - m1 (sacar el prefijo más largo del orden), m2 (ignorar la `/` final) y m4 (sacar el desempate literal sobre `{…}`) dan rojo. Su "Alto 1" (m1) no se confirma.
  - m3 (no exigir el literal antes de `{` en `matches`) sobrevive.
  - Sin test: cableado de `RunTouches` en `app.go`, re-chequeo de URL dentro de la tx (`register.go:194`), rama 408 por `net.Error` con `Timeout()`, goteo en el camino con body guardado, 403 de CA-16.11/16.12 por HTTP, superposición anidada con el token `register`, `pgxpool.NewWithConfig` en `app.go`. Además: el test de B-28 no tiene timeout ni afirma valores, `touch_test.go` pasa con cualquier intervalo y `TestRNF_01` usa reloj real. Todo va en H-63.
- **Seguridad (`auditor-seguridad`):** reprodujo en proceso H-57 (`priv:493 pub:507`), H-58 (`nested("/api/v", "/api/v1/orders") = false`) y H-61. Yo los volví a correr (`priv:519 pub:481`) y los tres contra el compose (§3).
  - Además: el token `register` todavía puede dejar fuera de servicio a cualquier servicio con el mismo `upstream_url`. Por ejemplo, con `cb_cooldown_seconds` sin tope, un `health_path` inexistente o un `public_prefix` nuevo (H-60).
  - Un cliente anónimo puede acaparar el probe de half-open con un body lento (H-62, deducido, no reproducido).
  - Sin secretos en el diff ni en la historia; govulncheck limpio.
- **Rendimiento (`auditor-rendimiento`):** `Lookup` sin cambios (unos 3 µs, 0 allocs). El peor caso nuevo de T-83 (1 000 rutas bajo `/api/`) da unos 50 µs: sigue 20 veces por debajo de RNF-01.
  - Sospecha sin medir: el lookup de API key en Postgres no tiene timeout. Corre antes del rate limit, y una clave aleatoria bien formada nunca pega en la caché negativa (H-64).
  - Sospecha sin medir: el `UPDATE` en lote de `last_used_at` toma las filas en orden aleatorio y puede chocar en deadlock entre réplicas (H-64).
  - Medido: `ReverseProxy` sin `BufferPool`, 32 KB por request (70 % de los bytes). B-27 suma 3 allocs por request. `NewTable` pasa de 1,9 a 3,2 ms con 1 000 rutas (H-65).
- **Ponytail:** `/ponytail:ponytail-review` no está disponible en la nube. Queda para correrlo en local sobre `067db85..HEAD`.

## 5. Hallazgos
### 5.1 Nuevos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-57 | Crítico | Bypass de auth y scopes entre patrones que solo difieren después de `}`. `parsePattern` descarta lo que sigue a `{` en el segmento, así que `/r/{id}` y `/r/{id}.pdf` tienen la misma forma `/r/{}`, y `groupEnds`/`pick` las sortean por peso. CA-02.1 solo permite repartir entre el mismo `path_pattern`. Hay además un hueco de spec: por CA-01.10, `/r/{id}.pdf` coincide con `/r/42` y empata en especificidad. Es un diseño de OpenAPI común | Manual §3 (24 de 40 GET anónimos con 200); test temporal `TestAuditSameShapeMix`; `route.go:35-61`, `weight.go:46-53`; auditor y revisor | `/cambio` de CA-01.10 y CA-02.1: el texto después de `}` cuenta para coincidir y para la forma, o 400 en el alta de un `{…}` con texto detrás. Mientras tanto, nueva condición de entrega |
| H-58 | Alto | El token `register` toma rutas de otro servicio que tiene un `{` a mitad de segmento. C-05 hizo que `/api/v{n}/orders` coincida con `/api/v1/orders/...`, pero RN-27 (`nested`, `overlapping`) compara el prefijo en límite de segmento y no lo ve. La ruta del atacante gana por prefijo más largo, recibe el `Authorization` y queda sin auth. Con `ADMIN_TOKEN` también entra sin el 409 | Manual §3 (401 ×10 → 200 ×20); test temporal `TestAuditHijackMidSegment` y `TestAuditNestedMidSegment`; `conflict.go:21-26,48-62` | `/cambio` de RN-27: comparar contra el prefijo hasta la última `/` antes del `{`, o tratar como anidado un prefijo textual del otro cuando el corto termina dentro de un segmento con `{`. Test con el token `register` |
| H-59 | Medio | Carrera en el primer registro (CA-16.10): el `SELECT … FOR UPDATE` corre antes de `bumpVersion` y no bloquea una fila que todavía no existe. Dos `register` concurrentes del mismo `name` nuevo leen `before == nil`, y el segundo pisa el `upstream_url` del primero con `ON CONFLICT DO UPDATE`. La auditoría queda con `before = null`. La ventana es el alta o la re-alta tras un `DELETE` | Test temporal de integración (`scratchpad/race_test.go`): 30 de 30 intentos aceptan los dos; `register.go:181-206` | B-xx: tomar `bumpVersion` antes del `SELECT … FOR UPDATE`, o releer la fila después del lock; test con dos goroutines y una barrera |
| H-60 | Medio | Límites de `register` incompletos. (a) CA-16.12 compara servicios, no prefijos: con un canary ya abierto, la v2 puede sumarse con `register` a cualquier otro prefijo del servicio v1. (b) Con el mismo `upstream_url`, `register` puede cambiar `public_prefix`, `health_path` y los parámetros del breaker y de salud de cualquier servicio. `cb_cooldown_seconds` no tiene tope, así que basta un 5xx para dejar el breaker abierto por años | Revisor (M3) y auditor (H-M2), por lectura; `register.go:85-133,220-229`, `conflict.go:48-62`, `00001_init.sql:13` | `/cambio` de RN-28: comparar pares (servicio, prefijo) y pedir admin para cambiar esos campos de un servicio existente, o al menos topear el cooldown |
| H-61 | Medio | Un patrón con `/` final se esquiva pidiendo el path sin la barra: con `/x/{id}` (`none`) y `/x/{id}/orders/` (`jwt`), `GET /x/1/orders` anónimo cae en la ruta pública. Express sin modo estricto y otros frameworks atienden los dos paths con el mismo handler | Manual §3 (200 ×40 sin barra, 401 ×40 con barra); `TestAuditTrailingSlash`; `route.go:65-79` | En el mismo `/cambio` de H-57: que el patrón con `/` final también coincida sin la barra, o 404; o aceptarlo como riesgo en S-36 |
| H-62 | Medio | Un cliente anónimo puede acaparar el probe de half-open con un body lento: el slot se toma antes de leer el body, el goteo lo retiene hasta 10 s y termina `Abandoned` sin cerrar el breaker. Mientras tanto, el resto recibe 503 | Auditor, deducido de `transport.go:63-68,167-170` y `breaker.go` (`Allow`, `report`); no reproducido | Que una request con body sin leer no pueda ser probe, o que un probe `Abandoned` no libere el slot sin resultado; test con `synctest` |
| H-63 | Medio | Huecos de test (el código cumple): sobrevive m3; falta el cableado de `RunTouches` y de `NewWithConfig`; falta el re-chequeo de URL dentro de la tx; falta la rama 408 por `net.Error`; falta el goteo con body guardado; faltan los 403 de CA-16.11/16.12 por HTTP y la superposición anidada con `register`. Además, el test de B-28 no tiene timeout ni afirma valores, y `touch_test.go` pasa con cualquier intervalo | Revisor de tests; mutaciones con `-overlay` (`scratchpad/mut14/`) | Sumarlo a T-82 |
| H-64 | Medio | Sospechas de rendimiento sin medir. (a) El lookup de API key en Postgres no tiene timeout, corre antes del rate limit y comparte un pool de 10 conexiones; con claves aleatorias bien formadas o con Redis caído, una base lenta frena también las claves válidas. (b) El `UPDATE` en lote de `last_used_at` recorre un `map` y puede chocar en deadlock entre réplicas; se pierde el lote | Auditor de rendimiento; `auth/apikey.go:44`, `apikeys/lookup.go:55-58,109-127` | `context.WithTimeout` corto en `load`, ordenar los `ids` antes del `Exec`, exportar `pool.Stat()`. Medir con `vegeta` contra el compose |
| H-65 | Bajo | Rendimiento y benchmarks: `ReverseProxy` sin `BufferPool` (32 KB por request); B-27 suma 3 allocs; `NewTable` pasa de 1,9 a 3,2 ms con 1 000 rutas; `BenchmarkLookup1000` dice "worst case" y mide el mejor; ningún test de RNF-01 cubre el prefijo compartido | Benchmarks del auditor (`scratchpad/bench/`) | `BufferPool` con `sync.Pool`; benchmark con prefijo compartido y corregir el comentario |
| H-66 | Bajo | Detalles de B-27, B-28 y T-77/T-81: (a) `stall` culpa al cliente si el upstream se cuelga durante un upload en streaming (supuesto de B-27); (b) el `ReadAll` con reintento da 504 donde B-27 pide 408; (c) otros headers declarados como trailer llegan sin valor; (d) `pool_min_conns > 12` rompe el arranque sin un error claro; (e) `adminActor` es un string duplicado del rol; (f) `upstream_url` se compara literal | Revisor; `transport.go:78,100,247,307-311`, `proxy.go:41-45`, `app.go:179-186`, `register.go:38,192` | Tarea de pulido |
| H-67 | Bajo | `docs/04-tareas.md`: la condición de entrega de la decimotercera queda pendiente de esta verificación. B-27 se confirma, y T-83 también para el caso de H-50, pero no para H-57 | `04-tareas.md:735` | Actualizarla al sumar las tareas de esta verificación |

### 5.2 Siguen de verificaciones anteriores
| ID | Severidad | Estado |
|---|---|---|
| H-50 | — | Cerrado por T-83 para patrones con distinta cantidad de segmentos (CA-01.9 contra el compose). Lo que queda pasa a H-57 |
| H-48, H-49, H-52 | — | Cerrados por B-27 (comprobado contra el compose) |
| H-51 | — | Cerrado por B-28. El hueco de test va a H-63 |
| H-29 | — | Cerrado en lo que pide C-06 (T-77). Lo que queda pasa a H-59 y H-60 |
| H-41 | — | Cerrado por T-81 (pool dimensionado, `last_used_at` en lote, claves mal formadas sin lookup) |
| H-53 | Medio | Sigue en T-82 |
| H-22 | Medio | `TestCA_25_3` volvió a fallar en integración ("only 380 reloads"). Va con T-82 |
| H-34, H-35, H-37 a H-40, H-42, H-43, H-46 | Medio | Siguen como en la decimotercera. H-38 y H-46 esperan la decisión del usuario; H-40 está en T-82 |
| H-54, H-55 | Bajo | Siguen (tarea de pulido) |
| H-02 a H-06, H-10, H-11, H-13, H-15 a H-21, H-23 a H-26, H-28, H-30, H-44, H-45, H-47 | Bajo/Medio | Siguen como estaban |

## 6. Conclusión
**NO APTO**: hay 3 ❌, 1 Crítico y 1 Alto abiertos.
- **Lo que se cerró:** B-27 (H-48, H-49, H-52), B-28 (H-51), T-81 (H-41), T-77 en lo que pide C-06 (H-29) y T-83 en el caso de H-50. Lo comprobé con tests y contra el compose.
- **Crítico, nuevo:** H-57. La coincidencia de C-05 agrupa por forma y no por patrón, así que `/r/{id}` y `/r/{id}.pdf` con auth distinta vuelven a permitir acceso anónimo. Necesita `/cambio` de CA-01.10 y CA-02.1.
- **Alto, nuevo:** H-58. Con el token `register`, un servicio nuevo toma las rutas de otro que tiene `{` a mitad de segmento, porque RN-27 no se adaptó a C-05. Necesita `/cambio`.
- **Medio, con ❌:** H-59. Por una carrera en el primer registro, el token `register` todavía cambia un `upstream_url` (CA-16.10).

**Propuesta para volver a APTO:**

| ID | Hallazgo | Severidad |
|---|---|---|
| T-84 | H-57 y H-61, después de un `/cambio` de CA-01.10, CA-02.1 y S-36 | Crítico |
| T-85 | H-58, después de un `/cambio` de RN-27 | Alto |
| B-29 | H-59 | Medio (❌ de CA-16.10) |
| T-86 | H-60, después de un `/cambio` de RN-28 | Medio |
| B-30 | H-62 | Medio |

H-63 (con H-22 y H-53) se suma a T-82; H-54, H-55 y H-64 a H-66 van a T-87 (pulido y medición). Agregadas a `04-tareas.md` v1.6.

**Condiciones de entrega:**
- B-27 y B-25 están confirmadas: se levanta la condición "no exponer a internet hasta B-23/B-27".
- La condición de C-05 queda así: no declarar, bajo el mismo prefijo estático, rutas con distinto `auth_type`, `auth_scopes` o `rate_limit_rpm` cuyos patrones solo difieran después de una `}` o en la `/` final (H-57, H-61). Rige hasta T-84.
- Se suma: no usar `{` a mitad de segmento (`/v{n}`) en rutas protegidas mientras haya clientes con `REGISTER_TOKEN` que no sean de confianza total (H-58). Rige hasta T-85.
