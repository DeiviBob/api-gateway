---
name: paralelo
description: "Hacer tareas independientes en paralelo con subagentes o git worktrees: encargos autosuficientes, sin pisarse archivos, integrando y verificando al final. Usar con tareas marcadas [P] o búsquedas amplias (parallel, worktrees)."
---

# Trabajo en paralelo

**Principio:** en paralelo, solo lo que es independiente de verdad. La integración final es parte del trabajo.

## Cómo

1. **Candidatas:** las tareas marcadas `[P]` en `docs/04-tareas.md`, las investigaciones amplias y las revisiones independientes.
2. **Independencia real:** que no toquen los mismos archivos ni dependan una de otra. Si dudás, hacelas en serie.
3. **Un encargo autosuficiente para cada una:** qué hacer, la tarea `T-xx`, sus criterios de aceptación, los archivos que puede tocar y cómo se verifica. El subagente no ve esta conversación.
4. **Aislamiento para los cambios de código:** una copia de trabajo (worktree) por tarea, con subagentes aislados en un worktree, o `/batch` para cambios grandes y repetitivos.
5. **Integración de a una:** después de cada integración, corré la suite completa, y resolvé los conflictos entendiendo los dos cambios.
6. **Revisión:** cada resultado se revisa como cualquier otra tarea (skill `revision-codigo`).
7. **Pocas a la vez:** entre dos y cuatro tareas en paralelo suele ser el máximo útil; más que eso genera conflictos y costo.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lanzo todo en paralelo, es más rápido." | Si comparten archivos, el tiempo se va en resolver conflictos. |
| "El subagente ya sabe el contexto." | Empieza de cero; si no le das el contexto, inventa. |
| "Cada parte pasó sus tests." | Juntas pueden fallar; la suite completa va después de integrar. |

## Listo cuando

- [ ] Solo corrieron en paralelo tareas sin archivos ni dependencias en común.
- [ ] Cada resultado se integró y se revisó, y la suite completa pasa.
