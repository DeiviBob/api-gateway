# Verificación — API Gateway

> Resultado: APTO | Fecha: 2026-10-17
> Alcance: Fase 0 (HU-27, CA-33.1 parcial, RNF-05, RNF-07 en config, RNF-09, RNF-11) · Spec v1.2 · Última tarea incluida: T-69 (con B-05)

Tercera verificación de la Fase 0, después de T-65 a T-69 y B-05. Las anteriores están en git (`60b2431`, `7c5bcf6`); el estado de sus hallazgos se resume en §5.1.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 96 pasan / 0 fallan (32 tests de primer nivel + subtests) |
| Integración | `go test -race -tags integration ./...` | Verde (todavía no hay tests de integración) |
| Lint y formato | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet ./...` (+ compilación) | Sin hallazgos |
| Build | `make build` | 2 592 768 bytes con `docker save` (< 20 MB); usuario `65532:65532`, > 100 certificados CA y `-healthcheck` ≠ 0 verificados |
| Workflow | `actionlint` | Válido (nunca corrió en GitHub: no hay remoto) |
| Dependencias | `govulncheck@v1.9.0 ./...` | Sin vulnerabilidades |
| Secretos en git | `git log --all -p` (22 commits) | Ninguno (solo fixtures de test y `changeme`) |
| Mutaciones | 5 mutaciones de `config.go`, revertidas al terminar (`git status` limpio) | Las 5 sobreviven (H-02, H-04) |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-27.1 | `TestCA_27_1_MissingRequired`, `_ReportsEveryMissingVariable` | ⚠️ | Validador ✅. "No arranca" queda para T-14: `main` no llama a `config.Load` (`docker run` sin variables → exit 0) |
| CA-27.2 | `TestCA_27_2_*` (4 tests) | ⚠️ | Validador ✅ salvo huecos de test (H-04). Arranque en T-14 |
| CA-27.3 | `TestCA_27_3_*` (7 tests) | ⚠️ | Validador ✅ (caracteres vs bytes, distintos, control). Arranque en T-14 |
| CA-27.4 | `TestCA_27_4_*` (3 tests) | ✅ | Incluye el secreto inválido que se ignora con JWKS |
| CA-27.5 | `TestCA_27_5_*` (6 tests) | ✅ | Con lookup inyectado; el `Load` público no tiene test (H-04) |
| CA-27.6 | `TestCA_27_6_Defaults`, `_CORSWildcard` | ✅ | Rol inexistente y headers fijos se prueban en T-13 y T-24 |
| CA-27.7 | `TestCA_27_7_EnvExampleListsEveryVariable` | ✅ | Faltantes, sobrantes y ejemplo → `parse` |
| CA-27.8 | `TestCA_27_8_JWKSRequiresHTTPS` | ⚠️ | Validador ✅. Arranque en T-14 |
| CA-27.9 | `TestCA_27_9_*` (2 tests) | ⚠️ | Validador ✅; sigue aceptando `JWT_ISSUER=" "` (H-12). Arranque en T-14 |
| CA-33.1 | `make build` | ⚠️ | Tamaño, usuario, certificados y binario ✅. La llamada HTTPS a un upstream queda para T-14 |
| RNF-05 | `make build`, job `image` | ✅ | Tamaño sin comprimir; si `docker save` falla, el chequeo pasa igual (H-08) |
| RNF-07 (config) | `TestConfig_DoesNotLeakSecrets` + sondas | ✅ | Hoy nada imprime `Config`; la redacción tiene huecos latentes (H-01 a H-03) |
| RNF-09 | `go test -race` | ✅ | Solo en local; el CI no corrió |
| RNF-11 | Nombres `TestCA_27_*` | ✅ | Los tests de `main` siguen sin id de CA (H-13) |

**Resumen:** 8 ✅ · 0 ❌ · 6 ⚠️ (todos esperan el arranque de T-14)

## 3. Prueba manual
| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `docker run --rm api-gateway -healthcheck` | Sale ≠ 0 sin servidor | `connection refused` a `[::1]:9090`, exit 1 ✅ |
| `docker run --rm api-gateway` sin variables | — (sin arranque hasta T-14) | Exit 0 sin hacer nada ⚠️ |
| `gateway -h` | Ayuda, exit 0 | Ayuda + `flag: help requested`, exit 1 (H-12) |
| `.env` que es un directorio (T-66) | Error con la ruta y la causa, sin `malformed` | `config: read …/001: is a directory` ✅ |
| `git check-ignore x.pfx a.jks id_rsa k.keystore .env.local` (T-69) | Los 5 ignorados | ✅ |
| Actions por SHA y `golang` por digest (T-69) | Todo fijado | 6/6 `uses:` por SHA, digest en `Dockerfile:2` ✅ |
| `fmt.Sprintf("%#v", cfg)` y `json.Marshal(cfg)` | Sin secretos | DSN con contraseña, `ADMIN_TOKEN` y bytes de `JWT_SECRET` en claro ❌ (H-01) |
| `%v` de `&cfg` y `%+v` de `struct{C Config}` | Sin secretos | Redactado ✅ |
| `String()` con DSN `gateway:S3cretPW@postgres:5432/gateway`, `postgres://u:12/LEAK@h/db` y `?sslpassword=LEAK` | Contraseña oculta | Las 3 en claro, y `parse` acepta los 3 ❌ (H-03) |
| Sondas de bajos previos: `JWT_ISSUER="   "`, JWKS `u:p@`, puerto 99999, OTLP `:70000`, proxies `/1`, CORS `*,https://a.com` y `#x`, `PORT=+80`, token `aaaa…` | Rechazo | Se aceptan todos (H-12) |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos ni Altos. Marca como Medios que el test de redacción no detecta una fuga de `JWT_SECRET` (lo comprobó con una mutación) y que `%#v` y `json.Marshal` no redactan. Bajos: credenciales en URLs JWKS y OTLP, bordes del DSN, `make build` que pasa si `docker save` falla, `cancel-in-progress` en `main`, Dependabot sin `gomod`, `.dockerignore` no recursivo, validaciones sueltas (`CORS_ALLOW_HEADERS`, `+6379`, U+200B) y los bajos previos que siguen abiertos. No pudo confirmar que golangci-lint v2.15.0 esté compilado con Go ≥ 1.27.2.
- **Tests (`vibe:revisor-tests`):** B-05 dejó firme el validador. Marcó como **Altos** el test de redacción ciego a `JWT_SECRET` y la falta de `%#v`. Quedan como **Medio** (H-01, H-02): T-68 cumple su "Hecho cuando", ningún código imprime `Config` todavía y la fuga se confirmó solo en sondas. Corresponde corregirlos antes de que T-14 loguee la config. Medios: DSN `key=value` sin test, límite inferior del ratio, OTLP por `http` y el `Load` público sin test. Confirmé las 5 mutaciones (§1). Además, 11 Bajos de cobertura.
- **Seguridad (`vibe:auditor-seguridad`):** sin Críticos ni Altos; historial y `govulncheck` limpios. Medios: DSN sin `//` que se valida y se imprime entero, `%#v`/JSON/campo no exportado, y dependencias de Go sin Dependabot ni govulncheck programado. Bajos: `sslpassword`, contraseña con dígitos + `/`, proxies `/1`, entropía, `.dockerignore` incompleto y TLS a Postgres/Redis no obligatorio.
- **Rendimiento:** no aplica (no hay endpoints).
- **Ponytail (`/ponytail-review` de `7c5bcf6..HEAD`):** sin código que sobre. Pide arreglar `GoString` (H-01) y `sslpassword` (H-03); como deseables, el chequeo de tamaño (H-08) y que `JWTSecret` redactado se imprima como bytes (H-14).

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Medio | La redacción depende del verbo: `%#v` (usa `GoString`), `json.Marshal` y un `Config` dentro de un campo no exportado imprimen todos los secretos | Sonda §3; `config.go:113-117`; los 4 revisores | **B-06** (`GoString`). Pendiente sin tarea: `MarshalJSON()` sobre `redacted()`; regla: no guardar `Config` en campos ni embeberlo (cada módulo recibe sus valores); `%#v` y JSON en el test |
| H-02 | Medio | `TestConfig_DoesNotLeakSecrets` busca `JWT_SECRET` como texto, pero `[]byte` sale como `[115 …]` o base64: no detecta la fuga | Mutación: borrar `config.go:98-100` → test verde | Afirmar `string(cfg.redacted().JWTSecret) == "[REDACTED]"` o buscar también `fmt.Sprint([]byte(secret))` y base64 |
| H-03 | Medio | La redacción del DSN deja ver la contraseña: sin `//` (`gateway:pw@host/db` se toma como esquema opaco), contraseña con dígitos + `/`/`?`/`#` (se parsea como puerto) y `?sslpassword=`; `parse` acepta los tres | Sonda §3; `config.go:101-109`, `:151` | **B-07** (`sslpassword`). Pendiente sin tarea: mostrar solo esquema `postgres(ql)`, host y base; todo lo demás `[REDACTED]`. Validar el formato de `POSTGRES_DSN` (antes previsto en T-06, `pgconn.ParseConfig`); test con los tres casos |
| H-04 | Medio | Mutaciones que ningún test detecta: sin límite inferior del ratio, OTLP solo `https`, `Load` sin `os.LookupEnv`, sin la rama `key=value` del DSN | §1: las 4 sobreviven | Casos `-0.1`/`-Inf`, OTLP `http://otel-collector:4318` aceptado, `TestCA_27_5_LoadReadsProcessEnv` con `t.Setenv`, DSN `key=value` en el test de fugas |
| H-05 | Medio | Las dependencias de Go no se vigilan: Dependabot sin `gomod`, `govulncheck` solo en push/PR | `.github/dependabot.yml`, `ci.yml:3-6` | `package-ecosystem: gomod` y `schedule: cron` semanal en el workflow |
| H-06 | Bajo | `String()` imprime usuario y contraseña de `JWT_JWKS_URL` y del endpoint OTLP (antes H-10, ahora dentro de código que se presenta como "seguro para imprimir") | Revisor general; `config.go:86-111` | Rechazar `u.User != nil` en `parseWebURL` (resuelve también la nota de T-28) |
| H-07 | Bajo | `CI`: `cancel-in-progress: true` cancela corridas en `main` cuando hay dos pushes seguidos | `ci.yml:8-10` | `cancel-in-progress: ${{ github.event_name == 'pull_request' }}` |
| H-08 | Bajo | `make build`: si `docker save` falla, `wc -c` da 0 y el chequeo de tamaño pasa | `Makefile:24-26`; sonda `sh -c 'exit 1' \| wc -c` | **T-70** |
| H-09 | Bajo | `.dockerignore` no es recursivo (`deploy/.env`, `certs/x.key` entran al stage `build`) y no excluye `.envrc`, `.netrc`, `secrets/`, `docker-compose.override.yml` | `.dockerignore:4-13` | Patrones `**/` y los nombres faltantes |
| H-10 | Bajo | Validaciones sueltas: `CORS_ALLOW_HEADERS` sin sintaxis de token HTTP (`X Bad` pasa), `REDIS_ADDR=redis:+6379` y `PORT=+80` pasan, tokens con U+200B pasan | Revisor general; sonda §3 | Puerto solo dígitos; rechazar `unicode.Cf`; validar headers (o en T-24) |
| H-11 | Bajo | TLS a Postgres y Redis no es obligatorio; `.env.example` usa `sslmode=disable` sin aviso | `.env.example` | Comentar `verify-full` para producción (antes H-14) |
| H-12 | Bajo | Siguen abiertos sin tarea: issuer y audience de espacios (H-09 anterior), proxies `/1` (H-11), entropía de tokens (H-12), CORS con `*` mezclado, fragmento, userinfo y mayúsculas (H-15), `-healthcheck` a `localhost` con redirecciones y `-h` → 1 (H-17), `$VAR` en `.env` (H-21), puertos de URL sin rango (H-23), OTel leyendo `OTEL_*` (H-25) | Sondas §3 | Los de config en una corrección `B-xx` junto a H-03; H-15 en T-24; H-17 en T-14; H-25 como nota en T-46; H-21 queda como riesgo conocido |
| H-13 | Bajo | Huecos menores de test: `REDIS_ADDR=:65536`, origin con query o barra final, `mask` de vacíos, centinela del `.env` malformado, `strings.Contains` en `_ReportsEveryMissingVariable`, `_ErrorsDoNotEchoValues` incompleto, timeout y flag desconocido de `main`, reuso de puerto en `downURL`, `TestRun` sin aserción útil y sin id de CA | Informe del revisor de tests (L-1 a L-11) | Sumar a la misma corrección de tests que H-02 y H-04 |
| H-14 | Bajo | `JWTSecret` redactado se imprime `[91 82 69 …]` en `%+v` y en base64 en JSON | Sonda §3 | Cosmético: tipo `string` en `plain` o dejarlo |

### 5.1 Hallazgos de la verificación anterior
| Anterior | Estado |
|---|---|
| H-01, H-06, H-07, H-16, H-18 (tests) | Cerrados por B-05 (H-18 deja restos en H-13) |
| H-02 ("no arranca") | Anotado en el "Hecho cuando" de T-14 |
| H-03 (redacción) | Cerrado por T-68 para `%v`/`%+v`/`%s`/slog; quedan H-01 a H-03 |
| H-04, H-05, H-08, H-13, H-24 | Cerrados por T-69 (H-13 deja H-07 y H-05; H-24 deja H-09) |
| H-19, H-20 | Cerrados por T-67 y T-66 |
| H-22 | Cerrado: CA-27.5 aclarado en la spec v1.2 |
| H-10 | Sigue abierto como H-06 |
| H-14 | Sigue abierto como H-03 (validación) y H-11 (TLS) |
| H-09, H-11, H-12, H-15, H-17, H-21, H-23, H-25 | Siguen abiertos (H-12) |

## 6. Conclusión
**APTO** para la Fase 0: no hay ❌ en los CA ni hallazgos Críticos o Altos. Las tareas T-65 a T-69 y B-05 cumplen su "Hecho cuando", y los 6 ⚠️ solo se cierran cuando T-14 conecte `config.Load` al arranque.

Antes de T-14 conviene cerrar los Medios H-01 a H-04: T-14 es la primera tarea que puede loguear `Config`, y hoy la redacción tiene fugas por `%#v`, JSON y DSN raros, y un test que no las detecta. El usuario sumó B-06, B-07 y T-70 (los tres hallazgos de `/ponytail-review`); siguen sin tarea H-02, H-04, H-05 y el resto de H-01 y H-03. Los Bajos se pueden agrupar en la misma corrección o dejar para sus tareas naturales (T-14, T-24, T-46).
