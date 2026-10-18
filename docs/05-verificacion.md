# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-18
> Alcance: todo lo implementado: Fase 0, Fase 1 (T-06 a T-14, T-72, T-74, B-10 a B-18), de la Fase 2 T-16, T-17 y T-73, y B-19 (HU-01, HU-04, HU-16 con CA-16.9, HU-17 parcial, HU-18, CA-23.1, HU-24, HU-25 parcial, CA-26.1/26.3/26.4, HU-27, CA-28.4, HU-32 parcial, HU-33, RN-25, RN-27, RNF-01, RNF-07, RNF-10) · Spec v1.4 · Última tarea incluida: B-19

Décima verificación. Lo nuevo desde la novena (`6653418`) es B-19 (`47ce913`): el `DELETE` de ruta corre el chequeo de RN-27. La novena (NO APTO por H-01) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 109 tests de primer nivel pasan / 0 fallan (210 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 148 pasan / 0 fallan (249 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 2 pasan / 0 fallan |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK, imagen de 4 460 032 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 1 989 ns/op, 0 allocs con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.7 | `TestCA_01_*` (`routing`, `gateway`) | ✅ | |
| CA-01.8, RN-25 | `TestCA_01_8_…`, `TestRouteMatchErrors`, `TestRN_25_…` | ✅ | |
| CA-04.1 a 04.7 | `TestCA_04_*` | ✅ | |
| CA-16.1 a 16.4, 16.6 a 16.8 | `TestCA_16_*`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | |
| CA-16.5 | Sonda de integración §3, manual §3 | ❌ | Un re-register sin `public_prefix` conserva el prefijo guardado pero descubre las rutas sin él (H-01) |
| CA-16.9 | `TestCA_16_9_*`, `TestRN_27_*`, `TestRegisterErrors` (admin, 409) | ✅ | Un `public_prefix` sin rutas no se compara (H-18) |
| RN-27 | `TestRN_27_*` (con `TestRN_27_DeleteThatLeavesNestedPrefixChangesNothing`), manual §3 | ✅ | B-19 cierra el `DELETE`. S-35 sin test: el chequeo antes de `bumpVersion` queda en verde (H-04). Soltar un endpoint profundo de un canary obliga a un orden de borrado (H-24) |
| CA-17.1, 17.4, 17.5 | `TestCA_17_*` | ✅ | |
| CA-18.1 | `TestCA_18_1_*`, `TestCA_18_1_6_7_CreateListDelete` | ⚠️ | `host`, `canary_match`, `ip_*`, `cache_enabled` son de T-49+ y hoy se descartan sin aviso (H-03) |
| CA-18.2 | `TestCA_18_2_*` | ⚠️ | Host/CIDR/`canary_match` de T-49+; enteros fuera de `int4` → 500 (H-02); error de tipo sin nombrar el campo (H-17) |
| CA-18.3 | `TestCA_18_3_*` | ✅ | |
| CA-18.4 | `TestCA_18_4_*` | ✅ | Copia de campos no enviados sin test (H-04) |
| CA-18.5 | `TestCA_18_5_*`, `TestCA_18_4_5_Patch` | ✅ | |
| CA-18.6 | `TestCA_18_6_*`, manual §3 | ⚠️ | "Se recrea en el próximo registro" comprobado a mano (§3), sin test (H-04); T-21 reescribe esa parte |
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
| RNF-07 | `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | |

**Resumen:** 28 ✅ · 1 ❌ · 9 ⚠️ (CA-18.1, 18.2 y 18.6 tienen partes propias sin cubrir en H-02, H-03 y H-04; el resto son partes asignadas a T-21, T-22, T-29/T-41, T-33, T-47, T-48 y T-49+)

## 3. Prueba manual
Compose con `docker compose -p verif --env-file <secretos generados> up -d --build --wait`; un `openapi.json` servido desde el host (`/` y `/orders` GET+POST); después `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `GET :8080/echo/hello` / `/echo/%2e%2e/admin` / `/nope`; `:9090/healthz`, `/readyz` | 200 / 400 / 404; 200, 200 | ✅ |
| `register` de `a` y `b` con el mismo spec y `public_prefix=/api/v1/orders` | 201 los dos; 3 rutas cada uno (`/api/v1/orders`, GET y POST de `/api/v1/orders/orders`) | ✅ |
| `DELETE` del GET profundo de `a` / después del POST profundo de `a` | 200 / 409 `route conflicts with service "b"` | ✅ |
| Después del 409: `PATCH {"weight":50}` en `b`, re-`register` de `b` | 200 / 201 (los servicios no quedan trabados) | ✅ |
| `DELETE` de `nope` / UUID inexistente / con token readonly / con token register | 404 / 404 / 403 / 403 | ✅ |
| `DELETE` del GET profundo de `b`, después del POST profundo de `b` | 200 / 409 `… service "a"` | ✅ |
| Salida: `DELETE` de `/api/v1/orders` de `a`, después de su última profunda | 200 / 200 | ✅ (hay que borrar primero la ruta corta, H-24) |
| Re-`register` de `a` | Recrea las 3 rutas borradas (CA-18.6) | ✅ |
| `DELETE` de `/echo/hello`; proxy | 200; `GET :8080/echo/hello` → 404 | ✅ |
| `audit_log` | `route.delete` en `ok` con actor y `request_id`; los 409 no dejan fila | ✅ |
| `register` de `c` con `public_prefix=/zz`, después sin `public_prefix` | 201; el segundo conserva `/zz` y sus rutas | 409 `route conflicts with service "a"` (H-01) |

**Sondas** (`go test -overlay`, Postgres real, sin tocar el árbol):

| Caso | Resultado | Hallazgo |
|---|---|---|
| Un solo servicio `orders` con `/api/v1/orders`; re-`register` sin `public_prefix` | 201 con 6 rutas: las 3 viejas más `/`, `/orders` GET y POST; `/` atrapa todo el tráfico sin ruta | H-01 |
| Mutación: en `DeleteRoute`, `checkPrefixConflicts` antes de `bumpVersion` (pierde S-35) | Verde (catalog + admin, integración) | H-04 |
| Mutación: `DeleteRoute` sin el `FOR UPDATE` del servicio | Verde | H-04 |

## 4. Revisión de código
- **General (`vibe:revisor`):** B-19 correcto: orden de locks servicio → ruta → `config_state`, chequeo después de `bumpVersion`, rollback completo, 404 ante id inválido o borrado en paralelo. Medio nuevo, fuera de B-19: un re-register sin `public_prefix` descubre las rutas sin prefijo. Lo confirmé (§3) y lo subo a **Alto** (H-01): es un `register` normal de deploy y deja una ruta `/` que se lleva el tráfico sin ruta, o traba cada deploy con 409. Medio: con RN-27 y B-19, un canary con el mismo spec no puede soltar un endpoint profundo en ningún orden de borrado de profundas (H-24; comprobé la salida borrando la corta). Bajos: `03-arquitectura.md` no dice que el `DELETE` da 409 (H-25), el chequeo falla por anidados previos (en H-24), mensaje `delete route` para errores de lock (H-26), huecos de test (en H-04). Siguen H-02, H-03, H-05 (ahora también en `DeleteRoute`), H-13, H-15, H-16 y H-19.
- **Tests (`vibe:revisor-tests`):** el test de B-19 mata quitar el chequeo, moverlo antes del `DELETE`, pasarle otro id y cambiar el texto. Marcó **Alto** que S-35 no tiene test en ninguna de las 4 escrituras: corrí la mutación en `DeleteRoute` y sobrevive (§3). La registro como **Medio** en H-04, como en la novena: el código respeta el orden, lo revisaron también el revisor general y el de seguridad. Medios: sin test del 409 de `DELETE` por HTTP (lo comprobé a mano), `TestCA_25_3` con umbrales de reloj real, `TestCA_25_2` con `Sleep`. Bajos: sin lock del servicio en verde (confirmado), falta el caso unitario "el lado corto perdió la profunda", el test usa el `spec` de otro archivo y no comprueba que después se pueda escribir.
- **Seguridad (`vibe:auditor-seguridad`):** B-19 no abre nada; SQL parametrizado, `{id}` validado como UUID. Sin secretos en el repo ni en la historia; govulncheck limpio. Siguen H-07 y H-09 (condiciones de exposición) y el SSRF de `register` (H-13). Bajos nuevos: el admin no puede limpiar primero la ruta profunda de un canary intruso (en H-24); `upstream_url` acepta loopback y el 9090, explotable cuando T-21 mueva upstreams; `examples/echo` devuelve `Authorization` y `Cookie` (en H-26).
- **Rendimiento (`vibe:auditor-rendimiento`):** el camino caliente no cambió (1 989 ns/op, 0 allocs). Cada `DELETE` pasa de 3 a 6 idas a la base y recorre todo el catálogo con el lock de `config_state` tomado; un borrado masivo son N chequeos + N recargas completas, y `Reload` carga el catálogo antes de comparar la versión (amplía H-06). Bajos: dos consultas para bloquear el servicio (H-21), el benchmark no mide el peor caso (H-23). Sin riesgo de deadlock.
- **Ponytail (`/ponytail-review` de `47ce913`):** "Ship". Sobra: leer `service_id` y bloquear el servicio en dos consultas, igual que en `UpdateRoute`; `SELECT r.service_id … FOR UPDATE OF s` lo junta (unas 6 líneas entre los dos, H-21). Optimización opcional: saltear el chequeo si el servicio conserva el prefijo borrado (H-06).

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | Un re-`register` sin `public_prefix` conserva el prefijo guardado (CA-16.5) pero `discover` arma los `path_pattern` sin prefijo: si el servicio está solo, quedan las rutas viejas más `/` (atrapa todo el tráfico sin ruta) y `/orders` sin prefijo; si hay otros, cada re-register da 409 | `register.go:122-130`; sonda y manual §3; revisor (Medio) | `B-xx`: descubrir con el prefijo efectivo (el enviado o el guardado), con test de integración de re-register sin `public_prefix` |
| H-02 | Medio | Enteros fuera de `int4` y `\x00` en strings → 500 en vez de 400; `retry_count` y `timeout_ms` sin tope (novena H-02) | `routes.go:59-80`, `register.go:65-72` | Tope `math.MaxInt32` y rechazo de control → 400 |
| H-03 | Medio | `POST /gateway/routes` descarta sin aviso `host`, `canary_match`, `ip_*`, `cache_enabled`: un `ip_allow` da 201 y la ruta queda abierta (novena H-03) | `httpx/json.go:20`, `routes.go:37-49` | 400 `field "<campo>" is not supported yet` hasta T-49 |
| H-04 | Medio | Huecos de test (el código cumple): S-35 sin test en las 4 escrituras (mutación en `DeleteRoute` en verde, §3; el revisor de tests la marcó Alto); `DeleteRoute` sin lock del servicio en verde; sin test del 409 de `DELETE` por HTTP ni de borrar la última ruta de un servicio; y los de la novena: roles sobre `/gateway/routes`, copia de campos en PATCH, contenido de la auditoría, métodos no alfabéticos, recreación de CA-18.6, `Sleep` en `TestCA_25_2` | §3; `admin_test.go:395-411`, `reloader_test.go:153` | Una tarea de tests: S-35 con `FOR UPDATE` de `config_state` desde otra sesión y espera en `pg_stat_activity`; fila `delete conflict` en `TestCA_18_RouteWriteErrors`; caso unitario "lado corto sin la profunda"; el resto como en la novena |
| H-05 | Medio | Las escrituras de admin (ahora también `DELETE` con chequeo) reciben `r.Context()`: si el cliente corta durante el `COMMIT`, el cambio puede quedar guardado con 500 y sin recargar | `admin/routes.go:23,49,61`, `admin/register.go:16` | `context.WithoutCancel` con tope |
| H-06 | Medio | El chequeo RN-27 recorre todo el catálogo con el lock global de `config_state`, ahora también en cada `DELETE`; un borrado masivo son N chequeos + N recargas, y `Reload` carga todo antes de comparar la versión | `conflict.go:56-87`, `routes.go:281-286`, `reloader.go:28-40` | Comparar solo lo que cambia; leer `config_state.version` antes de cargar; medir en T-60 |
| H-07 | Medio | Sin Auth, las rutas `jwt`/`apikey` se sirven sin token y el `X-User-*` del cliente llega al upstream | `gateway/server.go:19` | Condición de entrega hasta T-25/T-26 |
| H-08 | Medio | Túnel websocket si el upstream responde 101 sin handshake | `proxy.go:40-46` | T-43 |
| H-09 | Medio | Sin timeouts de servidor, sin `ResponseHeaderTimeout` y sin tope de body | `proxy.go:17-23`, `app.go:103` | T-38/T-47; condición de entrega |
| H-10 | Medio | El e2e no corre en CI, CA-33.1 necesita internet y usa puertos fijos | `test/e2e/smoke_test.go:23` | Job de CI, skip sin internet, puertos por variable |
| H-11 | Medio | `ReverseProxy` sin `BufferPool` | `proxy.go:28` | `sync.Pool`, medir con `-benchmem` |
| H-12 | Medio | `upstream_url` acepta query y fragmento | `register.go:56` | Rechazar `RawQuery`, `Fragment`, `Opaque` |
| H-13 | Medio | SSRF de `register`: sigue redirects y el 502 lleva el error de red | `discovery.go:46-55` | `CheckRedirect` + motivo genérico |
| H-14 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` | Séptima H-15 | T-21 |
| H-15 | Bajo | En PATCH, `null` fija el campo sin cambiarlo; `allowed_methods: null` abre todos los métodos | `routes.go:215-228` | Fijar solo claves no `null` |
| H-16 | Bajo | `routes.updated_at` nunca se actualiza | `00001_init.sql:37` | `updated_at = now()` en `updateRoute` |
| H-17 | Bajo | `{"weight":"x"}` da 400 sin nombrar el campo (CA-18.2) | `routes.go:215-221` | Campo de `*json.UnmarshalTypeError` |
| H-18 | Bajo | Bordes de RN-27 a decidir: la excepción canary ignora métodos; un canary anidado no se arma con rutas manuales; un `register` con prefijo anidado y sin rutas se acepta; un token `register` puede bloquear las rutas futuras de otro servicio | Novena §3; `conflict.go:31-46` | `/cambio` o riesgo aceptado (junto con H-24) |
| H-19 | Bajo | `path_pattern`, `public_prefix` y claves de `paths` solo exigen `/` inicial | `routes.go:63`, `register.go:59-63` | `Normalize(p) == p` sin `?`/`#` |
| H-20 | Bajo | `filters[].args` libre en `audit_log` y en el GET | `routes.go:31-32` | Validar y redactar en T-25+ |
| H-21 | Bajo | `UpdateRoute` y `DeleteRoute` leen `service_id` y bloquean el servicio en dos consultas; `UpdateRoute` lee la ruta tres veces; `GET /gateway/routes` sin paginar | `routes.go:189-245`, `routes.go:267-271` | `SELECT r.service_id … FOR UPDATE OF s` (unas 6 líneas menos) |
| H-22 | Bajo | Tests menores: sin `TrimSpace` de `path_pattern`; `TestCA_25_3` con p99 < 1 ms y ≥ 500 recargas en reloj real (frágil con `-race` o CI cargada); el test de B-19 usa el `spec` de otro archivo; `TestCA_27_5` se rompe con variables del shell | Revisor de tests | Junto a H-04 |
| H-23 | Bajo | Siguen de la octava: `/readyz` antes del listener, SIGTERM al arrancar, RNF-01 sin peor caso ni 404 (el benchmark mide el índice 899 de 1 000), `shortcut:` vs `ponytail:`, `db.NewPool` sin uso, allocs y `url.Parse` por request, compose sin digest, `json_agg` sin `ORDER BY`, `Upgrade` no ASCII → 502, túneles en el apagado | Octava §5; `table_bench_test.go:22` | Como estaban propuestos |
| H-24 | Medio | RN-27 + B-19: en un canary con el mismo spec, ningún orden de borrado de rutas profundas funciona; la única salida es borrar primero la ruta corta de un lado (el 100 % del prefijo pasa al otro) y recrearla después. Lo mismo pasa con un servicio intruso de `register`, y el chequeo da 409 por anidados previos aunque el `DELETE` no los toque | Manual §3; `conflict.go:31-46`, `routes.go:284`; revisor (Medio) y auditor (Bajo) | `/cambio`: que una escritura falle solo por anidados que crea; mientras tanto, documentar el orden en el README o el 409 |
| H-25 | Bajo | `03-arquitectura.md` no se actualizó con B-19: la tabla dice que el `DELETE` solo da 404 y §RN-27 nombra "alta y edición" | `03-arquitectura.md:262`, `:340` | Corrección de detalle con entrada en el historial |
| H-26 | Bajo | Varios: errores del `SELECT service_id`/lock salen como `catalog: delete route`; `upstream_url` acepta loopback y el 9090 (explotable cuando T-21 mueva upstreams); `examples/echo` devuelve `Authorization` y `Cookie` | `routes.go:278`, `register.go:56`, `examples/echo/main.go` | `lock route: %w`; rechazar loopback antes de T-21; filtrar esos headers en echo |

### 5.1 Hallazgos de la novena verificación
| Anterior | Estado |
|---|---|
| H-01 | Cerrado por B-19 (manual §3 y `TestRN_27_DeleteThat…`); queda la consecuencia de diseño H-24 |
| H-02 a H-23 | Siguen con el mismo número; H-04, H-05, H-06 y H-21 amplían su alcance a `DeleteRoute` |

## 6. Conclusión
**NO APTO** por un ❌ (CA-16.5) y un Alto (H-01): un `register` que no manda `public_prefix` es normal en un deploy (CA-16.5 dice que se conservan los campos no enviados), y hoy crea una ruta `/` que se lleva el tráfico sin ruta o traba el deploy con 409. Se reprodujo contra Postgres y contra el compose.

B-19 cerró el H-01 de la novena: el `DELETE` que dejaría un anidado prohibido da 409 y no deja trabado a ningún servicio.

Para volver a APTO alcanza con H-01: un `B-xx` con su test. H-25 es una corrección de detalle del documento. H-24 y H-18 piden una decisión de spec (`/cambio`).

El revisor de tests marcó **Alto** que S-35 no tiene test; lo bajé a Medio (H-04) porque el código respeta el orden y lo confirmaron dos revisores. **Decidilo vos.** Si lo dejás en Alto, también bloquea.

Siguen las condiciones de la octava: no se expone a internet hasta T-25 (Auth) y T-38/T-47 (timeouts) (H-07, H-09).
