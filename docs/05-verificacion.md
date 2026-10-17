# Verificación — API Gateway

> Resultado: NO APTO | Fecha: 2026-10-17
> Alcance: Fase 0 (HU-27, CA-33.1 parcial, RNF-05, RNF-09, RNF-11) · Spec v1.1 · Última tarea incluida: T-05

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 48 pasan / 0 fallan (17 tests de primer nivel + subtests) |
| Integración | `go test -race -tags integration ./...` | Verde (todavía no hay tests de integración) |
| Lint y formato | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet ./...` (+ compilación) | Sin hallazgos |
| Build | `make build` | Imagen de 2 540 083 bytes (< 20 MB) |
| Workflow | `actionlint` | Válido (nunca corrió en GitHub: no hay remoto) |
| Dependencias | `govulncheck@v1.9.0 ./...` | Sin vulnerabilidades |
| Secretos en git | `git log -p` | Ninguno |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-27.1 | `TestCA_27_1_MissingRequired`, `TestCA_27_1_ReportsEveryMissingVariable` | ⚠️ | El validador cumple, pero `main` no llama todavía a `config.Load`, así que "no arranca" se verifica en T-14 |
| CA-27.2 | `TestCA_27_2_InvalidFormat` + sonda manual | ❌ | Se aceptan valores inválidos: `REDIS_ADDR=redis:abc` y `:6379`, `OTEL_TRACES_SAMPLER_ARG=NaN`, `REQUEST_DEADLINE_MS=10000000000000` (da un plazo **negativo**) y `JWT_JWKS_URL=https://:443` (H-02) |
| CA-27.3 | `TestCA_27_3_MinimumLength`, `_JWTSecretCountsBytes`, `_DuplicateTokens` | ⚠️ | Cumple en el validador; falta la salida del proceso (T-14). Un token de 32 espacios pasa (H-14) |
| CA-27.4 | `TestCA_27_4_JWKSWinsOverSecret`, `_JWKSAlone` | ✅ | Un `JWT_SECRET` corto junto con JWKS se ignora sin aviso (H-15) |
| CA-27.5 | `TestCA_27_5_RealVariablesWinOverDotEnv`, `_MissingDotEnvIsFine` | ✅ | El test es frágil: falla con `PORT` exportado (H-05) |
| CA-27.6 | `TestCA_27_6_Defaults` | ✅ | "Rol inexistente" y "solo headers fijos" se comprueban en las tareas de admin y CORS |
| CA-27.7 | `TestCA_27_7_EnvExampleListsEveryVariable` | ✅ | No detecta variables sobrantes en el ejemplo |
| CA-33.1 | `make build` + prueba manual | ⚠️ | Tamaño, certificados CA y binario estático ✅ (a mano). La llamada a un upstream HTTPS queda para T-14. No hay chequeo automático de los certificados (H-07) |
| RNF-05 | `make build`, job `image` | ✅ | `.Size` mide distinto según el store de Docker (H-20) |
| RNF-09 | `go test -race` | ✅ | Solo en local; el CI no corrió |
| RNF-11 | Nombres `TestCA_27_*` | ✅ | `TestParseLists` y `TestCORSWildcard` no llevan id de CA (H-21) |

**Resumen:** 6 ✅ · 1 ❌ · 4 ⚠️

## 3. Prueba manual
| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| `docker run --rm api-gateway -healthcheck` | Sale ≠ 0 sin servidor | `connection refused`, exit 1 ✅ |
| `docker image inspect -f '{{.Config.User}}'` | `65532:65532` | `65532:65532` ✅ |
| `docker export` del contenedor | Contiene `/etc/ssl/certs/ca-certificates.crt` y `/gateway` | Sí: 224 KB de certificados y binario de 5,7 MB ✅ |
| `make build MAX_IMAGE_BYTES=1000000` | Falla por tamaño | `image too large`, error ✅ |
| Import de prueba `gateway → platform/db` (T-01) | depguard falla | Falla con `hot-path` ✅ |
| Sonda: valores inválidos en `parse` | Error con el nombre de la variable | 7 casos aceptados sin error ❌ (H-02, H-13, H-14) |
| Sonda: `.env` con `ADMIN-TOKEN=` y un secreto después | El error no muestra valores | El error contiene `JWT_SECRET=TOPSECRET…` ❌ (H-01) |
| Sonda: `JWT_SECRET=abcdefgh$HOME_…` en `.env` | Se conserva literal | Llega alterado (36 bytes en vez de 42) ❌ (H-08) |
| `PORT=7001 go test -run TestCA_27_5 ./internal/config/` | Pasa | FAIL ❌ (H-05) |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos ni Altos. Encontró huecos de validación en CA-27.2 (NaN, overflow, puertos de Redis), `JWT_JWKS_URL` por http, expansión de `$` en godotenv y el test que depende del entorno. Además, detalles de CI, Docker e ignores.
- **Tests (`vibe:revisor-tests`):** cada CA-27.x tiene su test con id. Los huecos están fuera de `parse()`: ningún test cubre el flag `-healthcheck`, nada verifica los certificados de la imagen, `Load` depende del entorno real y faltan casos de borde, de "sin valores en el error" y de "tokens medidos en caracteres".
- **Seguridad (`vibe:auditor-seguridad`):** sin secretos versionados y `govulncheck` limpio. Alto: el error de un `.env` mal formado filtra secretos (confirmado). Marcó como Alto `JWT_JWKS_URL` por http. Lo bajo a Medio porque la spec lo permite y todavía no hay validación de JWT, pero hay que decidirlo antes de HU-08. Medios: `JWT_SECRET` fuera del chequeo de tokens distintos, issuer y audience opcionales con JWKS, `TRUSTED_PROXIES=0.0.0.0/0`, secretos sin redactar en `Config` y `.env.*` sin ignorar.
- **Rendimiento:** no aplica (no hay endpoints todavía).
- **Ponytail (`/ponytail-review`):** pendiente. No se puede invocar desde esta sesión; lo tiene que correr el usuario.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Alto | Un `.env` mal formado vuelca el resto del archivo, con los secretos, en el error que `main` imprime | Sonda: `unexpected character "-" … near "ADMIN-TOKEN=oops\nJWT_SECRET=TOPSECRET…"`; `config.go:80-82` | No propagar el texto de godotenv: devolver un error genérico con la ruta; test con un `.env` roto que no filtre |
| H-02 | Medio | `REQUEST_DEADLINE_MS` enorme desborda y da un plazo negativo, así que todas las requests vencerían | Sonda: `deadline=-2346317h47m…`; `config.go:109` | Poner una cota superior y devolver `ErrInvalid`; caso de test |
| H-03 | Medio | `OTEL_TRACES_SAMPLER_ARG=NaN` se acepta | Sonda; `config.go:219-220` | Agregar `math.IsNaN`; caso de test |
| H-04 | Medio | `REDIS_ADDR` acepta puerto no numérico y host vacío (`redis:abc`, `:6379`) | Sonda; `config.go:227-235` | Validar el host y el puerto entre 1 y 65535 |
| H-05 | Medio | Los tests de `Load` dependen del entorno real de la máquina | `PORT=7001 go test …` → FAIL; `config_test.go:183-210` | Inyectar el lookup: `load(envFile, lookupEnv)` |
| H-06 | Medio | Ningún test cubre el flag `-healthcheck` ni su URL; si se rompe la rama, sale con 0 | `main_test.go` solo prueba la función `healthcheck()` | Inyectar la URL en `run` y probar `run([]string{"-healthcheck"})` con un servidor sano y uno caído |
| H-07 | Medio | No hay chequeo automático de los certificados CA, el usuario y el binario estático de la imagen (CA-33.1) | Solo se verificó a mano | En `make build` o CI: `docker cp` de los certificados, `Config.User` y `-healthcheck` ≠ 0 sin `exec format error` |
| H-08 | Medio | godotenv expande `$VAR`, así que un secreto con `$` cambia sin aviso | Sonda: 42 → 36 bytes; `config.go:80` | Avisar en `.env.example` que van comillas simples, o leer sin expansión; test |
| H-09 | Medio | `JWT_JWKS_URL` (y el endpoint OTLP) aceptan `http://` | `config.go:238-244`; `config_test.go:177` | Decidir con `/cambio` antes de HU-08 (exigir https salvo loopback o dev) |
| H-10 | Medio | `JWT_SECRET` no entra en el chequeo de tokens distintos: puede ser igual a `ADMIN_TOKEN` | `config.go:121-125` | Incluirlo en `distinct`; test |
| H-11 | Medio | `.gitignore` y `.dockerignore` solo ignoran `.env` exacto (`.env.local` y `*.pem` se commitearían) | `.gitignore:2`, `.dockerignore:4` | Agregar `.env.*`, `!.env.example`, `*.pem`, `*.key` |
| H-12 | Medio | `JWT_ISSUER` y `JWT_AUDIENCE` opcionales también con JWKS: un IdP compartido acepta tokens de otra app | `config.go:101-102`; contradice el endurecimiento de CA-27.6 | Decidir con `/cambio` |
| H-13 | Medio | `TRUSTED_PROXIES` acepta `0.0.0.0/0` y `::/0`, lo que permite falsificar `X-Forwarded-For` | `config.go:261-272` | Rechazar `Bits() == 0`; test |
| H-14 | Bajo | Pasan tokens de espacios, con `\n` final o de un solo carácter repetido; también pasan `PORT=9090` (choca con admin) y `https://:443` | Sonda | Rechazar espacios y caracteres de control, `PORT == AdminPort` y usar `u.Hostname()` |
| H-15 | Bajo | Con JWKS, un `JWT_SECRET` corto se ignora sin aviso (tensión entre CA-27.3 y CA-27.4) | `config.go:117` | Decidir la regla y fijarla con un test, o loguear WARN |
| H-16 | Bajo | `CORS_ORIGINS` acepta userinfo, fragmento y `*` mezclado con orígenes; no normaliza mayúsculas; rechaza la `/` final | `config.go:246-259` | Endurecer el parseo y normalizar a minúsculas |
| H-17 | Bajo | `Config` guarda los secretos en texto plano: un `slog` o `%+v` futuro los loguearía | `config.go:52-75` | Tipo `Secret` con `LogValue`/`String` que devuelvan `[REDACTED]` |
| H-18 | Bajo | `-healthcheck`: usa `localhost` (puede ir a `::1`), sigue redirecciones; `-h` sale con 1 y el error se imprime dos veces | Prueba manual con `-nope`; `main.go:26-52` | `127.0.0.1`, `CheckRedirect` con `ErrUseLastResponse`, `ErrHelp` → 0, sin doble impresión |
| H-19 | Bajo | CI sin filtro de ramas ni `concurrency`, actions por tag y no por SHA, `persist-credentials` en true; imagen base sin digest | `ci.yml`, `Dockerfile:2` | Fijar por SHA y digest, `branches: [main]`, `concurrency` |
| H-20 | Bajo | La medida de tamaño difiere entre containerd (comprimido) y el store clásico | Nota de T-03, `Makefile:21` | Anotar en la arquitectura qué tamaño cuenta |
| H-21 | Bajo | Huecos de tests: no hay test de "sin valores en el error", de tokens medidos en caracteres, de bordes válidos (`PORT=1`/`65535`, ratio `0`/`1`) ni de `Masked()`; dos tests sin id de CA; `TestRun` afirma que arranca sin config | `config_test.go`, `main_test.go:10` | Sumar los casos y renombrar; reemplazar `TestRun` en T-14 |
| H-22 | Bajo | depguard solo aplica las prohibiciones explícitas de §3, no la lista de lo permitido (`admin → platform/db` pasa) | `.golangci.yml:52-63` | Aclarar en §3 si la columna "puede importar" es normativa; si lo es, sumar los deny |
| H-23 | Bajo | `internal/platform/db/migrations/` vacía no se versiona; `make e2e` falla sin `test/e2e/`; el DSN de ejemplo usa `sslmode=disable` sin aviso | `git ls-files`, `Makefile:15` | Se resuelve en T-06/T-14; comentar `verify-full` para producción |

## 6. Conclusión
**NO APTO.** Hay un hallazgo Alto abierto (H-01: el `.env` mal formado filtra secretos) y CA-27.2 no se cumple porque se aceptan valores inválidos (H-02 a H-04, uno de ellos deja un plazo negativo). Lo ⚠️ de CA-27.1, CA-27.3 y CA-33.1 depende de T-14 (arranque) y es esperable en esta fase. Falta también el informe de `/ponytail-review`.

Para que la Fase 0 quede APTA alcanza con corregir H-01 a H-08, H-10, H-11 y H-13, que son cambios chicos en `config` y en los ignores y no cambian la spec. H-09 y H-12 necesitan una decisión vía `/cambio` antes de HU-08.
