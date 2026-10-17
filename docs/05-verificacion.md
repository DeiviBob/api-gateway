# Verificación — API Gateway

> Resultado: APTO | Fecha: 2026-10-17
> Alcance: Fase 0 (HU-27, CA-33.1 parcial, RNF-05, RNF-07 en config, RNF-09, RNF-11) · Spec v1.2 · Última tarea incluida: B-04 (T-65, T-66 y T-67 pendientes)

Segunda verificación de la Fase 0, tras B-01 a B-04 y T-64. La primera (NO APTO) quedó en git; sus hallazgos se resumen en §5.1.

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | `go test -race -count=1 ./...` | 78 pasan / 0 fallan (27 tests de primer nivel + subtests) |
| Integración | `go test -race -tags integration ./...` | Verde (todavía no hay tests de integración) |
| Lint y formato | `golangci-lint run ./...` | 0 issues |
| Tipos | `go vet ./...` (+ compilación) | Sin hallazgos |
| Build | `make build` | 2 540 052 bytes (< 20 MB); usuario `65532:65532`, certificados CA y `-healthcheck` ≠ 0 verificados |
| Workflow | `actionlint` | Válido (nunca corrió en GitHub: no hay remoto) |
| Dependencias | `govulncheck@v1.9.0 ./...` | Sin vulnerabilidades |
| Secretos en git | `git log --all -p` (14 commits) | Ninguno |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-27.1 | `TestCA_27_1_MissingRequired`, `_ReportsEveryMissingVariable` | ⚠️ | Validador ✅. "No arranca" depende de T-14: `main` todavía no llama a `config.Load` (H-02) |
| CA-27.2 | `TestCA_27_2_InvalidFormat` + sondas | ⚠️ | Validador ✅: las 7 sondas de la verificación anterior ahora se rechazan. Arranque en T-14; helper débil (H-01) |
| CA-27.3 | `TestCA_27_3_*` (5 tests) | ⚠️ | Validador ✅, incluido `JWT_SECRET` en distintos y tokens con espacios. Arranque en T-14; falta el test de caracteres vs bytes (H-06) |
| CA-27.4 | `TestCA_27_4_JWKSWinsOverSecret`, `_JWKSAlone` | ✅ | Con JWKS, un secreto inválido se ignora sin test que lo fije (H-16) |
| CA-27.5 | `TestCA_27_5_*` (3 tests) | ✅ | Lookup inyectado: `PORT=7001 go test ./internal/config/` pasa |
| CA-27.6 | `TestCA_27_6_Defaults` | ✅ | Solo prueba opcionales ausentes, no vacías (H-18). Rol inexistente y headers fijos se prueban en T-13 y T-24 |
| CA-27.7 | `TestCA_27_7_EnvExampleListsEveryVariable` | ✅ | No ve variables leídas solo en una rama, ni sobrantes (H-07) |
| CA-27.8 | `TestCA_27_8_JWKSRequiresHTTPS` + sonda | ⚠️ | Validador ✅ (`http://`, `ftp://`, `https://:443`). Arranque en T-14 |
| CA-27.9 | `TestCA_27_9_*` + sonda | ⚠️ | Validador ✅, pero acepta `JWT_ISSUER=" "` (H-09). Arranque en T-14 |
| CA-33.1 | `make build` | ⚠️ | Tamaño, usuario, certificados y binario estático ✅. La llamada HTTPS a un upstream queda para T-14 (H-08) |
| RNF-05 | `make build`, job `image` | ✅ | El tamaño medido depende del store de Docker (H-05) |
| RNF-07 (config) | Revisión + `TestLoad_MalformedDotEnvDoesNotLeakSecrets` | ✅ | Ningún error repite valores; `Config` sin redacción (H-03) |
| RNF-09 | `go test -race` | ✅ | Solo en local; el CI no corrió |
| RNF-11 | Nombres `TestCA_27_*` | ✅ | 5 tests de config y los 4 de `main` sin id de CA (H-18) |

**Resumen:** 8 ✅ · 0 ❌ · 6 ⚠️ (todos esperan el arranque de T-14)

## 3. Prueba manual
| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| Sondas de la verificación anterior sobre `parse`: plazo enorme, `NaN`, `redis:abc`, `:6379`, `/0`, `PORT=9090`, token de espacios, `JWT_SECRET` = `ADMIN_TOKEN` | Error que nombra la variable | Los 8 rechazados con su variable ✅ |
| `JWT_JWKS_URL=http://…` y `https://:443` | `JWT_JWKS_URL: invalid value` | ✅ |
| JWKS sin `JWT_ISSUER` ni `JWT_AUDIENCE` | Nombra las dos | ✅ |
| `.env` con `ADMIN-TOKEN=` y un secreto después | El error no muestra valores | Error genérico con la ruta, sin el secreto ✅ |
| `JWT_SECRET='abc…$HOME_…'` entre comillas simples | Literal | Se conserva ✅ (sin comillas se expande: H-21) |
| `PORT=7001 go test ./internal/config/` | Pasa | ✅ |
| `docker run --rm api-gateway -healthcheck` | Sale ≠ 0 sin servidor | `connection refused` a `[::1]:9090`, exit 1 ✅ |
| `docker run --rm api-gateway` sin variables | — (sin arranque hasta T-14) | Sale 0 sin hacer nada ⚠️ (H-02) |
| `gateway -h` | Ayuda, exit 0 | Ayuda + `flag: help requested`, exit 1 (H-17) |
| `JWT_ISSUER=" "`, URL JWKS con `user:pass@`, `CORS_ORIGINS=*,https://a.com` / `#x` / `u@`, `PORT=+80` | Rechazo | Se aceptan (H-09, H-10, H-15) |

## 4. Revisión de código
- **General (`vibe:revisor`):** sin Críticos ni Altos; confirma que B-01 a B-04 cierran los hallazgos anteriores. Nuevo: B-04 cambió la regla de CA-27.5 sin tocar la spec (H-22), URLs sin rango de puerto (H-23), ignores incompletos (H-24) y el riesgo de que el SDK de OTel lea el entorno sin pasar por `config` (H-25). Repite H-09, H-11, H-13, H-15 a H-18. Trabajó solo leyendo el código; sus sondas de H-09 y H-11 coinciden con las de §3.
- **Tests (`vibe:revisor-tests`):** cada CA de HU-27 tiene test con id, sin dependencia del entorno ni del reloj. Marcó como Altos el helper `assertRejected` y la falta de una prueba de "no arranca"; ambos quedan en Medio (H-01, H-02, con la evidencia en la tabla). También: caracteres vs bytes, CA-27.7 incompleto, medida del tamaño, chequeo de certificados solo por existencia y varios Bajos.
- **Seguridad (`vibe:auditor-seguridad`):** sin Críticos ni Altos; historial limpio y `govulncheck` limpio. Medios: actions por tag y `Config` sin redacción. Bajos: credenciales en la URL JWKS, issuer/audience en blanco, `TRUSTED_PROXIES` `/1`, entropía de tokens, imagen base sin digest, `persist-credentials` y DSN sin validar.
- **Rendimiento:** no aplica (no hay endpoints).
- **Ponytail (`/ponytail-review`):** ya corrió sobre la Fase 0 y dejó B-04 (hecho) y T-66 y T-67 (pendientes); T-65 viene del review de T-64. No se volvió a correr: desde entonces solo cambió B-04.

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | Medio | `assertRejected` busca el centinela y el nombre por separado en el error unido: un `ErrInvalid` que nombre otra variable pasa | `config_test.go:52-61`. Los casos de `JWT_JWKS_URL` en `TestCA_27_2_InvalidFormat` usan `validEnv()` sin issuer ni audience, y el texto de `ErrMissing` ya dice `JWT_JWKS_URL`. Si se quita la validación, el test igual falla, así que el hueco es solo el nombre | Recorrer `Unwrap() []error` y exigir un error con `errors.Is` y el prefijo `VAR:`; casos de JWKS con `jwksEnv()` |
| H-02 | Medio | Ninguna tarea pide que una config inválida haga salir al proceso con ≠ 0 | `main.go:26-37` no llama a `config.Load`; el "Hecho cuando" de T-14 solo pide "base caída → código ≠ 0" | Sumar al "Hecho cuando" de T-14: "config inválida → código ≠ 0 nombrando la variable" (detalle sin cambio de alcance) |
| H-03 | Medio | `Config` guarda los secretos en texto plano; un `slog` o `%+v` futuro los imprimiría | `config.go:55-78` | `LogValue()`/`String()` que omitan secretos; test con `%+v` |
| H-04 | Medio | CI: actions por tag movible | `ci.yml:14,15,18,25,26,36` | Fijar por SHA con comentario de versión; Dependabot `github-actions` |
| H-05 | Medio | RNF-05 mide `.Size`, que da comprimido (containerd) o no (overlay2) | `Makefile:21-23`, nota de T-03 | Fijar qué tamaño cuenta (p. ej. sin comprimir) y anotarlo en la arquitectura |
| H-06 | Medio | Ningún test prueba que los tokens cuenten caracteres y no bytes | `config_test.go:130-146`, `config.go:184` | Test con `strings.Repeat("€", 16)` → `ErrTooShort` |
| H-07 | Medio | El test de CA-27.7 solo registra variables leídas con todo ausente y no detecta sobrantes | `config_test.go:396-413` | Registrar con `validEnv()` y `jwksEnv()`; comprobar también ejemplo → `parse` |
| H-08 | Medio | El chequeo de certificados solo prueba que el archivo existe | `Makefile:27-30` | Contar `BEGIN CERTIFICATE` hasta que el e2e de T-14 haga la llamada HTTPS |
| H-22 | Medio | B-04: una variable real vacía ya no tapa `.env` (p. ej. `ADMIN_READONLY_TOKEN=` no apaga el rol de `.env`). La regla está solo en la nota de B-04; la spec v1.2 dice "las reales ganan" | `config.go:95-99` | Corrección de detalle en CA-27.5 ("vacía = no definida, también frente a `.env`") + aviso en `.env.example`; o `/cambio` si se quiere otra regla |
| H-09 | Bajo | `JWT_ISSUER` / `JWT_AUDIENCE` de solo espacios pasan CA-27.9 (falla cerrado) | Sonda; `config.go:131` | `strings.TrimSpace(...) == ""`; test |
| H-10 | Bajo | `JWT_JWKS_URL` acepta `user:pass@` | Sonda; `config.go:273` | Rechazar `u.User != nil` en config (evita el enmascarado de T-28) o mantener la nota de T-28 |
| H-11 | Bajo | `TRUSTED_PROXIES` rechaza `/0` pero acepta `0.0.0.0/1,128.0.0.0/1` | `config.go:302` | Mínimo `/8` IPv4 y `/16` IPv6, o documentarlo |
| H-12 | Bajo | Los tokens solo exigen largo (32 × `a` pasa) | `config.go:184` | Opcional: mínimo de caracteres distintos |
| H-13 | Bajo | Imagen base sin digest; CI con `persist-credentials` y sin filtro de ramas ni `concurrency` | `Dockerfile:2`, `ci.yml` | Digest, `persist-credentials: false`, `branches: [main]`, `concurrency` |
| H-14 | Bajo | `POSTGRES_DSN` sin validar; el ejemplo usa `sslmode=disable` sin aviso | `config.go:106`, `.env.example:8` | Validar en T-06 (`pgconn.ParseConfig`) y comentar `verify-full` |
| H-15 | Bajo | `CORS_ORIGINS` acepta `*` mezclado, fragmento y userinfo; no normaliza mayúsculas | Sonda; `config.go:279-292` | Endurecer en T-24 |
| H-16 | Bajo | Con JWKS, un `JWT_SECRET` corto o con espacios se ignora sin aviso ni test | Sonda; `config.go:127` | Test `TestCA_27_4_JWKSIgnoresInvalidSecret` que fije la decisión |
| H-17 | Bajo | `-healthcheck` usa `localhost` (va a `::1`) y sigue redirecciones; `-h` sale con 1 e imprime el error | Prueba manual; `main.go:19-31` | `127.0.0.1`, `ErrUseLastResponse`, `flag.ErrHelp` → 0 |
| H-18 | Bajo | Huecos de tests: 5 de config y 4 de `main` sin id de CA, `TestRun` sin aserción útil, opcionales vacías sin caso, e2e sin `-race` sin anotar como excepción, ningún test de que los errores de `parse` no contengan valores, bordes válidos (`PORT=1`/`65535`, ratio `0`/`1`) y `Masked()` | `config_test.go:186,203,218,364,386`, `main_test.go:10` | Renombrar, borrar `TestRun`, caso de vacías, anotar la excepción |
| H-19 | Bajo | depguard: la regla `platform` es una lista que no cubre paquetes nuevos | `.golangci.yml` | T-67 (pendiente) |
| H-20 | Bajo | Si `.env` es un directorio o no se puede leer, el error dice "malformed" | Sonda | T-66 (pendiente) |
| H-23 | Bajo | Las URL no validan el rango del puerto (`https://idp:99999/x`, `http://c:70000` pasan); `hostPort` sí lo hace | `config.go:273,313` | Sumarlo a `webURL` en T-65 |
| H-24 | Bajo | Los ignores no cubren `*.pfx`, `*.jks`, `*.keystore`, `id_rsa*` | `.gitignore:2-6`, `.dockerignore` | Agregarlos a los dos |
| H-25 | Bajo | Riesgo futuro: si el exportador OTLP se crea sin opciones, el SDK lee `OTEL_*` del entorno e ignora `.env` y la validación | — (T-46) | Nota en T-46: pasar `cfg.OTLPEndpoint` y la tasa explícitos |
| H-21 | Bajo | Sin comillas simples, `$VAR` en `.env` se expande y cambia un secreto sin aviso | Sonda: `abcdefgh$HOME_…` → 8 bytes | Mitigado por el aviso en `.env.example`; queda como riesgo conocido |

### 5.1 Hallazgos de la verificación anterior
| Anterior | Estado |
|---|---|
| H-01 (Alto, `.env` filtra secretos), H-02, H-03, H-04, H-10, H-13, H-14 | Cerrados por B-01 (sondas en §3) |
| H-05, H-06, H-07 | Cerrados por B-02 (H-07 queda débil: H-08 nuevo) |
| H-11 | Cerrado por B-03 |
| H-08 | Mitigado (H-21) |
| H-09, H-12 | Cerrados por C-02 / T-64 (CA-27.8, CA-27.9) |
| H-15, H-16, H-17, H-18, H-19, H-20, H-21, H-22, H-23 | Siguen abiertos como H-16, H-15, H-03, H-17, H-04/H-13, H-05, H-18, H-19, H-14 |

## 6. Conclusión
**APTO** para la Fase 0: no hay ❌ ni hallazgos Críticos o Altos abiertos. Todo lo que pidió la verificación anterior (H-01 a H-08, H-10, H-11, H-13) está corregido y probado, y C-02 cerró H-09 y H-12.

Los 6 ⚠️ son esperables en esta fase: "no arranca" y la llamada HTTPS solo se pueden probar cuando T-14 conecte `config.Load` al arranque. H-02 propone dejarlo escrito en T-14. Antes de cerrar la fase faltan T-65, T-66 y T-67 (chicas, sin cambio de alcance). H-22 pide confirmar la regla de B-04 en la spec. Los Medios H-01 y H-03 a H-08 conviene resolverlos antes de que crezca el código que se apoya en `config`.
