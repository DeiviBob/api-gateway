# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-17
> Alcance: Fase 1 hasta T-13 (HU-01, HU-04, HU-16, HU-17 parcial, CA-23.1, HU-24, HU-25 parcial, CA-26.3/26.4, CA-28.4, HU-32 parcial, RNF-01, RNF-10) y B-08, T-71 · Spec v1.2 · Última tarea incluida: T-13

Quinta verificación. Rango revisado: `38440bf..634c9ad`. Las verificaciones anteriores (Fase 0) están en git; §5.1 resume qué quedó de ellas.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 84 tests de primer nivel pasan / 0 fallan (177 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 99 pasan / 0 fallan (192 con subtests), Postgres 18 con testcontainers |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` | OK |
| Build | `make build` | OK, imagen de 2 593 280 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup ./internal/routing` | 2 089 ns/op con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 | `TestCA_01_1_LongestPrefixWins` | ✅ | Ver H-01: con escapes de caracteres no reservados gana otra ruta |
| CA-01.2 | `TestCA_01_2_PrefixEndsOnSegmentBoundary`, `TestRouteMatchErrors` | ✅ | |
| CA-01.3 | `TestCA_01_3_MethodFilterIgnoresCase`, `TestRouteMatchErrors` | ✅ | |
| CA-01.4 | `TestCA_01_4_EmptyMethodsAcceptAny` | ✅ | |
| CA-01.5 | `TestCA_01_5_StaticPrefix` | ✅ | |
| CA-01.6 | `TestCA_01_6_InactiveServiceNotInTable`, `TestCA_01_6_And_25_6_…` (integración) | ✅ | |
| CA-01.7 | `TestCA_01_7_Normalize`, `TestCA_01_7_UpstreamGetsNormalizedPath` | ✅ | |
| CA-01.8 | `TestCA_01_8_EncodedSlashAndDotRejected`, `TestRouteMatchErrors` | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_1_…` a `TestCA_04_7_…` (`gateway_test.go`) | ✅ | Hop-by-hop probado en ambas direcciones |
| CA-16.1 | `TestCA_16_1_…` (unit e integración) | ✅ | |
| CA-16.2 | `TestCA_16_2_NameAndUpstreamRequired` | ✅ | |
| CA-16.3 | `TestCA_16_1_And_16_3_RegisterStoresDefaults` | ✅ | `validate_requests`/`tls_profile` quedan para HU-34+ |
| CA-16.4 | `TestCA_16_4_InvalidFields`, `TestCA_16_4_TrailingSlashStripped` | ✅ | Ver H-09 |
| CA-16.5 | `TestCA_16_5_ReRegisterUpdatesSentFieldsAndReactivates` | ✅ | Ver H-04 (las rutas no siguen el nuevo `upstream_url`) |
| CA-16.6 | `TestCA_16_1_RoutesCountsServiceRoutes` | ✅ | |
| CA-16.7 | `TestCA_16_7_BodyVersionWinsOverSpec` | ✅ | |
| CA-16.8 | `TestCA_16_8_And_23_1_…`, `TestCA_16_8_RegisterRebuildsTableBeforeAnswering`, `TestCA_16_1_And_16_8_…` | ✅ | Ver H-03 |
| CA-17.1 | `TestCA_17_1_And_17_4_…`, `TestCA_17_1_RegisterCreatesRoutesWithDefaults` | ✅ | |
| CA-17.4 | `TestCA_17_1_And_17_4_PathPatternAndIgnoredKeys` | ✅ | |
| CA-17.5 | `TestCA_17_5_DownloadFailures`, `TestCA_17_5_FailedDiscoveryChangesNothing` | ✅ | |
| CA-23.1 | `TestCA_16_8_And_23_1_VersionNotifyAndAuditInSameTx` | ✅ | Para `register`; ver H-02 (credenciales en `after`) y H-10 |
| CA-24.1 a 24.7 | `TestCA_24_*` (`admin_test.go`) | ✅ | Matriz rol × endpoint; 413 también con relleno tras un JSON válido |
| CA-25.1 | `TestCA_32_2_And_32_3_Readyz`, `TestCA_25_1_OnlyProbesAndMetricsBeforeTable` | ⚠️ | `/readyz` ✅; "puerto público cerrado" es de T-14 |
| CA-25.2 | `TestCA_25_2_ReloadDiscardsOlderVersions`, tests de CA-16.8 | ✅ | |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | ~780 k lecturas y ~1 000 recargas en 1 s; ver H-21 |
| CA-25.6 | `TestCA_01_6_And_25_6_TableHoldsOnlyActiveServices` | ⚠️ | Versión y rutas activas ✅; la métrica `gateway_config_version` es de T-33 |
| CA-26.3 | `TestCA_26_3_MigrateUpDownUpKeepsSchema`, `TestCA_26_3_ConfigStateHasSingleRow` | ✅ | |
| CA-26.4 | `TestCA_26_4_ConcurrentMigratorsApplyOnce`, `TestCA_26_4_SecondMigratorWaitsForLock` | ✅ | |
| CA-27.x (redacción, B-08) | `TestConfig_DoesNotLeakSecrets`, `TestConfig_RedactsCredentialsInEveryURLShape` | ✅ | B-09 (huecos de test) sigue abierta |
| CA-28.4 | `TestCA_28_4_RequestIDReachesUpstreamAndErrors`, tests de `httpx` | ✅ | Ver H-12 |
| CA-32.1 | `TestCA_32_1_HealthzWithoutTokenOrTable` | ✅ | |
| CA-32.2 | `TestCA_32_2_And_32_3_Readyz`, integración de `admin` | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` (con `synctest`) | ⚠️ | Sin tabla y base lenta ✅; `shutting down` es de T-47 |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000` | ✅ | Ver H-18: el benchmark no mide el peor caso |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 30 ✅ · 0 ❌ · 3 ⚠️ (las tres partes pendientes están asignadas a T-14, T-33 y T-47)

## 3. Prueba manual
No aplica todavía: hasta T-14 no hay `docker compose` ni binario que levante los servidores. La API de administración y el proxy se ejercitan con `httptest` y con Postgres real en los tests de integración.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| Sonda: rutas `/api/v1/orders` y `/api/v1/orders/admin`, `GET /api/v1/orders/%61dmin` | Que vaya a la ruta `…/admin` o se rechace | Va a la ruta corta; el upstream recibe `/api/v1/orders/%61dmin` (H-01) |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos. Un **Alto**: el enrutamiento compara el path escapado y el upstream lo decodifica (H-01, confirmado con una sonda). Medios: credenciales en `upstream_url`, recarga con el contexto del cliente y re-registro que no mueve el tráfico. Además 9 Bajos de validación, logs y headers.
- **Tests (`vibe:revisor-tests`):** **no terminó**. Se cortó por el límite de uso de la cuenta (límite mensual de gasto) y no entregó informe. La matriz de §2 se armó a mano a partir de los nombres de los tests, sin mutaciones.
- **Seguridad (`vibe:auditor-seguridad`):** **no terminó**, por el mismo motivo. Los puntos de seguridad de §5 salen del revisor general y de la sonda.
- **Rendimiento (`vibe:auditor-rendimiento`):** sin Críticos ni Altos; el camino caliente cumple el diseño. Medios: `ReverseProxy` sin `BufferPool` (32 KiB por request) y un `INSERT` por operación en el registro. Bajos: log síncrono, `url.Parse` por request, benchmark sin el peor caso y `Reload` que consulta antes de comparar versiones. No corrió mediciones: todo sale de leer el código.
- **Ponytail (`/ponytail-review` de `38440bf..HEAD`):** veredicto "Ship". Tres hallazgos: chequeo de IP confiable duplicado (H-15), mensaje de validación no determinista (H-11) y `Hijack` que marca 101 aunque falle (H-13). No sobra código.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | La ruta se resuelve sobre el path escapado y el upstream lo decodifica: `/api/v1/orders/%61dmin` va a la ruta `/api/v1/orders` aunque exista `/api/v1/orders/admin`. Cuando haya auth, scopes y límites por ruta (T-20+), permite saltear la política de la ruta más específica | Sonda en `gateway` (§3); `routematch.go:24`, `proxy.go:37-39`; `table_test.go` solo prueba `%20` | Después de rechazar `%2F`/`%2E`, enrutar y reenviar con el path decodificado y normalizado (o canonicalizar los escapes de no reservados); test con `%61dmin` |
| H-02 | Medio | `upstream_url` acepta credenciales (`http://u:p@svc`), que quedan en `audit_log.after` y en `routes` (RNF-07, CA-23.1) | `register.go:54`, `:157-161` | Rechazar `u.User != nil` con 400 `invalid upstream_url`, como `config.parseWebURL` |
| H-03 | Medio | `Reload` usa el contexto del cliente después del commit: si el cliente corta, la base cambió y la tabla queda vieja hasta la próxima escritura (no hay listener ni recarga cada 30 s todavía) | `admin/register.go:33` | `context.WithoutCancel(r.Context())` con un timeout propio |
| H-04 | Medio | Re-registrar con otro `upstream_url` actualiza `services`, pero las rutas `openapi` siguen apuntando a la URL vieja | `register.go:181-193` (`ON CONFLICT DO NOTHING`), `proxy.go:33` | Que T-21 cubra explícitamente la actualización de `upstream_url`/`upstream_urls`, con su test |
| H-05 | Medio | `ReverseProxy` sin `BufferPool`: 32 KiB de basura por request | `proxy.go:28-54`; stdlib `reverseproxy.go` | `BufferPool` sobre `sync.Pool`, después de medir con un benchmark de `NewHandler` |
| H-06 | Medio | El registro hace un `INSERT` por operación del spec dentro de la tx, con el `FOR UPDATE` tomado | `register.go:183-191` | Una sentencia con `unnest` o `pgx.Batch` |
| H-07 | Bajo | Log JSON síncrono con mutex: puede haber contención con stdout lento (sin medir) | `logging.go:20`, `obs/log.go:10` | Medir con un perfil de mutex antes de tocar |
| H-08 | Bajo | Una clave del spec sin `/` inicial genera un patrón que nunca coincide (`/api` + `users` = `/apiusers`) | `discovery.go:72` | Descartar o rechazar las claves que no empiezan con `/` |
| H-09 | Bajo | `public_prefix` solo exige `/` inicial: acepta `..`, `//`, `{`, `?` | `register.go:58-62` | Exigir `path.Clean(p) == p` y que no tenga `{?#` |
| H-10 | Bajo | Dos registros simultáneos de un nombre nuevo: el segundo hace UPDATE pero audita `before = null` | `register.go:137` | Tomar `before` del UPSERT (CTE) |
| H-11 | Bajo | El mensaje de validación cambia entre llamadas si hay varios enteros inválidos (recorre un `map`) | `register.go:63-70` | Slice ordenado |
| H-12 | Bajo | `X-Request-ID` puede salir duplicado si el upstream manda el suyo | `proxy.go:43-50` | `resp.Header.Del(httpx.RequestIDHeader)` en `ModifyResponse` |
| H-13 | Bajo | `statusWriter.Hijack` marca 101 aunque el hijack falle | `logging.go:58-60` | Asignar el status solo si `err == nil` |
| H-14 | Bajo | `ErrorHandler` loguea ERROR y responde 502 también cuando el cliente cancela | `proxy.go:51-54` | Tratar `context.Canceled` aparte (T-45) |
| H-15 | Bajo | El chequeo de IP confiable está duplicado entre `gateway` y `httpx` | `proxy.go:84-96`, `httpx/clientip.go:46-53` | Exportar un helper en `httpx` |
| H-16 | Bajo | El descubrimiento sigue hasta 10 redirecciones hacia cualquier host (agrava el SSRF aceptado) | `NewRegistry` (`register.go`) | `CheckRedirect` con `http.ErrUseLastResponse` |
| H-17 | Bajo | `url.Parse` del upstream y asignaciones menores en cada request | `proxy.go:32`, `normalize.go:19`, `routematch.go:39` | Parsear una vez en `NewTable`; el resto, solo si el perfil lo muestra |
| H-18 | Bajo | `BenchmarkLookup1000` no mide el peor caso (un 404 que recorre todo, prefijos con raíz común) | `table_bench_test.go:23` | Agregar un caso de miss y prefijos con raíz común |
| H-19 | Bajo | `Reload` corre la consulta completa antes de comparar versiones, con el mutex tomado | `reloader.go:29-37` | Con el listener (T-22), saltear si la versión del aviso ≤ la cargada |
| H-20 | Bajo | `depguard` no marca los imports en blanco (`import _ ".../catalog"`) en el camino caliente | Sonda de T-12 (nota en `04-tareas.md`) | Riesgo conocido; revisar en `/verificar` o con un test de imports |
| H-21 | Bajo | El test de CA-25.3 guarda todas las latencias (cientos de miles) y el GC cae dentro del p99: riesgo de que falle a veces | `reloader_test.go:30-93` | Muestrear o preasignar si aparece inestable en CI |

### 5.1 Hallazgos de verificaciones anteriores
| Anterior | Estado |
|---|---|
| H-01, H-03, H-06 (redacción) | Cerrados por B-08 |
| H-07, H-08, H-10, H-11 (CI e imagen) | Cerrados por T-71 |
| H-02, H-04, H-05, H-14 (huecos de test de config) | Abiertos en B-09 |
| H-09, H-12, H-13, H-15 | Siguen abiertos como Bajos (tareas naturales: T-14, T-24, T-46) |

## 6. Conclusión
**NO APTO.** No hay ❌ en los CA, pero queda abierto un hallazgo **Alto** (H-01), confirmado con una sonda. Además, dos revisiones no terminaron, la de tests y la de seguridad, por el límite de gasto de la cuenta. Hay que completarlas antes de declarar la fase apta.

Para pasar a APTO:
1. Corregir H-01 (propuesta: `B-10`).
2. Volver a correr `vibe:revisor-tests` y `vibe:auditor-seguridad` cuando haya cupo.
3. Decidir sobre los Medios. H-02 y H-03 son correcciones chicas de seguridad y consistencia. H-04 va en T-21, y H-05 y H-06 conviene medirlos antes.
