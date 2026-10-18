# api-gateway

<!-- vibe:inicio · reglas v7 · bloque mantenido por /iniciar: tus cambios van fuera de este bloque -->
## Flujo por etapas

Este proyecto se construye por etapas, de la idea al código, con los comandos del plugin `vibe` (si otro comando usa el mismo nombre, escribilos con prefijo, por ejemplo `/vibe:spec`). Los documentos de `docs/` son la fuente de verdad y la memoria del proyecto entre sesiones: leé los que correspondan antes de actuar y mantenelos al día.

### Etapas

| # | Comando | Resultado | Requiere |
|---|---|---|---|
| 0 | `/prototipo` (opcional) | `prototipos/` | — |
| 1 | `/relevamiento` | `docs/01-relevamiento.md` | — |
| 2 | `/spec` | `docs/02-spec.md` | 1 aprobado |
| 3 | `/arquitectura` | `docs/03-arquitectura.md` | 2 aprobado |
| 4 | `/tareas` | `docs/04-tareas.md` | 2 y 3 aprobados |
| 5 | `/implementar` | código + avance en `docs/04-tareas.md` | 4 aprobado |
| 6 | `/verificar` | `docs/05-verificacion.md` | tareas hechas |
| 7 | `/entregar` | `docs/06-entrega.md` | 6 sin hallazgos bloqueantes |

En cualquier momento: `/estado` (dónde estamos y qué sigue), `/cambio` (cambiar requisitos o alcance), `/arreglar` (corregir un bug).

### Reglas

1. No escribas código de la aplicación hasta que spec, arquitectura y tareas estén APROBADOS. Excepciones: `/prototipo` (solo dentro de `prototipos/`) y `/arreglar`.
2. Implementá lo que dicen la spec y la tarea, nada más. Si el usuario pide algo que agrega, quita o cambia funcionalidad, reglas de negocio, datos o integraciones, proponé `/cambio` en vez de hacerlo directo. Los ajustes menores (textos, estilos, nombres) se pueden hacer en el momento.
3. Ante una duda que cambie el resultado, preguntá; no inventes. En lo menor, elegí lo razonable y anotalo como supuesto.
4. Una tarea a la vez. Una tarea está hecha solo cuando tests, lint y build están en verde.
5. Si el código y los documentos dejan de coincidir, avisá y corregí el que esté mal.
6. Nunca pongas secretos (claves, tokens, contraseñas) en el código ni en git: van en `.env`, y `.env.example` se mantiene al día.
7. Pedí confirmación antes de acciones destructivas o difíciles de revertir: borrar datos, migrar datos reales, `push --force`, publicar, desplegar o gastar dinero.
8. Documentos breves y concretos: tablas y viñetas antes que párrafos, sin relleno.
9. Al cerrar una etapa, indicá el siguiente comando y recomendá `/clear` para empezar la próxima con el contexto limpio.
10. Si el proyecto usa ponytail (ver "Preferencias"): la spec y la tarea deciden **qué** se construye y ponytail decide **cómo** hacerlo con menos código. Los tests de los criterios de aceptación son un pedido explícito: se escriben con las herramientas de la arquitectura y no se recortan. Cada atajo que ponytail marque con un comentario `ponytail:` se anota también en la nota de su tarea en `docs/04-tareas.md`.
11. Si el proyecto usa Graphify (ver "Preferencias"):
    - **Para ubicarte en el código** (dónde está algo, cómo se conectan las partes, qué depende de qué), consultá primero el grafo en vez de abrir archivos uno por uno: `graphify query "<pregunta>"`, `graphify path "<A>" "<B>"`, `graphify explain "<X>"` y, para ver qué se ve afectado por un cambio, `graphify affected "<X>"`.
    - **El grafo ayuda a encontrar, pero no es la fuente de verdad:** confirmá en el código las relaciones marcadas como INFERRED o AMBIGUOUS. Si el grafo contradice `docs/` o el código, mandan ellos.
    - **Preparación**, una vez por proyecto y cuando ya hay código: `graphify-out/` en `.gitignore`; `docs/` y `prototipos/` en `.graphifyignore`; `graphify update .` para armar el grafo del código (corre en la máquina y no gasta tokens) y, si el proyecto usa git, `graphify hook install` para que se actualice en cada commit. Si el grafo quedó viejo, `graphify update .` lo pone al día.
12. **Skills técnicas del plugin `vibe`:** además de las etapas, el plugin trae skills sobre tests, interfaces, APIs, datos, arquitectura y código limpio, integraciones (autenticación, pagos, notificaciones, archivos, IA y más), seguridad, rendimiento, accesibilidad, despliegue y operación. Usá la que corresponda cada vez que el trabajo toque su tema, dentro o fuera de una etapa; las etapas indican cuáles aplican en cada paso. No reemplazan lo aprobado: si una práctica choca con la spec o la arquitectura, avisá y proponé `/cambio`.
13. **Convenciones del proyecto:** el código respeta el estilo de arquitectura y las convenciones de código definidos en `docs/03-arquitectura.md` (resumidos en "Stack y comandos").

### Protocolo de aprobación

- Cada documento de etapa tiene, debajo del título, la línea `> Estado: BORRADOR | Versión: 0.1 | Fecha: AAAA-MM-DD`.
- Solo el usuario aprueba. Cuando lo dice de forma explícita ("aprobado", "dale, seguimos"), cambiá la línea a `> Estado: APROBADO | Versión: 1.0 | Fecha: <hoy>`.
- Si un comando encuentra en BORRADOR el documento que necesita, pregunta si se aprueba antes de seguir.
- Un documento aprobado solo se modifica con `/cambio`, que sube la versión y deja registro. Excepción: correcciones de detalle que no cambian el alcance (un nombre de campo, una ruta) se actualizan en el momento y se anotan en su "Historial de cambios".
<!-- vibe:fin -->

## Preferencias

- Idioma: conversación, documentos y mensajes de commit en español; código (variables, funciones, archivos) en inglés.
- Nivel técnico del usuario: programador con experiencia (respuestas breves y directas). Adaptá las explicaciones a este nivel.
- Commits automáticos: sí. Si el proyecto usa git, un commit por tarea con formato `tipo(T-xx): resumen` (`feat`, `fix`, `chore`, `test`, `docs`). Cambiá a "no" para commitear a mano.
- Ponytail (escribir menos código): sí, modo full.
- Graphify (mapa del código): sí.

## Claude Code en la nube

El kit está en `.claude/skills/` y `.claude/agents/` (sin el prefijo `vibe:`), así que funciona igual en local y en claude.ai/code. En las sesiones de la nube (`CLAUDE_CODE_REMOTE=true`):

- **`/clear` no existe.** Cuando el flujo diga "`/clear` y después `/x`", decí "abrí una sesión nueva y corré `/x`".
- **Una sesión, una rama.** Cada sesión arranca de un clon nuevo de `main` y trabaja en su propia rama. Al terminar el paso: commit (regla de "Preferencias"), push de la rama y recordale al usuario crear el PR y mergearlo antes de abrir la sesión siguiente; lo que no está en `main` no lo ve la próxima.
- **Secretos.** No hay `.env`. Para el compose y los tests, generá valores de prueba con `openssl rand -hex 32` en un `.env` de la sesión (ignorado por git). Nunca pidas ni uses secretos reales.
- **Docker** lo arranca el hook de inicio (`.claude/nube/sesion.sh`); si `docker info` falla, corré `dockerd` en segundo plano. Los tests de integración y `make build` tardan: corrélos con un timeout de hasta 10 minutos o en segundo plano.
- **ponytail y Graphify no están instalados.** Seguí sin ellos: ubicate con búsquedas y leyendo el código, y seguí escribiendo menos código y marcando los atajos con `ponytail:`. En `/verificar` y `/entregar`, anotá que `/ponytail:ponytail-review` o `/ponytail:ponytail-debt` quedan para correrlos en local.
- **Prueba manual:** sin navegador; usá `curl` contra el compose.
- **El CI corre en cada PR:** si falla, revisá el resultado antes de dar el paso por terminado.

## Stack y comandos

<!-- Lo completa /arquitectura. -->
- Stack: Go 1.27 (stdlib `net/http` + `httputil.ReverseProxy`), PostgreSQL 18 (pgx v5, SQL a mano, goose), Redis 8 (go-redis v9), Prometheus, OpenTelemetry (OTLP/HTTP). Imagen `scratch` < 20 MB; local con Docker Compose; Kubernetes como destino.
- Estilo de arquitectura: monolito modular por funcionalidades bajo `internal/`; el camino caliente (`internal/gateway`) no importa `platform/db` ni `catalog` (depguard). Ver `docs/03-arquitectura.md` §3.
- Convenciones de código: gofumpt + goimports, golangci-lint v2 (`.golangci.yml`), identificadores en inglés, errores con `%w`, `now func() time.Time` inyectable, comentarios `ponytail:` para los atajos.
- Instalar dependencias: `go mod download`
- Ejecutar en desarrollo: `docker compose up --build` (2 instancias: `docker compose --profile multi up --build`)
- Tests: `go test -race ./...` · integración: `go test -race -tags integration ./...` · e2e: `go test -tags e2e ./test/e2e/...` · alertas: `make rules`
- Lint y formato: `golangci-lint run ./...` (incluye el chequeo de gofumpt)
- Build: `docker build -t api-gateway .` (`make build` además verifica que la imagen pese < 20 MB)
