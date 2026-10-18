# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-18
> Alcance: todo lo implementado: Fase 0, Fase 1 (T-06 a T-14, T-72, T-74, B-10 a B-18) y de la Fase 2 T-16, T-17 y T-73 (HU-01, HU-04, HU-16 con CA-16.9, HU-17 parcial, HU-18, CA-23.1, HU-24, HU-25 parcial, CA-26.1/26.3/26.4, HU-27, CA-28.4, HU-32 parcial, HU-33, RN-25, RN-27, RNF-01, RNF-07, RNF-10) · Spec v1.4 · Última tarea incluida: T-74 (+ B-09)

Novena verificación. Rango nuevo desde la octava (`b925c10`): T-74 y B-09, que son solo tests. T-16, T-17 y T-73 (commits `4f6daf0`, `2ac73fd`, `2b8bfb6`) quedaron fuera de la octava y se verifican acá por primera vez. La octava (APTO con condiciones) quedó en git.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 109 tests de primer nivel pasan / 0 fallan (210 con subtests) |
| Integración | `go test -race -count=1 -tags integration ./...` | 147 pasan / 0 fallan (248 con subtests) |
| E2E | `go test -count=1 -tags e2e ./test/e2e/...` | 2 pasan / 0 fallan |
| Lint | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet -tags integration ./...` y `-tags e2e` | OK |
| Build | `make build` | OK, imagen de 4 460 032 bytes (límite 20 MB) |
| Vulnerabilidades | `govulncheck@v1.9.0 ./...` | Ninguna |
| Benchmark RNF-01 | `go test -bench Lookup -benchmem ./internal/routing` | 2 092 ns/op, 0 allocs con 1 000 rutas |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 a 01.7 | `TestCA_01_*` (`routing`, `gateway`) | ✅ | |
| CA-01.8, RN-25 | `TestCA_01_8_…`, `TestRouteMatchErrors`, `TestRN_25_…` | ✅ | Sub-delims crudos con test desde T-74 |
| CA-04.1 a 04.4, 04.6, 04.7 | `TestCA_04_*` | ✅ | |
| CA-04.5 | `TestCA_04_5_*` | ✅ | XFF múltiple y `Forwarded` con test desde T-74 |
| CA-16.1 a 16.8 | `TestCA_16_*`, `TestCA_25_2_ReloadSurvivesClientCancel` | ✅ | |
| CA-16.9 | `TestCA_16_9_*`, `TestRN_27_*`, `TestRegisterErrors` (admin, 409) | ✅ | Un `public_prefix` sin rutas no se compara (H-18) |
| RN-27 | `TestRN_27_*`, sonda de integración §3 | ❌ | Un `DELETE` deja prefijos anidados prohibidos y bloquea las escrituras de los dos servicios (H-01) |
| CA-17.1, 17.4, 17.5 | `TestCA_17_*` | ✅ | El test del timeout de 10 s mira el campo, no el cliente usado (H-22) |
| CA-18.1 | `TestCA_18_1_*`, `TestCA_18_1_6_7_CreateListDelete`, manual §3 | ⚠️ | `host`, `canary_match`, `ip_allow`, `ip_deny`, `cache_enabled` son de T-49 y siguientes, y hoy se descartan sin aviso (H-03) |
| CA-18.2 | `TestCA_18_2_*`, manual §3 | ⚠️ | Host/CIDR/`canary_match` de T-49+; enteros fuera de `int4` → 500 (H-02); el 400 no nombra el campo ante un error de tipo (H-17) |
| CA-18.3 | `TestCA_18_3_*`, manual §3 | ✅ | |
| CA-18.4 | `TestCA_18_4_*`, manual §3 | ✅ | El código conserva los campos no enviados, pero ningún test lo detecta (H-04) |
| CA-18.5 | `TestCA_18_5_*`, `TestCA_18_4_5_Patch`, manual §3 | ✅ | |
| CA-18.6 | `TestCA_18_6_*`, manual §3 | ⚠️ | "Se recrea en el próximo registro" sin test (H-04); T-21 reescribe esa parte |
| CA-18.7 | `TestCA_18_7_EmptyListIsAnArray`, `TestCA_18_1_6_7_…` | ✅ | |
| CA-18.8 | `TestCA_18_8_*`, manual §3 | ✅ | |
| CA-18.9 | `TestCA_18_9_*`, `TestCA_18_RouteWriteErrors` | ⚠️ | El aviso a otras instancias y el reintento de respaldo son de T-22 |
| CA-18.10 | `TestCA_18_10_*`, manual §3 | ✅ | Los casos que nombra el CA dan 409; el `DELETE` queda afuera (H-01) |
| CA-23.1 | `TestCA_16_8_And_23_1_…`, `TestCA_23_1_*`, `routes_integration_test.go` | ✅ | Contenido de `before`/`after`/`request_id` de las rutas sin comprobar (H-04) |
| CA-24.1 a 24.7 | `TestCA_24_*`, manual §3 | ✅ | El token `register` sobre `/gateway/routes` da 403 (manual), sin test (H-04) |
| CA-25.1 | `TestCA_25_1_*` | ✅ | Orden con `LOCK TABLE` desde T-74 |
| CA-25.2 | `TestCA_25_2_*` | ✅ | El test de recargas serializadas depende de un `Sleep` real (H-04) |
| CA-25.3 | `TestCA_25_3_ConcurrentReadersSeeWholeVersions` | ✅ | |
| CA-25.6 | `TestCA_01_6_And_25_6_…` | ⚠️ | La métrica `gateway_config_version` es de T-33 |
| CA-26.1 | `TestCA_26_1_*`, manual §3 | ⚠️ | Migración y fallo de tabla con test desde T-74; Redis y poller son de T-29/T-41 |
| CA-26.3, 26.4 | `TestCA_26_3_*`, `TestCA_26_4_*` | ✅ | |
| CA-27.1 a 27.9 | `config_test.go`, `TestCA_26_1_InvalidConfigExitsNamingVariable` | ✅ | B-09 cerró los huecos de mutación |
| CA-28.4 | `TestCA_28_4_*`, manual §3 | ✅ | |
| CA-32.1, 32.2 | `TestCA_32_*` | ✅ | |
| CA-32.3 | `TestCA_32_2_And_32_3_Readyz` | ⚠️ | El corte a 1 s tiene test desde T-74; `shutting down` es de T-47 |
| CA-33.1 | `make build`, `TestCA_33_1_…` | ✅ | Necesita internet (H-10) |
| CA-33.2 | `TestCA_33_2_…`, manual §3 | ⚠️ | Prometheus es de T-48 |
| CA-33.3 | Revisión de `README.md` y `compose.yaml` | ✅ | |
| RNF-01 | `TestRNF_01_LookupP99`, `BenchmarkLookup1000`, depguard | ✅ | Peor caso (404) sin medir (H-23) |
| RNF-07 | `TestConfig_*` | ✅ | |
| RNF-10 | `TestRNF_10_UpstreamPool` | ✅ | El proxy usa el pool, con test desde T-74 |

**Resumen:** 27 ✅ · 1 ❌ · 9 ⚠️ (CA-18.2 y CA-18.6 tienen partes propias sin cubrir, en H-02, H-03 y H-04; el resto son partes asignadas a T-21, T-22, T-29/T-41, T-33, T-47, T-48 y T-49+)

## 3. Prueba manual
Compose levantado con `docker compose -p verif up -d --build --wait` y secretos generados al momento (con `ADMIN_READONLY_TOKEN`); después `down -v`.

| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `GET :8080/echo/hello`, `/echo/items/42?x=1` con `X-Request-ID: verif-9` | 200, query intacta, mismo id en respuesta y upstream | ✅ |
| `/echo/%2e%2e/admin`, `/echo/a%2Fb`, `/echo/a;b` / `GET /nope` | 400 / 404 | ✅ |
| `:9090/healthz`, `/readyz`; puertos | 200; 9090 solo en `127.0.0.1` | ✅ |
| `Upgrade: h2c` + `HTTP2-Settings` | No llegan al upstream | ✅ |
| `POST /gateway/routes` (`echo`, `/manual`, métodos `get,post`) | 201, `source=manual`, defaults, métodos `["GET","POST"]`; `GET :8080/manual/x` → 200 | ✅ |
| Mismo alta con métodos `POST,GET` / `weight: 101` / body `{` | 409 `route already exists` / 400 `invalid weight` / 400 `invalid request body` | ✅ |
| Alta con token readonly / register; `GET` con readonly | 403 / 403 / 200 | ✅ |
| `PATCH` `{"timeout_ms":1234,"allowed_methods":["get"]}` | 200 con la ruta completa; `POST :8080/manual/x` → 404 | ✅ |
| `PATCH` `{"source":…}` / `{"weight":-1}` / id `nope` / a `/echo/items/{id}` GET | 400 `field "source" is not editable` / 400 / 404 `route not found` / 409 | ✅ |
| Alta y `PATCH` que anidan con otro servicio (`/manual/deep`, `/other/deep`) | 409 `route conflicts with service "…"` | ✅ |
| `DELETE` dos veces; proxy después | 200 `{"status":"deleted"}`, 404, 404 | ✅ |
| `audit_log` | `route.create`, `route.update`, `route.delete`, `service.register` en `ok`, con actor | ✅ |
| `register` con `public_prefix=/echo/sub`, `auto_discover:false` | 409 según el texto de CA-16.9 | 201: sin rutas no hay prefijo que comparar (H-18) |
| Canary manual: `echo` y `other` con `/other`, después `/other/users` en cualquiera de los dos | Según RN-27, anidado con el profundo en los dos lados es válido | 409 en los dos órdenes: el estado intermedio siempre es conflicto (H-18) |

**Sonda de integración** (`go test -overlay`, Postgres real, sin tocar el árbol):

| Caso | Resultado | Hallazgo |
|---|---|---|
| `a` y `b` registrados con el mismo spec (`/api/v1/orders`, `/api/v1/orders/orders`); `DELETE` de las dos rutas profundas de `a` | Aceptado: queda `b` con `/api/v1/orders/orders` dentro del `/api/v1/orders` de `a` | H-01 |
| Después: `PATCH {"weight":50}` en una ruta de `b` / re-`register` de `b` | 409 `route conflicts with service "a"` en los dos | H-01 |
| `POST` con `timeout_ms = 3 000 000 000` | Error no centinela de pgx (`greater than maximum value for int4`) → 500 | H-02 |

**Mutaciones** (las del revisor de tests, corridas con `go test -overlay`; control: `weight > 1000` da rojo):

| Mutación | Resultado (unit + integración) | Hallazgo |
|---|---|---|
| `roles.go`: token `register` vale para cualquier `POST` | Verde | H-04 |
| `UpdateRoute` sin copiar `StripPrefix` / `RetryCount` / `AllowedMethods` / `Filters` | Verde (las 4) | H-04 |
| Auditoría de `route.update` con `before`/`after` invertidos; `route.delete` sin `request_id` | Verde (las 2) | H-04 |
| `validate`: métodos sin el chequeo de solo letras | Verde | H-04 |
| `CreateRoute`: chequeo RN-27 antes de `bumpVersion` (pierde S-35) | Verde | H-04 |
| `validate` sin `TrimSpace` de `path_pattern` | Verde | H-22 |

## 4. Revisión de código
- **General (`vibe:revisor`):** HU-18, CA-16.9 y RN-27 cumplen lo esencial. Marcó **Alto** que un `DELETE` rompe RN-27 y deja a los servicios sin poder escribir; lo confirmé contra Postgres (§3) y queda **Alto** (H-01). Medios: enteros fuera de `int4` → 500 (H-02, confirmado), H-17 de la octava ahora también en rutas (H-05), campos de CA-18.1 que se descartan sin aviso (H-03). Bajos: `updated_at` nunca se actualiza (H-16, confirmado con `grep`), un error de tipo no nombra el campo (H-17), `null` fija el campo y abre los métodos (H-15), la excepción canary ignora los métodos (H-18). Confirmó abiertos H-15, H-16, H-20, H-25 y H-29 de la octava.
- **Tests (`vibe:revisor-tests`):** las mutaciones de T-74 y B-09 quedan cubiertas, salvo "Reloader sin mutex", cuyo test depende de un `Sleep` real. Marcó **Alto** que el token `register` sobre `/gateway/routes` y un PATCH que pisa campos no enviados no tienen test. No pudo correr mutaciones; las corrí yo y sobreviven las 10 (§3). Las registro como **Medio** (H-04), igual que la octava con los huecos de test: el código cumple. El 403 del token `register` lo comprobé a mano y la copia de campos de `UpdateRoute` la revisé en `routes.go:207-214`. Medios nuevos: S-35 sin test de concurrencia, contenido de la auditoría, métodos no alfabéticos, recreación de CA-18.6 (en H-04). Bajos en H-22.
- **Seguridad (`vibe:auditor-seguridad`):** SQL parametrizado, roles en el servidor con comparación en tiempo constante, auditoría en la misma transacción. Marcó **Medio** el `DELETE` sin RN-27 (está en H-01, como Alto). Bajos: enteros y `\x00` → 500 (en H-02), POST que descarta campos y deja `ip_allow` abierto (en H-03), `path_pattern` flojo (H-19), `filters[].args` libre en la auditoría (H-20), un token `register` puede bloquear las rutas futuras de otro servicio (en H-18). Sin secretos en el repo ni en la historia; govulncheck limpio. Siguen H-01, H-02, H-03, H-15 y H-16 de la octava.
- **Rendimiento (`vibe:auditor-rendimiento`):** el camino caliente no cambió (2,1 µs/op, 0 allocs). Medio: el chequeo RN-27 es O(propios × ajenos) con el lock global de `config_state` tomado (35 ms con 10 000 rutas, medido en una copia); cada escritura recarga todo el catálogo sin coalescer (H-06). Bajos: consultas redundantes en `UpdateRoute`, `GET /gateway/routes` sin paginar (la spec no lo pide) (H-21). Siguen H-13, H-14, H-24, H-27, H-03 y H-29 de la octava.
- **Ponytail (`/ponytail-review` de `4f6daf0^..HEAD`):** "Fix 1 first" (el `DELETE` de H-01). Código que sobra: `UpdateRoute` lee la ruta tres veces (`service_id`, `to_jsonb … FOR UPDATE` y `routeByID`) antes de escribir. Un `SELECT … FROM routes JOIN services … FOR UPDATE OF s, r` las junta y ahorra unas 10 líneas (H-21). El resto es lo mínimo: `written` lo comparten `register` y las rutas, y `conflict.go` no tiene capas de más.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | `DeleteRoute` no corre el chequeo de RN-27. Borrar la ruta profunda de un canary deja un anidado prohibido: el subárbol pasa 100 % al otro servicio. Desde ahí, toda escritura de los dos servicios da 409, aunque sea un `PATCH` de `weight` o el re-`register` de cada deploy | `routes.go:261-281`, `conflict.go:56-87`; sonda §3; revisor (Alto) y auditor (Medio) | `/cambio` chico (CA-18.10 suma el `DELETE`) y `B-19`: lock del servicio + `checkPrefixConflicts` en `DeleteRoute`, con test de integración. Opcional: que el chequeo falle solo por pares que incluyan la ruta escrita |
| H-02 | Medio | Enteros fuera de `int4` (`timeout_ms`, `rate_limit_rpm`, `retry_count`, `cb_*`, `health_fail_threshold`) y `\x00` en strings dan 500 `internal error` con ERROR en el log, en vez de 400. `retry_count` y `timeout_ms` no tienen tope | `routes.go:59-80`, `register.go:65-72`; sonda §3 | Tope `math.MaxInt32` y rechazo de caracteres de control → 400 `invalid <campo>`. Topes de negocio (p. ej. `retry_count` ≤ 5) por `/cambio` |
| H-03 | Medio | `POST /gateway/routes` descarta sin aviso los campos de CA-18.1 que todavía no existen: un `ip_allow` responde 201 y la ruta queda abierta | `httpx/json.go:20`, `routes.go:37-49`; nota de T-16 | 400 `field "<campo>" is not supported yet` para esos 5 campos hasta T-49 (o `DisallowUnknownFields`), con test |
| H-04 | Medio | Huecos de test en HU-18/HU-24 (el código cumple): 10 mutaciones en verde (§3); S-35 sin test de concurrencia; CA-18.6 "se recrea" sin test; contenido de la auditoría de rutas sin comprobar; `TestCA_25_2_ConcurrentReloadsAreSerialized` depende de `time.Sleep(100ms)`. El revisor marcó Alto el token `register` y el PATCH que pisa campos | §3; `admin_test.go:181-204`, `routes_integration_test.go:204-220`, `reloader_test.go:141` | Una tarea de tests: matriz de roles con `POST`/`PATCH /gateway/routes`, PATCH de un campo comparando la ruta entera, auditoría campo a campo, métodos `G3T`/`GET,POST`, S-35 con `FOR UPDATE` desde otra sesión, recreación tras `DELETE`, `synctest` en el test de recargas |
| H-05 | Medio | `CreateRoute`/`UpdateRoute`/`DeleteRoute` reciben `r.Context()`: si el cliente corta durante el `COMMIT`, el cambio puede quedar guardado con 500 y sin recargar (octava H-17, ahora también en rutas) | `admin/routes.go:23,49,61`, `admin/register.go:16` | `context.WithoutCancel` con tope, como la recarga |
| H-06 | Medio | El chequeo RN-27 es O(propios × ajenos) dentro del lock global de `config_state`, y cada escritura recarga todo el catálogo, una por escritura y sin coalescer (incluye la octava H-14) | `conflict.go:31-46`; 35 ms con 10 000 rutas; `server.go:117` | En alta y edición, comparar solo el prefijo nuevo; `INSERT … unnest` en T-21; coalescer recargas si T-60 lo muestra |
| H-07 | Medio | Sin Auth en las Fases 1 y 2, las rutas `jwt`/`apikey` se sirven sin token y el `X-User-*` del cliente llega al upstream (octava H-01) | `gateway/server.go:19` | Condición de entrega (§6) hasta T-25/T-26 |
| H-08 | Medio | Túnel websocket si el upstream responde 101 sin handshake (octava H-02) | `proxy.go:40-46` | T-43 |
| H-09 | Medio | Sin timeouts de servidor, sin `ResponseHeaderTimeout` y sin tope de body (octava H-03) | `proxy.go:17-23`, `app.go:103` | T-38/T-47; condición de entrega |
| H-10 | Medio | El e2e no corre en CI, CA-33.1 necesita internet y usa los puertos fijos 8080/9090 (octava H-08) | `test/e2e/smoke_test.go:23` | Job de CI, skip sin internet, puertos por variable |
| H-11 | Medio | `ReverseProxy` sin `BufferPool` (octava H-13) | `proxy.go:28` | `sync.Pool`, medir con `-benchmem` |
| H-12 | Medio | `upstream_url` acepta query y fragmento (octava H-15) | `register.go:56` | Rechazar `RawQuery`, `Fragment`, `Opaque` |
| H-13 | Medio | SSRF de `register` más amplio que §9: sigue redirects y el 502 lleva el error de red (octava H-16) | `discovery.go:48-55` | `CheckRedirect` + motivo genérico |
| H-14 | Medio | Re-registrar con otro `upstream_url` no mueve el tráfico de las rutas `openapi` (octava H-19) | Séptima H-15 | T-21 |
| H-15 | Bajo | En PATCH, `null` agrega el campo a `pinned_fields` sin cambiarlo; `allowed_methods: null` abre la ruta a todos los métodos (documentado en T-17) | `routes.go:215-228` | Fijar solo claves no `null`; exigir `[]` explícito en listas |
| H-16 | Bajo | `routes.updated_at` nunca se actualiza | `grep updated_at`: solo `00001_init.sql:37` | `updated_at = now()` en `updateRoute` |
| H-17 | Bajo | `{"weight":"x"}` da 400 `invalid request body`; CA-18.2 pide nombrar el campo | `routes.go:215-221` | Campo de `*json.UnmarshalTypeError` |
| H-18 | Bajo | Bordes de RN-27 a decidir: la excepción canary ignora métodos (S-33); un canary anidado no se puede armar con rutas manuales (cada paso intermedio da 409); un `register` con `public_prefix` anidado y sin rutas se acepta (CA-16.9 lo nombra); un token `register` puede bloquear las rutas futuras de otro servicio (no está en §9) | §3; `conflict.go:31-46`; `03-arquitectura.md:340` | Aclarar en spec y §9 por `/cambio`, o anotar como riesgo aceptado |
| H-19 | Bajo | `path_pattern`, `public_prefix` y claves de `paths` solo exigen `/` inicial (`..`, `//`, `?`, `#` pasan) (octava H-20) | `routes.go:63`, `register.go:59-63` | Exigir `Normalize(p) == p` sin `?`/`#` |
| H-20 | Bajo | `filters[].args` es JSON libre que queda en `audit_log` y en `GET /gateway/routes`: riesgo de secretos cuando existan filtros con credenciales | `routes.go:31-32` | Validar contra el registro de filtros y redactar en T-25+ |
| H-21 | Bajo | `UpdateRoute` lee la ruta tres veces y `CreateRoute` repite con `routeByID` lo que da el `RETURNING`; `GET /gateway/routes` sin paginar (la spec no lo pide) | `routes.go:189-245` | Juntar las lecturas con `FOR UPDATE OF s, r` si se toca por otro motivo |
| H-22 | Bajo | Tests menores: sin `TrimSpace` de `path_pattern` (mutación en verde); el agrupado de `checkPrefixConflicts` depende del `ORDER BY`; `cutBrace` copia el `split_part`; el test del timeout de 10 s mira el campo; CA-25.1 unitario tarda 10 s; `TestCA_27_5_LoadReadsProcessEnv` (B-09) se rompe si el shell tiene una variable inválida | Revisor de tests; §3 | Junto a H-04; limpiar las variables conocidas con `t.Setenv(k, "")` |
| H-23 | Bajo | Siguen abiertos de la octava: C-03 residual (H-21), `/readyz` antes del listener (H-22), SIGTERM al arrancar (H-23), RNF-01 sin 404 ni "0 SQL" (H-24), `shortcut:` vs `ponytail:` (H-25), `db.NewPool` sin uso (H-26), allocs y `url.Parse` por request (H-27), compose sin digest (H-28), `json_agg` sin `ORDER BY` (H-29), `Upgrade` no ASCII → 502 con ERROR (H-30), túneles websocket en el apagado (H-32) | Octava §5 | Como estaban propuestos |

### 5.1 Hallazgos de la octava verificación
| Anterior | Estado |
|---|---|
| H-04, H-05, H-06, H-09, H-10, H-11, H-12, H-18, H-31 | Cerrados por T-74 (mutaciones de la octava en rojo); quedan restos: test de recargas con `Sleep` (H-04), timeout de 10 s (H-22), reloj de `logging.go` (T-45) |
| H-07 | Cerrado el 2026-10-18 en `04-tareas.md` |
| H-01, H-02, H-03, H-08, H-13, H-15, H-16, H-17, H-19 | Siguen: H-07, H-08, H-09, H-10, H-11, H-12, H-13, H-05, H-14 |
| H-14 | Sigue, dentro de H-06 |
| H-20 a H-30, H-32 | Siguen: H-19, H-21, H-23 |
| Fase 0: B-09 | Cerrada (6 mutaciones en rojo) |

## 6. Conclusión
**NO APTO** por un ❌ (RN-27) y un Alto (H-01): un `DELETE` de rutas deja el catálogo en un estado que RN-27 prohíbe, y desde ahí los dos servicios no pueden escribir, ni siquiera re-registrarse. Es una acción normal de administración (borrar una ruta de un canary) y se probó contra Postgres.

Para volver a APTO alcanza con H-01: `/cambio` chico (CA-18.10 incluye el `DELETE`) y `B-19` con su test. H-02 y H-03 son baratos y conviene sumarlos a la misma corrección.

El revisor de tests marcó **Alto** dos huecos que bajé a Medio (H-04), con evidencia de que el código cumple. **Decidilo vos.** Si preferís dejarlos en Alto, también bloquean.

Siguen las condiciones de la octava: no se expone a internet hasta T-25 (Auth) y T-38/T-47 (timeouts) (H-07, H-09).
