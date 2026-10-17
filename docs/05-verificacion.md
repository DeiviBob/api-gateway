# Verificación — API Gateway

> Resultado: APTO | Fecha: 2026-10-17
> Alcance: Fase 0 (HU-27, CA-33.1 parcial, RNF-05, RNF-07 en config, RNF-09, RNF-11) · Spec v1.2 · Última tarea incluida: T-70 (con B-06 y B-07)

Cuarta verificación de la Fase 0, después de T-70, B-06 y B-07. Las anteriores están en git (`60b2431`, `7c5bcf6`, `3b2bc5a`); el estado de sus hallazgos se resume en §5.1.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 96 pasan / 0 fallan (32 tests de primer nivel + subtests) |
| Integración | `go test -race -tags integration ./...` | Verde (todavía no hay tests de integración) |
| Lint y formato | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet ./...` (+ compilación, go1.27.2) | Sin hallazgos |
| Build | `make build` | Exit 0; 2 592 768 bytes con `docker save` (< 20 MB); usuario `65532:65532` |
| T-70 | `size=$(sh -c 'exit 1' \| wc -c); test $size -gt 0` | Falla con `docker save produced no output` ✅ |
| Workflow | `actionlint` | Válido (nunca corrió en GitHub: no hay remoto) |
| Dependencias | `govulncheck@v1.9.0 ./...` | Sin vulnerabilidades |
| Secretos en git | `git log --all -p` (26 commits) | Ninguno (solo fixtures de test y `changeme`) |
| Mutaciones | 7 mutaciones en una copia fuera del repo | 4 detectadas (sin `sslpassword`, sin `GoString`, `RedisPass` vacío, `hostPort`); 3 sobreviven (H-02, H-04, H-05) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-27.1 | `TestCA_27_1_MissingRequired`, `_ReportsEveryMissingVariable` | ⚠️ | Validador ✅. "No arranca" queda para T-14: `main` no llama a `config.Load` (`docker run` sin variables → exit 0) |
| CA-27.2 | `TestCA_27_2_*` (4 tests) | ⚠️ | Validador ✅ salvo huecos de test (H-05). Arranque en T-14 |
| CA-27.3 | `TestCA_27_3_*` (7 tests) | ⚠️ | Validador ✅. Arranque en T-14 |
| CA-27.4 | `TestCA_27_4_*` (3 tests) | ✅ | |
| CA-27.5 | `TestCA_27_5_*` (6 tests) | ✅ | Con lookup inyectado; el `Load` público no tiene test (H-05) |
| CA-27.6 | `TestCA_27_6_Defaults`, `_CORSWildcard` | ✅ | Solo defaults; los valores no-default no se comparan campo a campo (H-04) |
| CA-27.7 | `TestCA_27_7_EnvExampleListsEveryVariable` | ✅ | |
| CA-27.8 | `TestCA_27_8_JWKSRequiresHTTPS` | ⚠️ | Validador ✅. Arranque en T-14 |
| CA-27.9 | `TestCA_27_9_*` (2 tests) | ⚠️ | Validador ✅; acepta `JWT_ISSUER=" "` (H-13) y cruzar issuer/audience no rompe ningún test (H-04). Arranque en T-14 |
| CA-33.1 | `make build` | ⚠️ | Tamaño, usuario, certificados y binario ✅. La llamada HTTPS a un upstream queda para T-14 |
| RNF-05 | `make build`, job `image` | ✅ | Con T-70 ya no pasa si `docker save` no produce salida; una salida truncada sí pasa (H-10) |
| RNF-07 (config) | `TestConfig_DoesNotLeakSecrets` (`%v`, `%+v`, `%#v`, `%s`, slog) + sondas | ✅ | Nada imprime `Config` todavía; la redacción tiene huecos latentes (H-01 a H-03, H-06) |
| RNF-09 | `go test -race` | ✅ | Solo en local; el CI no corrió |
| RNF-11 | Nombres `TestCA_27_*` | ✅ | Los tests de `main` siguen sin id de CA (H-14) |

**Resumen:** 8 ✅ · 0 ❌ · 6 ⚠️ (todos esperan el arranque de T-14)

## 3. Prueba manual
| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `docker run --rm api-gateway -healthcheck` | Sale ≠ 0 sin servidor | `connection refused` a `[::1]:9090`, exit 1 ✅ |
| `docker run --rm api-gateway` sin variables | — (sin arranque hasta T-14) | Exit 0 sin hacer nada ⚠️ |
| `fmt.Sprintf("%#v", cfg)` (B-06) | Sin secretos | Redactado ✅ |
| `redacted()` con `?sslpassword=LEAK` (B-07) | Oculto | `postgres://u:xxxxx@h/db` ✅ |
| `%#v` de un `Config` en un campo no exportado | Sin secretos | `AdminToken:"LEAK5"` en claro ❌ (H-01) |
| `fmt.Sprintf("%d", cfg)` y `%t` | Sin secretos | `%!d(string=LEAK5)` ❌ (H-01) |
| `redacted()` con `gateway:LEAK@postgres:5432/gateway`, `postgres://u:12/LEAK@h/db`, `postgres:/u:LEAK@h/db`, `?sslinline=true&sslkey=LEAK` | Contraseña / clave oculta | Las 4 en claro ❌ (H-03) |
| `REDIS_PASS` igual a `ADMIN_TOKEN` | Rechazo por tokens repetidos | Se acepta (H-12; sonda del auditor) |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos ni Altos; T-70, B-06 y B-07 cumplen su "Hecho cuando". Medios: el test de fugas ciego a `JWT_SECRET`, el DSN que todavía filtra la contraseña, `json.Marshal` y Dependabot sin `gomod`. Bajos nuevos: `%d` y otros verbos que no llaman a `String()`, `docker save` truncado, `EXPOSE 9090` en el `Dockerfile`. Siguen los bajos previos (credenciales en URLs, `.dockerignore`, validaciones sueltas).
- **Tests (`vibe:revisor-tests`):** marca como **Altos** el test de fugas ciego a `JWT_SECRET` y que ningún test compruebe que cada variable llega a su campo. Quedan como **Medio** (H-02, H-04): son huecos de test, no defectos; hoy el mapeo es correcto (revisado en `config.go:155-171`) y nada imprime `Config`. Confirmé con mutaciones que `JWTIssuer ← JWT_AUDIENCE` y quitar la redacción de `JWTSecret` sobreviven; `hostPort` → `def` y `RedisPass` vacío sí se detectan, así que esa parte del hallazgo no se confirma. Medios: DSN `key=value` sin test (confirmado), URL del healthcheck sin test. Bajos: bordes de formato, timeout del healthcheck, `downURL` con puerto reusable, caso de permisos que desaparece como root, `make build` sin test automatizado.
- **Seguridad (`vibe:auditor-seguridad`):** sin Críticos ni Altos; historial y `govulncheck` limpios. Medios: DSN con una sola barra (`postgres:/u:PASS@h/db`) que pasa `parse` y se imprime entero, credenciales en `JWT_JWKS_URL` y en el endpoint OTLP (userinfo o `?api_key=`), y `sslkey` inline. Bajos: Dependabot sin `gomod`, `REDIS_PASS` fuera del chequeo de tokens distintos, verbos `%d` y JSON, entropía de `JWT_SECRET`. No pudo comprobar 9090 en `127.0.0.1` porque todavía no hay `docker-compose.yml`.
- **Rendimiento:** no aplica (no hay endpoints).
- **Ponytail (`/ponytail-review` de `3b2bc5a..HEAD`):** sin código que sobre; las mutaciones de B-06 y B-07 se detectan. Un hallazgo: `fmt.Formatter` en lugar de `GoString` cubre todos los verbos (H-01).

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Medio | La redacción depende de cómo se imprima: `%d`/`%t` (fmt solo usa `String()` con `v s x X q`), `json.Marshal` y un `Config` en un campo no exportado imprimen los secretos | Sondas §3; `config.go:115-121`; los 4 revisores | `Format(f fmt.State, verb rune)` en lugar de `GoString`, `MarshalJSON` sobre `redacted()`, `%d` y JSON en el test; regla: no guardar `Config` en campos (cada módulo recibe sus valores) |
| H-02 | Medio | `TestConfig_DoesNotLeakSecrets` no detecta una fuga de `JWT_SECRET` (`[]byte` sale como `[115 …]` o base64) | Mutación: sin `config.go:98-100` → verde | Afirmar `string(cfg.redacted().JWTSecret) == "[REDACTED]"` |
| H-03 | Medio | El DSN redactado muestra la contraseña: sin `//` (esquema opaco), con una sola barra, contraseña con dígitos + `/`, y `sslkey` inline; `parse` acepta los cuatro | Sondas §3; `config.go:101-111`, `:155` | Mostrar solo esquema `postgres(ql)`, host y base (o lista blanca de parámetros); validar `POSTGRES_DSN` (`pgconn.ParseConfig` cuando entre pgx, T-06); test con los casos |
| H-04 | Medio | Ningún test compara los valores no-default con su campo: cruzar issuer y audience pasa todo | Mutación `JWTIssuer: r.get("JWT_AUDIENCE")` → verde | `TestCA_27_6_NonDefaultValuesReachConfig` que compare el `Config` completo |
| H-05 | Medio | Otras mutaciones y casos sin test: rama `key=value` del DSN, límite inferior del ratio, OTLP por `http`, `Load` sin `os.LookupEnv` | Mutación `key=value` → verde (esta corrida); resto en la verificación anterior | Casos en el test de fugas, `InvalidFormat`/`ValidBoundsAccepted` y `TestCA_27_5_LoadReadsProcessEnv` con `t.Setenv` |
| H-06 | Medio | `String()` imprime credenciales de `JWT_JWKS_URL` y del endpoint OTLP (userinfo o query). Sube de Bajo a Medio: el auditor señala que un colector OTLP con auth básica es habitual | Sonda del auditor (`LEAK5`, `LEAK6`); `config.go:312` | Rechazar `u.User != nil` en `parseWebURL` y ocultar `RawQuery` en `redacted()`; auth OTLP por `OTEL_EXPORTER_OTLP_HEADERS` |
| H-07 | Medio | Las dependencias de Go no se vigilan: Dependabot sin `gomod`, `govulncheck` solo en push/PR | `.github/dependabot.yml`; 3 revisores | `package-ecosystem: gomod` y `schedule: cron` semanal |
| H-08 | Bajo | `Dockerfile` expone `9090`: con `docker run -P` se publica el puerto de administración (RNF-07, arquitectura §9) | `Dockerfile:13` | `EXPOSE 8080` solo |
| H-09 | Bajo | `CI`: `cancel-in-progress: true` también cancela en `main` | `ci.yml:8-10` | Solo en `pull_request` |
| H-10 | Bajo | `make build`: un `docker save` que falla a mitad deja un tamaño parcial que pasa el chequeo | `Makefile:24-27` (sh sin `pipefail`) | `SHELL := /bin/bash` + `.SHELLFLAGS := -eo pipefail -c`; la línea `-gt 0` sobra |
| H-11 | Bajo | `.dockerignore` no es recursivo y le faltan `.envrc`, `.netrc`, `secrets/`, `docker-compose.override.yml` | `.dockerignore:4-13` | Patrones `**/` y los nombres faltantes |
| H-12 | Bajo | `REDIS_PASS` no entra en el chequeo de tokens distintos; `JWT_SECRET` solo se valida por largo | `config.go:192-197`, `:186` | Sumar `REDIS_PASS` a `distinct`; entropía opcional |
| H-13 | Bajo | Validaciones sueltas abiertas: issuer/audience de espacios, `PORT=+80`, `redis:+6379`, U+200B en tokens, `CORS_ALLOW_HEADERS` sin sintaxis de token, CORS con `*` mezclado/fragmento/userinfo, proxies `/1`, `-healthcheck` con redirecciones y `-h` → 1, `$VAR` en `.env`, OTel leyendo `OTEL_*`, TLS a Postgres/Redis no obligatorio | Verificación anterior (H-10 a H-12) y revisores | Los de config en la misma corrección que H-03; CORS en T-24; `-healthcheck` en T-14; OTel como nota en T-46; `$VAR` como riesgo conocido |
| H-14 | Bajo | Huecos menores de test: URL y timeout del healthcheck, `downURL` con puerto reusable, caso de permisos que desaparece como root, `REDIS_ADDR=:65536`, `TestRun` sin aserción útil ni id de CA | Informe del revisor de tests | Sumar a la corrección de tests de H-02, H-04 y H-05 |
| H-15 | Bajo | `JWTSecret` redactado se imprime `[91 82 69 …]` y en base64 | Verificación anterior | Cosmético; se resuelve si se hace H-01 con `Format` |

### 5.1 Hallazgos de la verificación anterior
| Anterior | Estado |
|---|---|
| H-01 (`%#v`, JSON, campo no exportado) | `%#v` cerrado por B-06; JSON y campo no exportado siguen en H-01, junto con `%d` |
| H-03 (DSN) | `sslpassword` cerrado por B-07; el resto sigue en H-03, con dos casos nuevos |
| H-08 (`docker save` falla) | Cerrado por T-70; resta el caso truncado (H-10) |
| H-02, H-04, H-05 | Siguen abiertos (H-02, H-05, H-07) |
| H-06 | Sigue abierto, ahora Medio (H-06) |
| H-07, H-09 | Siguen abiertos (H-09, H-11) |
| H-10, H-11, H-12 | Siguen abiertos (H-13) |
| H-13, H-14 | Siguen abiertos (H-14, H-15) |

## 6. Conclusión
**APTO** para la Fase 0: no hay ❌ en los CA ni hallazgos Críticos o Altos. T-70, B-06 y B-07 cumplen su "Hecho cuando", y los 6 ⚠️ solo se cierran cuando T-14 conecte `config.Load` al arranque.

Antes de T-14 conviene cerrar los Medios de redacción (H-01, H-02, H-03, H-06): T-14 es la primera tarea que puede loguear `Config`. El usuario sumó B-08 (H-01, H-03, H-06), B-09 (H-02, H-04, H-05) y T-71 (H-07, H-08, H-10, H-11). Los demás Bajos quedan para sus tareas naturales (T-14, T-24, T-46) o como riesgo conocido.
