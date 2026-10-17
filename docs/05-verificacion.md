# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-17
> Alcance: Fase 1 hasta T-13 + B-10, B-11, B-12 (HU-01, HU-04, HU-16, HU-17 parcial, CA-23.1, HU-24, HU-25 parcial, CA-26.3/26.4, CA-28.4, HU-32 parcial, RNF-01, RNF-10) y B-08, T-71 · Spec v1.2 · Última tarea incluida: T-13 (+ B-12)

Sexta verificación. Rango revisado: `38440bf..d34f63f`. La quinta (`7d36855`, NO APTO por un Alto) quedó en git; su Alto y dos de sus Medios se cerraron con B-10, B-11 y B-12 (ver §5.1).

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 86 tests de primer nivel pasan / 0 fallan (179 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 101 pasan / 0 fallan (194 con subtests); Postgres 18 con testcontainers |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` | OK |
| Build | `make build` | OK, imagen de 2 593 280 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup ./internal/routing` | ~2 µs/op con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 | `TestCA_01_1_LongestPrefixWins`, `TestCA_01_1_EscapedCharactersRouteLikeTheirDecodedForm` | ✅ | B-10; ver H-01 (rutas de otro servicio) |
| CA-01.2 | `TestCA_01_2_PrefixEndsOnSegmentBoundary`, `TestRouteMatchErrors` | ✅ | |
| CA-01.3 | `TestCA_01_3_MethodFilterIgnoresCase`, `TestRouteMatchErrors` | ✅ | |
| CA-01.4 | `TestCA_01_4_EmptyMethodsAcceptAny` | ✅ | |
| CA-01.5 | `TestCA_01_5_StaticPrefix` | ✅ | |
| CA-01.6 | `TestCA_01_6_InactiveServiceNotInTable`, `TestCA_01_6_And_25_6_…` (integración) | ✅ | |
| CA-01.7 | `TestCA_01_7_Normalize`, `TestCA_01_7_UpstreamGetsNormalizedPath` | ✅ | Ver H-03 (`..;`, `\`) |
| CA-01.8 | `TestCA_01_8_EncodedSlashAndDotRejected`, `TestRouteMatchErrors` | ❌ | Con un carácter crudo como `{` o `"` en el path, `%2F`/`%2E` llegan decodificados al chequeo: `/api/v1/public%2F..%2Fadmin{` llega al upstream como `/api/v1/admin%7B` (H-25) |
| CA-04.1 a 04.4 | `TestCA_04_1_…` a `TestCA_04_4_…` | ✅ | |
| CA-04.5 | `TestCA_04_5_ForwardedHeadersAndNoHopByHop` | ✅ | `Forwarded` se envía pero no se afirma (H-16) |
| CA-04.6 | `TestCA_04_6_ForwardedProtoOnlyFromTrustedProxy` | ✅ | Reusa `got` entre vueltas (H-16) |
| CA-04.7 | `TestCA_04_7_ResponseKeptExceptCORS` | ✅ | |
| CA-16.1 | `TestCA_16_1_…` (unit e integración) | ✅ | |
| CA-16.2 | `TestCA_16_2_NameAndUpstreamRequired` | ✅ | |
| CA-16.3 | `TestCA_16_1_And_16_3_RegisterStoresDefaults` | ✅ | |
| CA-16.4 | `TestCA_16_4_InvalidFields`, `TestCA_16_4_TrailingSlashStripped` | ✅ | B-11; faltan límites válidos (H-12), formato del prefijo (H-17) |
| CA-16.5 | `TestCA_16_5_ReRegisterUpdatesSentFieldsAndReactivates` | ✅ | Solo 2 campos probados (H-10) |
| CA-16.6 | `TestCA_16_1_RoutesCountsServiceRoutes` | ✅ | |
| CA-16.7 | `TestCA_16_7_BodyVersionWinsOverSpec` | ✅ | |
| CA-16.8 | `TestCA_16_8_…` (3 tests), `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | B-12 |
| CA-17.1 | `TestCA_17_1_And_17_4_…`, `TestCA_17_1_RegisterCreatesRoutesWithDefaults` | ✅ | Timeout de 10 s sin test (H-08) |
| CA-17.4 | `TestCA_17_1_And_17_4_PathPatternAndIgnoredKeys` | ✅ | |
| CA-17.5 | `TestCA_17_5_DownloadFailures`, `TestCA_17_5_FailedDiscoveryChangesNothing` | ✅ | |
| CA-23.1 | `TestCA_16_8_And_23_1_VersionNotifyAndAuditInSameTx` | ✅ | `before` solo se mira si es nulo (H-11); ver H-04 |
| CA-24.1 a 24.7 | `TestCA_24_*` (`admin_test.go`) | ✅ | `bearer` en minúscula sin test (H-16) |
| CA-25.1 | `TestCA_32_2_And_32_3_Readyz`, `TestCA_25_1_OnlyProbesAndMetricsBeforeTable` | ⚠️ | `/readyz` ✅; "puerto público cerrado" es de T-14 |
| CA-25.2 | `TestCA_25_2_ReloadDiscardsOlderVersions`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | `<=` vs `<` no se distingue (H-16) |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | Puede fallar sin motivo en CI (H-06) |
| CA-25.6 | `TestCA_01_6_And_25_6_TableHoldsOnlyActiveServices` | ⚠️ | La métrica `gateway_config_version` es de T-33 |
| CA-26.3 | `TestCA_26_3_MigrateUpDownUpKeepsSchema`, `TestCA_26_3_ConfigStateHasSingleRow` | ✅ | |
| CA-26.4 | `TestCA_26_4_ConcurrentMigratorsApplyOnce`, `TestCA_26_4_SecondMigratorWaitsForLock` | ✅ | |
| CA-27.x (redacción, B-08) | `TestConfig_DoesNotLeakSecrets`, `TestConfig_RedactsCredentialsInEveryURLShape` | ✅ | B-09 sigue abierta |
| CA-28.4 | `TestCA_28_4_RequestIDReachesUpstreamAndErrors`, tests de `httpx` | ✅ | Ver H-16 y H-19 |
| CA-32.1 | `TestCA_32_1_HealthzWithoutTokenOrTable` | ✅ | No prueba que no consulte la base (H-16) |
| CA-32.2 | `TestCA_32_2_And_32_3_Readyz`, integración de `admin` | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` (`synctest`) | ⚠️ | Límite de 1 s sin test (H-07); `shutting down` es de T-47 |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, `depguard` | ⚠️ | p99 ✅; el chequeo "sin SQL en el camino caliente" no cubre `routing` (H-02) |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | No prueba que el proxy use ese pool (H-09) |

**Resumen:** 29 ✅ · 1 ❌ · 4 ⚠️ (❌ CA-01.8 por H-25; de los ⚠️, tres son partes asignadas a T-14, T-33 y T-47, y RNF-01 por H-02)

## 3. Prueba manual
No aplica todavía: hasta T-14 no hay `docker compose` ni binario que levante los servidores. Se usaron sondas con `go test -overlay`, sin tocar el árbol de trabajo.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `GET /api/v1/orders/%61dmin` con rutas `/api/v1/orders` y `/api/v1/orders/admin` | Ruta `admin` (B-10) | ✅ Ruta `admin`; el upstream recibe `/api/v1/orders/admin` |
| `GET /api/v1/orders/health/..;/orders` con rutas `health` y `orders` | 400 o la ruta `orders` | ❌ Entra por `health`; el upstream recibe `/health/..;/orders` (H-03) |
| `GET /api/v1/orders/health/..%5corders` | 400 o la ruta `orders` | ❌ Entra por `health`; el upstream recibe `..%5Corders` (H-03) |
| Import de `platform/db` en `internal/routing/table.go` | Lint en rojo (RNF-01) | ❌ 0 issues y compila (H-02) |
| Mutación `Timeout: 0` en `NewRegistry` | Algún test en rojo | ❌ Verde (H-08) |
| Mutación `Transport: http.DefaultTransport` en `newProxy` | Algún test en rojo | ❌ Verde (H-09) |
| `GET /api/v1/public%2F..%2Fadmin{` | 400 `invalid path` (CA-01.8) | ❌ 418 del upstream, que recibe `/api/v1/admin%7B` (H-25) |
| `GET /a%2e%2e/x"` | 400 `invalid path` | ❌ El upstream recibe `/a../x%22` (H-25) |
| `GET /files/a%3Bb`, `/users/a%2Bb`, `/u/x%40y` | El upstream recibe los mismos bytes | ❌ Recibe `a;b`, `a+b`, `x@y` (H-26, regresión de B-10) |
| `GET /p/%25` | `/p/%25` | ✅ |

## 4. Revisión de código
- **General (`vibe:revisor`, quinta verificación):** su Alto (H-01 anterior) y dos Medios quedaron cerrados por B-10, B-11 y B-12. Los demás siguen abajo.
- **General de los arreglos (`vibe:revisor`, `634c9ad..HEAD`):** B-11 y B-12 hacen lo que prometen, aunque cada uno deja abierta una variante de la misma causa (query en `upstream_url`, H-04; commit ambiguo, H-27). Un **Alto**, previo a B-10 pero en el código que toca: `%2F`/`%2E` esquivan el 400 si el path trae un carácter crudo que `net/url` re-escapa (H-25, confirmado; CA-01.8 ❌). Un Medio que **introdujo B-10**: los reservados codificados (`%3B`, `%2B`, `%40`…) llegan decodificados al upstream (H-26, confirmado). Además coincide con el auditor de seguridad en el bypass con `;` (H-03).
- **Tests (`vibe:revisor-tests`):** la mayoría de los CA tienen un test que fallaría. Un **Alto**: el chequeo "sin SQL en el camino caliente" (RNF-01) no cubre `routing` (confirmado, H-02). Medios: el test de CA-25.3 depende del reloj, faltan tests de los timeouts de 1 s y 10 s y del pool del proxy, CA-16.5 y CA-23.1 están cubiertos a medias, y no hay test del re-registro con descubrimiento. Sus mutaciones son razonadas, no ejecutadas: confirmé tres con `-overlay` (§3).
- **Seguridad (`vibe:auditor-seguridad`):** sin Críticos. Un **Alto**: un servicio puede quedarse con rutas de otro (H-01). Medios: `..;` y `\` resueltos por el upstream (confirmado, H-03), credenciales en la query de `upstream_url` (H-04) y un SSRF más amplio que el riesgo aceptado (H-05). B-10, B-11 y B-12 quedan bien. No hay secretos en el historial y `govulncheck` está limpio.
- **Rendimiento (`vibe:auditor-rendimiento`, quinta verificación):** sin Críticos ni Altos. Sus hallazgos siguen abiertos (H-14, H-15, H-20 a H-23).
- **Ponytail:** `/ponytail-review` de `38440bf..634c9ad` da "Ship" con 3 Bajos (H-18, H-21, H-22). El repaso de B-10 a B-12 (unas 40 líneas) no encuentra código que sobre.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | Un servicio puede quedarse con el tráfico de otro: su `openapi.json` o su `public_prefix` pueden declarar paths dentro del prefijo de otro servicio, y gana el prefijo más largo sin importar el dueño. Una clave del spec sin `/` cruza el límite de segmento (`/api` + `x` = `/apix`), y `"/"` sin prefijo crea una ruta comodín | Sondas del auditor; `discovery.go:71-72`, `register.go:58`, `route.go:28` | Es una decisión de diseño que la spec no cubre: `/cambio` para exigir paths dentro del propio prefijo y rechazar con 409 los prefijos que se solapan, o registrarlo como riesgo aceptado en arquitectura §9. Rechazar ya las claves sin `/` (bug) |
| H-02 | Alto | El chequeo "sin SQL en el camino caliente" (RNF-01) no cubre `internal/routing`: `Lookup` y `Reloader` podrían consultar la base sin que nada falle | Mutación: import de `platform/db` en `table.go` → lint 0 issues (§3); `.golangci.yml:33` (routing solo en la regla de dominio) | Regla `depguard` para `routing` que prohíba `platform/db` y `pgx` (sin `$test`), verificada con la misma mutación |
| H-03 | Medio | Paths con `;` (`..;`, `admin;x`), `\` (`%5c`) o `%00` pasan sin resolver: el gateway enruta por el segmento anterior y algunos upstreams (Tomcat, Spring) los resuelven como `..`. Es un bypass latente para cuando haya auth por ruta (T-25+) | Sonda §3; `normalize.go` | 400 `invalid path` si el path decodificado tiene `;`, `\` o NUL; casos en CA-01.7/01.8 |
| H-04 | Medio | `upstream_url` acepta query (`?access_token=…`), fragmento, puerto fuera de rango y espacios; la query termina en `audit_log` y en `routes` (RNF-07), arma una URL rota para `openapi.json` y se mezcla en cada request reenviada | Sonda del auditor sobre `validate`; `register.go:55`; revisor general | Mismas reglas que `config.parseWebURL` (sin query ni fragmento, puerto válido) |
| H-05 | Medio | El SSRF de `register` es más amplio que lo aceptado en §9: sigue hasta 10 redirecciones a cualquier host (metadata de la nube) y devuelve el error de red tal cual, lo que sirve para escanear puertos | Sondas del auditor (redirect a `/latest/meta-data/`, `connection refused`); `register.go:110`, `discovery.go:46-52` | `CheckRedirect` con `http.ErrUseLastResponse`, motivos genéricos (detalle al log) y actualizar el riesgo en §9 |
| H-06 | Medio | El test de CA-25.3 usa el reloj real con 100 goroutines, `-race` y umbrales ajustados (p99 < 1 ms, ≥ 500 recargas): puede fallar sin motivo en un runner chico | `reloader_test.go:87`, `:91` | Parte determinista con un número fijo de recargas; el p99 en un test sin `-race` o en el benchmark |
| H-07 | Medio | Ningún test prueba que `/readyz` corte a 1 s: con `readyDBTimeout = time.Hour` sigue en verde | Análisis del revisor (synctest avanza el reloj igual) | Medir `time.Since(start) == time.Second` dentro de la burbuja; caso de 900 ms → 200 |
| H-08 | Medio | Ningún test prueba el timeout de 10 s del OpenAPI (CA-17.1) | Mutación `Timeout: 0` → verde (§3) | Afirmar `NewRegistry(nil, 1).HTTP.Timeout == 10*time.Second` |
| H-09 | Medio | Ningún test prueba que el proxy use el pool de RNF-10 | Mutación `Transport: http.DefaultTransport` → verde (§3) | Afirmar el `Transport` de `newProxy` |
| H-10 | Medio | CA-16.5 solo prueba `health_path` (se conserva) y `upstream_url` (se actualiza): un `COALESCE` invertido en otro campo pasaría | `register_integration_test.go:85` | Comparar la fila entera tras re-registrar con todo y con lo mínimo |
| H-11 | Medio | CA-23.1: `before` solo se mira si es nulo; guardar `before = after` pasaría | `register_integration_test.go:139` | Afirmar `before->>'upstream_url'` en la segunda fila |
| H-12 | Medio | No hay test del re-registro con descubrimiento (lo que hace `echo` en cada arranque) ni de los límites válidos de CA-16.4 (peso 0 y 100, enteros 0) | Análisis del revisor (quitar `ON CONFLICT` o usar `*w <= 0` pasarían) | Registrar dos veces con el mismo spec y esperar 3 rutas con los mismos ids; agregar 0/100 a las entradas válidas |
| H-13 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` existentes | `register.go:181-193`, `proxy.go:33` (quinta verificación) | Que T-21 lo cubra explícitamente, con test |
| H-14 | Medio | `ReverseProxy` sin `BufferPool`: 32 KiB de basura por request | `proxy.go:28-54` (auditor de rendimiento) | `BufferPool` con `sync.Pool`, después de medir |
| H-15 | Medio | El registro inserta una ruta por `INSERT` y sin tope de operaciones: un spec de 10 MB puede crear decenas de miles de rutas y degradar el `Lookup` lineal | `register.go:183-191`; auditores de rendimiento y seguridad | Una sentencia con `unnest` y un tope de operaciones (p. ej. 1 000) |
| H-16 | Bajo | Huecos menores de test: `Forwarded` no afirmado (CA-04.5), `got` reusado en CA-04.6, `bearer` en minúscula, `HEAD` con readonly, `X-Request-ID` en 400/502 y largo 128, `%252F` hasta el upstream, `healthz` sin `Ping`, `<=` vs `<` en `Reload`, timeout de la recarga de B-12, reloj del host vs de la base en CA-16.5 | Informe del revisor de tests (puntos 9 a 17) | Sumarlos a la corrección de H-07 a H-12 |
| H-17 | Bajo | `public_prefix` solo exige `/` inicial: acepta `..`, `//`, `{`, `?`, `#`, `;` | `register.go:58-63`; revisor y auditor | Exigir `Normalize(p) == p` y sin esos caracteres |
| H-18 | Bajo | El mensaje de validación cambia entre llamadas (recorre un `map`) | `register.go:63-70` | Slice ordenado |
| H-19 | Bajo | `X-Request-ID`: puede salir duplicado si el upstream manda el suyo, y en 9090 el que manda el cliente queda en `audit_log` (se puede falsear la correlación) | `proxy.go:43-50`, `requestid.go:29`, `admin/register.go:22` | Borrarlo en `ModifyResponse`; en 9090 generar siempre el id |
| H-20 | Bajo | Dos registros simultáneos de un nombre nuevo: el segundo audita `before = null` | `register.go:137` | Tomar `before` del UPSERT |
| H-21 | Bajo | `statusWriter.Hijack` marca 101 aunque falle; `ErrorHandler` loguea ERROR y responde 502 cuando el cliente cancela | `logging.go:58-60`, `proxy.go:51-54` | Status solo si `err == nil`; `context.Canceled` aparte (T-45) |
| H-22 | Bajo | Chequeo de IP confiable duplicado entre `gateway` y `httpx` | `proxy.go:84-96`, `clientip.go:46-53` | Un helper exportado en `httpx` |
| H-23 | Bajo | Rendimiento menor: log síncrono (sin medir), `url.Parse` por request, benchmark sin el peor caso, `Reload` que consulta antes de comparar versiones | Auditor de rendimiento | Medir antes; ajustar el benchmark |
| H-25 | Alto | CA-01.8 se puede esquivar: `routeMatch` pasa `r.URL.EscapedPath()` a `Normalize`; si el path trae un carácter crudo que `net/url` re-escapa (`{`, `}`, `"`, `|`…), `EscapedPath` descarta `RawPath` y re-escapa el path ya decodificado, y el `%2F` original llega como `/` | Sonda §3: `/api/v1/public%2F..%2Fadmin{` → upstream `/api/v1/admin%7B`; `routematch.go:24` | Chequear el path tal como llegó: `cmp.Or(r.URL.RawPath, r.URL.EscapedPath())`; tests con `/a%2Fb{` y `/a%2e%2e/x"` → 400 |
| H-26 | Medio | Regresión de B-10: el upstream recibe los reservados codificados como literales (`%3B` → `;`, `%2B` → `+`, `%40` → `@`); según RFC 3986 no son equivalentes y Tomcat/Spring descartan lo que sigue a `;` | Sonda §3; `proxy.go:36-38`, `normalize.go` | `Normalize` devuelve dos formas: decodificada para enrutar y escapada-limpia para el upstream (`RawPath`); strip de prefijo por segmentos. Alternativa: decodificar solo los no reservados (RFC 3986 §6.2.2.2). Test por tabla de lo que recibe el upstream |
| H-27 | Medio | B-12 no cubre un commit ambiguo: `Register` sigue con `r.Context()`; si el cliente corta durante el `COMMIT`, pgx puede devolver error aunque la base confirmó, y se responde 500 sin recargar | `admin/register.go:23`, `db/tx.go:28` | Pasar a `Register` un contexto sin cancelación con tope propio (descarga + recarga) |
| H-28 | Bajo | El tope de 5 s de la recarga (B-12) no cubre la espera del mutex del `Reloader`, y el supuesto de 5 s no está en la arquitectura | `admin/register.go:38-40`, `reloader.go:29` | Anotarlo en arquitectura como detalle |
| H-24 | Bajo | `depguard` no marca los imports en blanco; cada test de integración levanta su propio Postgres (la suite va a crecer lineal) | Nota de T-12; revisor de tests | Riesgo conocido; contenedor compartido por paquete con `TestMain` |

### 5.1 Hallazgos de la quinta verificación
| Anterior | Estado |
|---|---|
| H-01 (ruta elegida con el path escapado) | Cerrado por B-10; el auditor lo confirmó (404 con `%61dmin`) |
| H-02 (credenciales en `upstream_url`) | Userinfo cerrado por B-11; la query sigue abierta en H-04 |
| H-03 (recarga con el contexto del cliente) | Cerrado por B-12 |
| H-04 a H-21 | Siguen abiertos con nueva numeración: H-13, H-14, H-15, H-23, H-01 (clave sin `/`), H-17, H-20, H-18, H-19, H-21, H-22, H-05, H-23, H-23, H-23, H-24, H-06 |
| Fase 0: B-09 y Bajos de config | B-09 sigue abierta |

## 6. Conclusión
**NO APTO.** Hay un ❌ (**CA-01.8**) y tres hallazgos **Altos** abiertos:
- **H-25** (bug de seguridad, CA-01.8): `%2F`/`%2E` esquivan el 400 con un carácter crudo en el path. Se corrige con `/arreglar`; conviene hacerlo junto con **H-26** (la regresión de B-10) y **H-03** (`;`, `\`, NUL), porque los tres tocan `Normalize` y lo que recibe el upstream.
- **H-01** (un servicio puede quedarse con rutas de otro) es de diseño: la spec no cubre los prefijos de distintos servicios. Hay que decidir entre `/cambio` (paths dentro del propio prefijo y 409 a los solapamientos) o aceptarlo como riesgo en arquitectura §9, igual que el SSRF. La parte de las claves sin `/` es un bug y se corrige igual.
- **H-02** (RNF-01 sin chequeo en `routing`): una regla de lint y su prueba de mutación.

Con eso resuelto y los Medios decididos, se repite `/verificar` antes de T-14.
