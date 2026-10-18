---
name: simplificar
description: "Simplificar código sin cambiar su comportamiento: duplicación, código muerto y abstracciones de más, con tests en verde. Usar cuando el código quedó difícil de seguir (refactor)."
---

# Simplificar código

**Principio:** primero que funcione, después que sea simple. Simplificar nunca cambia lo que el código hace.

## Cómo

1. **Asegurate de que hay tests** que cubren el comportamiento actual. Si no los hay, agregalos antes de tocar nada.
2. **Buscá:**
   - duplicación y funciones largas;
   - condicionales muy anidados;
   - parámetros que nadie usa y código muerto;
   - abstracciones con un solo uso;
   - dependencias que se pueden reemplazar por algo nativo.
3. **Un cambio por vez**, corriendo los tests después de cada uno.
4. **No mezcles** simplificación con funcionalidad nueva en el mismo commit. Usá `refactor:` en el mensaje.
5. **Si el proyecto usa ponytail**, se complementan: ponytail evita escribir de más y esta skill limpia lo que ya existe. Claude Code también trae `/simplify`, que revisa el diff con varios agentes.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Ya que estoy, agrego una mejora." | Mezclado no se puede revisar; hacelo en otra tarea. |
| "Esta abstracción la vamos a necesitar." | Cuando la necesites, la agregás; hoy es peso muerto. |
| "No hay tests, pero el cambio es seguro." | Sin tests no sabés si cambió el comportamiento. |

## Listo cuando

- [ ] El comportamiento no cambió: los tests estaban en verde antes y lo siguen estando.
- [ ] Hay menos código, o el que hay es más claro.
- [ ] Los commits de simplificación están separados de los de funcionalidad.
