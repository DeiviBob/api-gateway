---
name: iniciar
description: Prepara el proyecto actual para el flujo por etapas. Agrega o actualiza el bloque de reglas en CLAUDE.md sin tocar el resto del archivo, y instala o activa ponytail y Graphify si el usuario los quiere.
argument-hint: "[nombre del proyecto, opcional]"
disable-model-invocation: true
allowed-tools: Bash(command -v *) Bash(claude plugin list *) Bash(claude plugin install ponytail *) Bash(claude plugin enable ponytail@ponytail *) Bash(claude plugin disable ponytail@ponytail *) Bash(uv tool install graphifyy) Bash(pipx install graphifyy) Bash(graphify install)
---

# Iniciar el flujo por etapas en este proyecto

Dejás el proyecto listo para usar los comandos del kit. Se puede correr las veces que haga falta: si las reglas del plugin cambiaron, las actualiza.

La plantilla está al final, en "Plantilla del CLAUDE.md", y tiene dos partes:
- **El bloque de reglas**, entre los marcadores `<!-- vibe:inicio … -->` y `<!-- vibe:fin -->`. Lo mantiene este comando.
- **Las secciones del proyecto**, "Preferencias" y "Stack y comandos". Son del proyecto: una vez creadas, este comando nunca las pisa.

Nombre del proyecto: $ARGUMENTS (si está vacío, usá el nombre de la carpeta).

## Pasos
1. Trabajá en la carpeta raíz del proyecto, la actual. Si existe un `CLAUDE.md` en la raíz, leelo con la herramienta de lectura aunque ya lo tengas en contexto: en el contexto no aparecen los comentarios HTML, y los marcadores del bloque lo son.
2. Según lo que encuentres:
   - **No hay `CLAUDE.md`:** crealo con el título `# {Nombre del proyecto}` seguido de la plantilla completa.
   - **Tiene el bloque `vibe:inicio`:** compará la versión del marcador (`reglas vN`) con la de la plantilla. Si coinciden, no cambies nada. Si no, reemplazá solo lo que está entre los marcadores y contá en 2 o 3 líneas qué cambió.
   - **Tiene el formato del kit anterior** (secciones "Etapas", "Reglas" y "Protocolo de aprobación" sin marcadores): reemplazá esas tres secciones y el párrafo introductorio por el bloque nuevo, y conservá "Preferencias" y "Stack y comandos" tal como están.
   - **Tiene otro contenido:** agregá el bloque al final. Sumá "Preferencias" y "Stack y comandos" solo si no hay secciones con esos nombres.

   Fuera del bloque, no borres ni reescribas nada. La única excepción es sumar líneas: si a "Preferencias" o a "Stack y comandos" les falta alguna que la plantilla tiene (por ejemplo "Estilo de arquitectura" y "Convenciones de código"), agregala sin tocar las demás. Si `docs/03-arquitectura.md` ya existe, completala con lo que dice ese documento; si no lo dice, dejala `_pendiente_` y sugerí definirla con `/cambio`.
3. **Herramientas opcionales: ponytail y Graphify.** Seguí la sección "Herramientas opcionales", más abajo: preguntás cuáles usar en este proyecto (si "Preferencias" no lo dice), anotás la elección y, con el OK del usuario, instalás o activás lo que falte. Si un proyecto dice "no" a ponytail y está activo, lo desactivás solo en ese proyecto.
4. Si en `.claude/skills/` hay copias sueltas del kit (carpetas `relevamiento`, `spec`, `arquitectura`, `tareas`, `implementar`, `verificar`, `entregar`, `estado`, `cambio`, `arreglar` o `prototipo`) o existe `.claude/agents/revisor.md`, avisá que esas copias tienen prioridad sobre los comandos del plugin y ofrecé borrarlas. Borralas solo si el usuario dice que sí.
5. Resumí qué archivo se creó o cambió y qué sigue:
   - Proyecto nuevo o sin documentos en `docs/`: `/relevamiento` seguido de la idea en una frase.
   - Proyecto que ya tiene documentos del flujo: `/estado`.
6. Si el proyecto usa git, sugerí commitear `CLAUDE.md`, pero no lo hagas sin que el usuario lo pida.

## Herramientas opcionales: ponytail y Graphify

Para cada herramienta: averiguá qué quiere el usuario, fijate en qué estado está en esta computadora y en este proyecto, y dejá todo coherente. Nunca instales nada sin que el usuario lo confirme.

### 1. Qué quiere el usuario

- Si la línea de la herramienta en "Preferencias" del `CLAUDE.md` dice "sí" o "no", esa es la elección: no preguntes por ella.
- Hay que preguntar si la línea falta, si dice "sin definir" o si todavía tiene la frase "Si lo usás, cambiá a": esa frase es el valor por defecto de una versión anterior de la plantilla, no una elección del usuario.
- Para las que haya que preguntar, revisá primero el estado (secciones 2 y 3) y después hacé **una sola pregunta** con las dos herramientas (si podés, con AskUserQuestion y selección múltiple). En cada opción indicá si ya está instalada o si se instalaría ahora. Elegir una que falta cuenta como permiso para instalarla.
- Anotá la elección en "Preferencias":
  - `- Ponytail (escribir menos código): sí, modo full.` o `- Ponytail (escribir menos código): no.`
  - `- Graphify (mapa del código): sí.` o `- Graphify (mapa del código): no.`
- Si la línea ya decía "sí" (por ejemplo, porque la dejó otra persona del equipo) y en esta computadora falta instalar algo, preguntá antes de instalar.

### 2. Ponytail

Es un plugin de Claude Code y se activa **por proyecto**, así no corre en los proyectos que dicen "no". La activación queda en `.claude/settings.local.json`, que es personal y no se sube a git.

1. **Estado:** en la raíz del proyecto, `claude plugin list --json`. Está activo en este proyecto si alguna entrada `ponytail@ponytail` tiene `"enabled": true`.
2. **Según la elección:**
   - **Sí y no está activo:**
     - si `ponytail@ponytail` no aparece en la lista: `claude plugin install ponytail --marketplace DietrichGebert/ponytail --scope local` (la primera vez también agrega el marketplace);
     - si aparece pero no está activo: `claude plugin enable ponytail@ponytail --scope local`.
   - **No y está activo** (por ejemplo, porque se instaló para todos los proyectos): `claude plugin disable ponytail@ponytail --scope local`.
   - En los demás casos, no hagas nada.
3. Si cambiaste algo, pedile al usuario que escriba `/reload-plugins`, o que abra una sesión nueva, para que se aplique.
4. Si `node` no está instalado (`command -v node`), avisá que ponytail lo necesita para activarse solo en cada sesión.

### 3. Graphify

Es un programa de la computadora: se instala una vez y sirve para todos los proyectos. Lo que se hace por proyecto es la preparación que describe la regla de Graphify del bloque.

1. **Estado:** `command -v graphify`. Si no aparece, puede estar instalado fuera del PATH: probá `"$(uv tool dir --bin)/graphify" --version` y `pipx list`.
2. **Si el usuario lo quiere y no está instalado**, con su confirmación:
   - con uv (`command -v uv`): `uv tool install graphifyy` (el paquete lleva doble "y");
   - si no hay uv, con pipx (`command -v pipx`): `pipx install graphifyy`;
   - si no hay ninguno de los dos, explicale que Graphify necesita uv y ofrecé instalarlo siguiendo la página oficial, https://docs.astral.sh/uv/getting-started/installation/ (en Mac también sirve `brew install uv`). Si no quiere, dejá la preferencia en "no" y seguí.
3. Después ejecutá `graphify install`, que agrega la skill de Graphify a Claude Code.
4. Si `graphify` no quedó en el PATH, ejecutá `uv tool update-shell` (o `pipx ensurepath`) y, en esta sesión, usá la ruta completa: con uv, `"$(uv tool dir --bin)/graphify"`; con pipx, suele ser `~/.local/bin/graphify`. Avisale al usuario que en una terminal y una sesión nuevas ya va a funcionar `graphify` directamente.
5. Si el proyecto ya tiene código, ofrecé hacer ahora la preparación. En un proyecto nuevo, la hace la Fase 0.
6. No ejecutes `graphify claude install` salvo que el usuario lo pida: guarda en `.claude/settings.json` la ruta de Graphify en esta computadora, y en proyectos en equipo esa ruta no existe en las demás.

### 4. Al final

Contale al usuario, en 2 o 3 líneas, qué quedó instalado, activado o desactivado, y si tiene que escribir `/reload-plugins` o abrir una sesión nueva.

## Plantilla del CLAUDE.md

Texto exacto que va en el `CLAUDE.md`, sin la cerca de código:

````markdown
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
- Nivel técnico del usuario: _sin definir (lo completa `/relevamiento`)_. Adaptá las explicaciones a este nivel.
- Commits automáticos: sí. Si el proyecto usa git, un commit por tarea con formato `tipo(T-xx): resumen` (`feat`, `fix`, `chore`, `test`, `docs`). Cambiá a "no" para commitear a mano.
- Ponytail (escribir menos código): _sin definir (lo pregunta `/iniciar`)_.
- Graphify (mapa del código): _sin definir (lo pregunta `/iniciar`)_.

## Stack y comandos

<!-- Lo completa /arquitectura. -->
- Stack: _pendiente_
- Estilo de arquitectura: _pendiente_
- Convenciones de código: _pendiente_
- Instalar dependencias: _pendiente_
- Ejecutar en desarrollo: _pendiente_
- Tests: _pendiente_
- Lint y formato: _pendiente_
- Build: _pendiente_
````
