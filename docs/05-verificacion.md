# Verificación — API Gateway

> Resultado: APTO con condiciones | Fecha: 2026-10-18
> Alcance: todo lo implementado: Fase 0, Fase 1 (T-06 a T-14, T-72, T-74, B-10 a B-18), de la Fase 2 T-16, T-17 y T-73, B-19 y B-20 (HU-01, HU-04, HU-16 con CA-16.9, HU-17 parcial, HU-18, CA-23.1, HU-24, HU-25 parcial, CA-26.1/26.3/26.4, HU-27, CA-28.4, HU-32 parcial, HU-33, RN-25, RN-27, RNF-01, RNF-07, RNF-10) · Spec v1.4 · Última tarea incluida: B-20

Undécima verificación. Lo nuevo desde la décima (`69d6b8e`) es B-20 (`49d31df`): un re-register sin `public_prefix` descubre las rutas bajo el prefijo guardado. La décima (NO APTO por H-01) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 109 tests de primer nivel pasan / 0 fallan (210 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 149 pasan / 0 fallan (250 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 2 pasan / 0 fallan |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK, imagen de 4 460 032 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 2 148 ns/op, 0 allocs con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.7 | `TestCA_01_*` (`routing`, `gateway`) | ✅ | |
| CA-01.8, RN-25 | `TestCA_01_8_…`, `TestRouteMatchErrors`, `TestRN_25_…` | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-16.1 a 16.4, 16.6 a 16.8 | `TestCA_16_*`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | `public_prefix: "/"` borra el prefijo guardado (H-28) |
| CA-16.5 | `TestCA_16_5_*` (con `…WithoutPrefixDiscoversUnderStoredPrefix`), manual §3 | ✅ | B-20 cierra el H-01 de la décima. El caso con otros servicios (el 409) se comprobó solo a mano (H-04) |
| CA-16.9 | `TestCA_16_9_*`, `TestRN_27_*`, `TestRegisterErrors` (admin, 409) | ✅ | Un `public_prefix` sin rutas no se compara (H-18) |
| RN-27 | `TestRN_27_*` (con `TestRN_27_DeleteThatLeavesNestedPrefixChangesNothing`), manual §3 | ✅ | B-19 cierra el `DELETE`. S-35 sin test: el chequeo antes de `bumpVersion` queda en verde (H-04). Soltar un endpoint profundo de un canary obliga a un orden de borrado (H-24) |
| CA-17.1, 17.4, 17.5 | `TestCA_17_*` | ✅ | Discovery sin `public_prefix` solo con test unitario, no de integración (H-04). El cambio de prefijo (CA-17.10) es de T-21 y hoy rompe el strip de las rutas viejas (H-27) |
| CA-18.1 | `TestCA_18_1_*`, `TestCA_18_1_6_7_CreateListDelete` | ⚠️ | `host`, `canary_match`, `ip_*`, `cache_enabled` son de T-49+ y hoy se descartan sin aviso (H-03) |
| CA-18.2 | `TestCA_18_2_*` | ⚠️ | Host/CIDR/`canary_match` de T-49+; enteros fuera de `int4` → 500 (H-02); error de tipo sin nombrar el campo (H-17) |
| CA-18.3 | `TestCA_18_3_*` | ✅ | |
| CA-18.4 | `TestCA_18_4_*` | ✅ | Copia de campos no enviados sin test (H-04) |
| CA-18.5 | `TestCA_18_5_*`, `TestCA_18_4_5_Patch` | ✅ | |
| CA-18.6 | `TestCA_18_6_*`, manual §3 | ⚠️ | "Se recrea en el próximo registro" comprobado a mano (décima §3), sin test: un re-register que no descubra nada queda en verde (mutación, §3, H-04); T-21 reescribe esa parte |
| CA-18.7 | `TestCA_18_7_EmptyListIsAnArray`, `TestCA_18_1_6_7_…` | ✅ | |
| CA-18.8 | `TestCA_18_8_*`, manual §3 | ✅ | |
| CA-18.9 | `TestCA_18_9_*`, `TestCA_18_RouteWriteErrors` | ⚠️ | El aviso a otras instancias y el reintento de respaldo son de T-22 |
| CA-18.10 | `TestCA_18_10_*`, `TestRN_27_DeleteThat…`, manual §3 | ✅ | El 409 del `DELETE` por HTTP solo se comprobó a mano (H-04) |
| CA-23.1 | `TestCA_16_8_And_23_1_…`, `TestCA_23_1_*`, manual §3 | ✅ | Contenido de `before`/`after` sin test (H-04) |
| CA-24.1 a 24.7 | `TestCA_24_*`, manual §3 | ✅ | Token `register` sobre `/gateway/routes` → 403 a mano, sin test (H-04) |
| CA-25.1 | `TestCA_25_1_*` | ✅ | |
| CA-25.2 | `TestCA_25_2_*` | ✅ | El test de recargas serializadas depende de un `Sleep` (H-04) |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | Umbrales de tiempo real (H-22) |
| CA-25.6 | `TestCA_01_6_And_25_6_…` | ⚠️ | La métrica `gateway_config_version` es de T-33 |
| CA-26.1 | `TestCA_26_1_*` | ⚠️ | Redis y poller son de T-29/T-41 |
| CA-26.3, 26.4 | `TestCA_26_3_*`, `TestCA_26_4_*` | ✅ | |
| CA-27.1 a 27.9 | `config_test.go`, `TestCA_26_1_InvalidConfigExitsNamingVariable` | ✅ | |
| CA-28.4 | `TestCA_28_4_*` | ✅ | |
| CA-32.1, 32.2 | `TestCA_32_*`, manual §3 | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` | ⚠️ | `shutting down` es de T-47 |
| CA-33.1 | `make build`, `TestCA_33_1_…` | ✅ | Necesita internet (H-10) |
| CA-33.2 | `TestCA_33_2_…`, manual §3 | ⚠️ | Prometheus es de T-48 |
| CA-33.3 | Revisión de `README.md` y `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | El benchmark no mide el peor caso ni el 404 (H-23) |
| RNF-07 | `TestConfig_*`, revisión de seguridad | ⚠️ | Una query en `upstream_url` llega a `audit_log` y al GET de rutas (H-12) |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 28 ✅ · 0 ❌ · 10 ⚠️ (CA-18.1, 18.2, 18.6 y RNF-07 tienen partes propias sin cubrir en H-02, H-03, H-04 y H-12; el resto son partes asignadas a T-21, T-22, T-29/T-41, T-33, T-47, T-48 y T-49+)

## 3. Prueba manual
Compose con `docker compose -p verif --env-file <secretos generados> up -d --build --wait`; un `openapi.json` servido desde el host (`/` y `/orders` GET+POST) con log de pedidos; después `down -v`. Los pasos de RN-27 y B-19 de la décima no cambiaron de código y no se repitieron.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `register` de `orders` con `public_prefix=/api/v1/orders`, después sin `public_prefix` | 201 / 201, 3 rutas bajo `/api/v1/orders`, sin `/` ni `/orders` | ✅ (H-01 de la décima cerrado) |
| `register` de `orders-canary` con el mismo prefijo, después sin `public_prefix` | 201 / 201 (canary aceptado, sin 409) | ✅ |
| `register` de `c` con `/zz`, después sin `public_prefix` (hay otros servicios) | 201 / 201, rutas bajo `/zz` | ✅ |
| Proxy: `/echo/hello`, `/nope`, `/api/v1/orders`, `/zz` | 200 / 404 / 200 / 200 | ✅ |
| `audit_log` de los re-register | `service.register` en `ok`, `after.public_prefix` es el guardado | ✅ |
| Re-`register` de `c` con `public_prefix=/yy` (cambio) | CA-17.10 es de T-21; se mira el efecto | 201 con 6 rutas: las 3 `/zz` quedan con el prefijo `/yy` del servicio; `GET :8080/zz/orders` llega al upstream como `/zz/orders`, sin quitar el prefijo (CA-04.4), y el de `/yy/orders` llega como `/orders` (H-27) |
| Re-`register` de `c` con `public_prefix="/"`; servicio nuevo `d` con `"/"` | Se guarda como sin prefijo; con otros servicios debería dar 409 | 409 los dos (`… service "echo"`, `… service "c"`): RN-27 frena la ruta `/`. Si el servicio estuviera solo, por código queda `/` atrapando todo (`withPrefix("", "/")`, H-28) |

## 4. Revisión de código
- **General (`vibe:revisor`):** B-20 correcto. El prefijo efectivo sale del `RETURNING` del upsert, dentro de la transacción y con el servicio bloqueado, así que no hay carrera. `checkPrefixConflicts` compara las rutas ya con prefijo, el canary con el mismo prefijo sigue aceptado y `after` de la auditoría lleva el prefijo guardado. Sin Crítico ni Alto. Medio: un cambio de `public_prefix` deja las rutas viejas sin strip (lo reproduje, H-27). Bajos: `"/"` borra el prefijo y hay dos representaciones de "sin prefijo" (H-28); mensaje de error sin prefijo y nombre `PathPattern` (H-26); huecos de test (H-04).
- **Tests (`vibe:revisor-tests`):** el test de B-20 mata volver a `in.PublicPrefix`, quitar el caso `/` de `withPrefix` y el `RETURNING` sin `COALESCE`. Sobreviven dos mutaciones: "el re-register no descubre" (la corrí: verde en catalog y admin, §3) y "usar el prefijo guardado aunque el body mande otro". Marcó **Alto** la primera; la registro como **Medio** en H-04, igual que S-35 en la décima: el código descubre bien, comprobado en §3 y por el revisor general. Medios: sin discovery sin prefijo de punta a punta, sin test de prefijo nuevo. Bajos: `pairs` esconde `withPrefix`, `spec` compartido, sin caso HTTP sin la clave (H-22).
- **Seguridad (`vibe:auditor-seguridad`):** B-20 no abre nada; SQL parametrizado. Sin secretos en el repo ni en la historia; govulncheck limpio. Medios: toma de un servicio por nombre con el token `register` (H-29), spec sin tope de operaciones (H-30), el SSRF va más lejos de lo que decía H-13 (rutas arbitrarias con query, `invalid path` que filtra, DNS rebinding), una query en `upstream_url` llega a la auditoría contra RNF-07 (H-12). Bajos: prefijos sin normalizar (H-19), `X-Forwarded-For` (H-26), strip con el prefijo del servicio (H-27). Siguen H-07 y H-09.
- **Rendimiento (`vibe:auditor-rendimiento`):** B-20 no cambia nada medible; el camino caliente sigue en 0 allocs (2 148 ns/op). Medio nuevo: un `INSERT` por operación en `insertDiscovered` con el lock del servicio tomado (en H-30). Siguen H-11 (`BufferPool`), H-09 (timeouts), H-06 y H-23 (`url.Parse` y allocs por request, RNF-01 sin `Normalize`). Bajos: índice redundante y sort que asigna (H-26); pool de pgx por defecto y consultas de admin sin tope propio, para medir con T-22/T-60.
- **Ponytail (`/ponytail-review` de `49d31df`):** "Ship". `discover` tiene un solo llamador y se adaptó; el diff saca más de lo que agrega en `register.go`. No sobra código. Detalles: calcular `withPrefix` una vez para el `Exec` y el error, y renombrar `DiscoveredRoute.PathPattern` (H-26).

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-02 | Medio | Enteros fuera de `int4` y `\x00` en strings → 500 en vez de 400; `retry_count` y `timeout_ms` sin tope (novena H-02) | `routes.go:59-80`, `register.go:65-72` | Tope `math.MaxInt32` y rechazo de control → 400 |
| H-03 | Medio | `POST /gateway/routes` descarta sin aviso `host`, `canary_match`, `ip_*`, `cache_enabled`: un `ip_allow` da 201 y la ruta queda abierta (novena H-03) | `httpx/json.go:20`, `routes.go:37-49` | 400 `field "<campo>" is not supported yet` hasta T-49 |
| H-04 | Medio | Huecos de test (el código cumple): **B-20** — el test re-registra con el mismo spec, así que un re-register que no descubra nada queda en verde (mutación en verde, §3; el revisor de tests la marcó Alto), un `public_prefix` nuevo en el body no tiene test (mutación "usar el guardado" en verde), no hay discovery sin prefijo de punta a punta ni el caso con otros servicios (el 409 de la décima); S-35 sin test en las 4 escrituras (mutación en `DeleteRoute` en verde, §3; el revisor de tests la marcó Alto); `DeleteRoute` sin lock del servicio en verde; sin test del 409 de `DELETE` por HTTP ni de borrar la última ruta de un servicio; y los de la novena: roles sobre `/gateway/routes`, copia de campos en PATCH, contenido de la auditoría, métodos no alfabéticos, recreación de CA-18.6, `Sleep` en `TestCA_25_2` | §3; `register_integration_test.go:245-266`, `admin_test.go:395-411`, `reloader_test.go:153` | Una tarea de tests: re-register sin prefijo con una ruta borrada y una operación nueva en el spec (cubre CA-18.6), re-register con prefijo nuevo, discovery sin prefijo, un segundo servicio presente; S-35 con `FOR UPDATE` de `config_state` desde otra sesión y espera en `pg_stat_activity`; fila `delete conflict` en `TestCA_18_RouteWriteErrors`; caso unitario "lado corto sin la profunda"; el resto como en la novena |
| H-05 | Medio | Las escrituras de admin (ahora también `DELETE` con chequeo) reciben `r.Context()`: si el cliente corta durante el `COMMIT`, el cambio puede quedar guardado con 500 y sin recargar | `admin/routes.go:23,49,61`, `admin/register.go:16` | `context.WithoutCancel` con tope |
| H-06 | Medio | El chequeo RN-27 recorre todo el catálogo con el lock global de `config_state`, ahora también en cada `DELETE`; un borrado masivo son N chequeos + N recargas, y `Reload` carga todo antes de comparar la versión | `conflict.go:56-87`, `routes.go:281-286`, `reloader.go:28-40` | Comparar solo lo que cambia; leer `config_state.version` antes de cargar; medir en T-60 |
| H-07 | Medio | Sin Auth, las rutas `jwt`/`apikey` se sirven sin token y el `X-User-*` del cliente llega al upstream | `gateway/server.go:19` | Condición de entrega hasta T-25/T-26 |
| H-08 | Medio | Túnel websocket si el upstream responde 101 sin handshake | `proxy.go:40-46` | T-43 |
| H-09 | Medio | Sin timeouts de servidor, sin `ResponseHeaderTimeout` y sin tope de body | `proxy.go:17-23`, `app.go:103` | T-38/T-47; condición de entrega |
| H-10 | Medio | El e2e no corre en CI, CA-33.1 necesita internet y usa puertos fijos | `test/e2e/smoke_test.go:23` | Job de CI, skip sin internet, puertos por variable |
| H-11 | Medio | `ReverseProxy` sin `BufferPool` | `proxy.go:28` | `sync.Pool`, medir con `-benchmem` |
| H-12 | Medio | `upstream_url` acepta query y fragmento: un `?api_key=` queda en `services`, `routes`, `audit_log.after` y en el `GET /gateway/routes` que lee el token readonly. El código rechaza userinfo citando RNF-07 ("query string y credenciales fuera de … auditoría") pero no la query | `register.go:55-58`, `:97`; `route.go:68`; auditor | Rechazar `RawQuery`, `Fragment`, `Opaque` (una condición). Si RNF-07 se lee como aplicable a `upstream_url`, es **Alto** (§6) |
| H-13 | Medio | SSRF de `register`: sigue redirects, el 502 lleva el error de red y `invalid path %q` devuelve claves de la respuesta interna; con query (H-12) el GET va a cualquier ruta interna; el proxy resuelve el host en cada request (DNS rebinding hacia loopback o metadata) | `discovery.go:41-56`, `:73`; auditor | `CheckRedirect` + motivo genérico; `net.Dialer.Control` compartido que rechace loopback, link-local y el 9090 (junto con H-26) |
| H-14 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` | Séptima H-15 | T-21 |
| H-15 | Bajo | En PATCH, `null` fija el campo sin cambiarlo; `allowed_methods: null` abre todos los métodos | `routes.go:215-228` | Fijar solo claves no `null` |
| H-16 | Bajo | `routes.updated_at` nunca se actualiza | `00001_init.sql:37` | `updated_at = now()` en `updateRoute` |
| H-17 | Bajo | `{"weight":"x"}` da 400 sin nombrar el campo (CA-18.2) | `routes.go:215-221` | Campo de `*json.UnmarshalTypeError` |
| H-18 | Bajo | Bordes de RN-27 a decidir: la excepción canary ignora métodos; un canary anidado no se arma con rutas manuales; un `register` con prefijo anidado y sin rutas se acepta; un token `register` puede bloquear las rutas futuras de otro servicio | Novena §3; `conflict.go:31-46` | `/cambio` o riesgo aceptado (junto con H-24) |
| H-19 | Bajo | `path_pattern`, `public_prefix` y claves de `paths` solo exigen `/` inicial | `routes.go:63`, `register.go:59-63` | `Normalize(p) == p` sin `?`/`#` |
| H-20 | Bajo | `filters[].args` libre en `audit_log` y en el GET | `routes.go:31-32` | Validar y redactar en T-25+ |
| H-21 | Bajo | `UpdateRoute` y `DeleteRoute` leen `service_id` y bloquean el servicio en dos consultas; `UpdateRoute` lee la ruta tres veces; `GET /gateway/routes` sin paginar | `routes.go:189-245`, `routes.go:267-271` | `SELECT r.service_id … FOR UPDATE OF s` (unas 6 líneas menos) |
| H-22 | Bajo | Tests menores: sin `TrimSpace` de `path_pattern`; `TestCA_25_3` con p99 < 1 ms y ≥ 500 recargas en reloj real (frágil con `-race` o CI cargada); los tests de B-19 y B-20 usan el `spec` compartido y el de B-20 no filtra por servicio; `pairs` aplica `withPrefix` dentro del helper (falta un test de tabla de `withPrefix`); `TestCA_27_5` se rompe con variables del shell | Revisor de tests | Junto a H-04 |
| H-23 | Bajo | Siguen de la octava: `/readyz` antes del listener, SIGTERM al arrancar, RNF-01 sin peor caso ni 404 (el benchmark mide el índice 899 de 1 000), `shortcut:` vs `ponytail:`, `db.NewPool` sin uso, allocs y `url.Parse` por request, compose sin digest, `json_agg` sin `ORDER BY`, `Upgrade` no ASCII → 502, túneles en el apagado | Octava §5; `table_bench_test.go:22` | Como estaban propuestos |
| H-24 | Medio | RN-27 + B-19: en un canary con el mismo spec, ningún orden de borrado de rutas profundas funciona; la única salida es borrar primero la ruta corta de un lado (el 100 % del prefijo pasa al otro) y recrearla después. Lo mismo pasa con un servicio intruso de `register`, y el chequeo da 409 por anidados previos aunque el `DELETE` no los toque | Manual §3; `conflict.go:31-46`, `routes.go:284`; revisor (Medio) y auditor (Bajo) | `/cambio`: que una escritura falle solo por anidados que crea; mientras tanto, documentar el orden en el README o el 409 |
| H-25 | Bajo | `03-arquitectura.md` no se actualizó con B-19: la tabla dice que el `DELETE` solo da 404 y §RN-27 nombra "alta y edición" | `03-arquitectura.md:262`, `:340` | Corrección de detalle con entrada en el historial |
| H-26 | Bajo | Varios: errores del `SELECT service_id`/lock salen como `catalog: delete route`; el error de `insertDiscovered` muestra el path sin prefijo y `DiscoveredRoute.PathPattern` ahora guarda el path del spec (nombre engañoso para T-20/T-21); `routes_service_id_idx` repite el prefijo del índice único; el sort de `discover` concatena strings por comparación; `X-Forwarded-For` reenvía la cadena de un cliente no confiable (CA-04.5 lo pide, documentar que se lee la de la derecha); `upstream_url` acepta loopback y el 9090 (explotable cuando T-21 mueva upstreams); `examples/echo` devuelve `Authorization` y `Cookie` | `routes.go:278`, `register.go:56`, `:191`, `discovery.go:26`, `:82`, `00001_init.sql:41`, `proxy.go:86-90`, `examples/echo/main.go` | `lock route: %w`; `p := withPrefix(…)` una vez y renombrar a `Path`; borrar el índice si `EXPLAIN` lo confirma; `cmp.Or`; rechazar loopback antes de T-21; filtrar esos headers en echo |
| H-27 | Medio | Un re-`register` con otro `public_prefix` crea las rutas bajo el nuevo pero deja las `openapi` viejas; el gateway quita el prefijo del servicio (el nuevo), así que las viejas llegan al upstream con el path completo (CA-04.4 roto para ellas). Viene del atajo de T-13 (`shortcut:` de `insertDiscovered`), no de B-20; CA-17.10 es de T-21 | Manual §3 (`/zz/orders` llega como `/zz/orders`); `register.go:184`, `route.go:67`, `proxy.go:37`; revisor, auditor | Hasta T-21: 409 `public_prefix change requires T-21` si cambia un prefijo guardado, o adelantar CA-17.10. Junto con H-14 |
| H-28 | Bajo | `public_prefix: "/"` se guarda como `''` (CA-16.4 quita la `/` final) y borra el prefijo guardado; un servicio solo queda con una ruta `/` que atrapa todo. Sin prefijo hay dos representaciones (`NULL` y `''`) | Manual §3 (409 por RN-27 con otros servicios); `register.go:59-63`, `:84-89` | Rechazar `"/"` en `validate` o `NULLIF($4, '')`; anotar el supuesto |
| H-29 | Medio | El token `register` es uno solo, y con él se puede re-registrar cualquier nombre con otro `upstream_url` y paths literales más largos que ganan la búsqueda (RN-27 no compara dentro de un servicio), o reactivar un servicio desactivado a mano. Riesgo aceptado en `03-arquitectura.md` ("`register` es de confianza"), pero cae con un solo servicio comprometido | `register.go:86-97`; `03-arquitectura.md:340-341`; auditor | `/cambio`: token por servicio, o que `register` no cambie `upstream_url` de un servicio existente sin `admin` |
| H-30 | Medio | Sin tope de operaciones por spec: un `openapi.json` de hasta `MAX_BODY_BYTES` (10 MB) puede traer cientos de miles de operaciones, que se insertan de a una (un `INSERT` con subselect por operación) con el lock del servicio, se comparan contra todo el catálogo y se recorren de forma lineal en cada request | `discovery.go:70-81`, `register.go:185-193`, `table.go:31-37`; auditor y rendimiento | Tope de operaciones (p. ej. 1 000) → 502 `too many operations`; un solo `INSERT … SELECT … unnest($2, $3)` |

### 5.1 Hallazgos de la décima verificación
| Anterior | Estado |
|---|---|
| H-01 | Cerrado por B-20 (`TestCA_16_5_…WithoutPrefix…` y manual §3); el hueco de test va a H-04 |
| H-02 a H-26 | Siguen con el mismo número; amplían H-04, H-12, H-13, H-22 y H-26 |
| Nuevos | H-27 a H-30 |

## 6. Conclusión
**APTO con condiciones.** Sin ❌ y sin hallazgos Críticos ni Altos abiertos. B-20 cerró el H-01 de la décima: un re-register sin `public_prefix` descubre bajo el prefijo guardado, comprobado con test, contra el compose y con un canary y otro servicio presentes.

**Decidilo vos:** hay dos puntos que, según cómo se lean, pasan a Alto y vuelven NO APTO:
1. **H-04 (B-20):** el revisor de tests marcó Alto que un re-register que no descubra nada pase los tests. Lo bajé a Medio porque el código descubre bien (§3), con el mismo criterio que S-35 en la décima.
2. **H-12 / RNF-07:** si RNF-07 ("query string … fuera de … auditoría") alcanza a `upstream_url`, que una `?api_key=` llegue a `audit_log` y al GET de rutas es un incumplimiento de RNF-07, o sea Alto. Se arregla con una condición en `validate`.

Condiciones de entrega:
- No se expone a internet hasta T-25 (Auth) y T-38/T-47 (timeouts) (H-07, H-09).
- No se cambia el `public_prefix` de un servicio registrado hasta T-21 (H-27), porque las rutas viejas pierden el strip.

H-24, H-18 y H-29 piden una decisión de spec (`/cambio`). H-25 es una corrección de detalle del documento.
