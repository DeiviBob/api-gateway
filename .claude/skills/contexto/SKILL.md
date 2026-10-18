---
name: contexto
description: "Manejo del contexto: qué leer, cuándo delegar a subagentes, cuándo /clear o /compact y cómo dejar el estado escrito. Usar en sesiones largas o proyectos grandes."
---

# Manejo del contexto

**Principio:** el contexto es limitado. Lo que entra de más tapa lo importante.

## Cómo

1. **Leé lo justo:** el documento de la etapa y la parte del código que toca la tarea. Si alcanza con una búsqueda (`Grep`, `Glob`) o con el grafo de Graphify, no abras archivos enteros.
2. **Delegá la exploración amplia** a un subagente, por ejemplo Explore, y traé solo la conclusión.
3. **Lo que importa entre sesiones se escribe, no se recuerda:**
   - el avance y las notas, en `docs/04-tareas.md`;
   - las decisiones, en `docs/03-arquitectura.md`;
   - las reglas, en `CLAUDE.md`.
4. **Entre etapas o al cambiar de tema**, recomendá `/clear`. Si la sesión es larga y hay que seguir, recomendá `/compact` indicando qué conservar.
5. **Si una skill dejó de cumplirse** después de mucho trabajo, volvé a invocarla: tras una compactación puede quedar solo su comienzo.
6. **Salidas largas** (logs, tests): filtralas, por ejemplo con `tail` o mostrando solo los fallos, o pedile a un subagente que las resuma.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Leo todo el repositorio para entender." | Llenás el contexto antes de empezar; buscá lo que necesitás. |
| "Me acuerdo de lo que hablamos." | Después de `/clear`, o mañana, no. Escribilo en `docs/`. |
| "Sigo en esta sesión, ya tengo todo cargado." | Una sesión llena razona peor; con los documentos se puede empezar limpio. |

## Listo cuando

- [ ] El estado del trabajo está escrito en `docs/` y alcanza para retomar en una sesión nueva.
- [ ] No se cargaron archivos ni salidas enteras sin necesidad.
