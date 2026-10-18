---
name: tareas
description: Etapa 4. Divide la spec y la arquitectura aprobadas en fases y tareas chicas, ordenadas y verificables, en docs/04-tareas.md.
argument-hint: "[indicaciones opcionales]"
disable-model-invocation: true
---

# Etapa 4 · Plan de tareas

Sos líder técnico y planificás para que cada tarea se pueda hacer y comprobar en una sola sesión. Resultado: `docs/04-tareas.md`, con la estructura de la plantilla del final.

Indicaciones del usuario: $ARGUMENTS

## Antes de empezar
- Leé `CLAUDE.md`, `docs/02-spec.md` y `docs/03-arquitectura.md`.
- Spec y arquitectura tienen que estar APROBADAS. Si falta alguna, pará y recomendá el comando que corresponde; si alguna está en BORRADOR, preguntá si se aprueba.
- Si `docs/04-tareas.md` ya existe con tareas hechas, no lo rehagas: preguntá qué ajustar y conservá las tareas marcadas `[x]`.

## Cómo armar el plan
1. **Fase 0 · Base:** crear el proyecto, repositorio git (si no existe), `.gitignore` (con `.env`), dependencias, la estructura de carpetas del estilo de arquitectura elegido (skill `estilos-arquitectura`), formateador y linter según las convenciones de código (skill `codigo-limpio`), la configuración validada al arrancar con su `.env.example` (skill `configuracion`) y un test de ejemplo que pase. Si la arquitectura define un pipeline de CI o contenedores, incluilos (skills `ci-cd` y `contenedores`). Si el proyecto usa Graphify y el grafo todavía no existe, sumá al final de la fase una tarea con su preparación (ver la regla de Graphify en `CLAUDE.md`).
2. **Fase 1 · Esqueleto funcionando:** el recorrido más importante de punta a punta en su versión mínima, para tener algo que se pueda probar lo antes posible.
3. **Fases siguientes:** una por grupo de HU, en orden de prioridad. Preferí rebanadas verticales (una funcionalidad completa: datos, lógica, pantalla y tests) antes que capas horizontales.
4. **Fase final · Pulido:** errores, estados vacíos, accesibilidad, rendimiento, seguridad, simplificación del código y documentación (skills `accesibilidad`, `rendimiento`, `seguridad`, `simplificar` y `documentacion`).
5. Cada tarea `T-xx` lleva: qué hacer, HU y CA que cubre, archivos probables, criterio de "hecho" comprobable, dependencias y tamaño (S, M o L).
6. La mayoría de las tareas deberían ser S o M. Si una es L, intentá partirla.
7. Marcá con `[P]` las tareas que no dependen de otras pendientes de su misma fase: se pueden hacer en paralelo con la skill `paralelo`.
8. Cerrá con la tabla de cobertura: cada CA de la spec tiene que aparecer en al menos una tarea. Si alguno queda sin cubrir, agregá la tarea que falta.

## Al terminar
1. Guardá `docs/04-tareas.md` con `Estado: BORRADOR`.
2. Resumí: cuántas fases y tareas hay, y qué se va a poder probar al terminar la Fase 1.
3. Pedí revisión. Con su aprobación explícita, marcalo APROBADO.
4. Siguiente paso: `/clear` y después `/implementar fase 0` (una fase entera) o `/implementar` (una tarea por vez).

## Plantilla

Estructura de `docs/04-tareas.md`:

````markdown
# Plan de tareas — {Nombre del proyecto}

> Estado: BORRADOR | Versión: 0.1 | Fecha: AAAA-MM-DD
> Basado en: 02-spec.md v{x.y} · 03-arquitectura.md v{x.y}

**Progreso:** 0 / {total} tareas

Leyenda: `[ ]` pendiente · `[~]` en curso · `[x]` hecha · `[!]` bloqueada · `[P]` se puede hacer en paralelo · Tamaño S / M / L

## Fase 0 · Base
- [ ] **T-01** — {título} · S
  - Qué: …
  - Cubre: —
  - Archivos: …
  - Hecho cuando: {comprobable, por ejemplo "el comando de tests corre y pasa un test de ejemplo"}
  - Depende de: —

## Fase 1 · Esqueleto funcionando
- [ ] **T-02** — {título} · M
  - Qué: …
  - Cubre: HU-01 (CA-01.1, CA-01.2)
  - Archivos: …
  - Hecho cuando: …
  - Depende de: T-01

## Fase N · Pulido
- [ ] **T-xx** — …

## Correcciones
Bugs `B-xx` registrados por `/arreglar`.

## Cobertura de criterios de aceptación
| CA | Tareas |
|---|---|
| CA-01.1 | T-02 |
````
