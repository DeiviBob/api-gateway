---
name: crear-skill
description: "Crear una skill nueva, para el plugin vibe o para un solo proyecto, con el formato del kit: descripción que la active bien, pasos, excusas que no valen y criterio de listo. Usar para ampliar el kit (skill authoring)."
---

# Crear una skill nueva

**Principio:** una skill es un procedimiento con un resultado que se puede comprobar, no un ensayo.

## Cómo

1. **Confirmá que hace falta:** si el tema entra en una skill que ya existe, ampliá esa.
2. **Preguntá dónde va a vivir,** si no está claro, y creá ahí la carpeta con un `SKILL.md`. Nombre corto, en español, sin acentos y con guiones.
   - **Para todos tus proyectos:** `plugins/vibe/skills/<nombre>/`, en la carpeta o el repositorio del plugin (no en la copia instalada, que se pisa al actualizar). Si no estás en esa carpeta, pedí la ruta.
   - **Para un solo proyecto** (por ejemplo, la API interna de un cliente): `.claude/skills/<nombre>/` del proyecto, que se comparte con el equipo por git.
3. **Frontmatter:** `name` y una `description` de una o dos frases (hasta unos 200 caracteres, entre comillas) que diga qué hace y cuándo usarla, con lo principal primero.
4. **Cuerpo con la estructura de las demás:**
   - título y el principio en una línea;
   - "Cómo", con pasos numerados;
   - "Excusas que no valen", en una tabla de al menos tres filas;
   - "Listo cuando", con casillas.
5. **Todo dentro del `SKILL.md`:** checklists, plantillas y ejemplos van en secciones al final, no en archivos aparte. La carpeta de una skill instalada queda fuera del proyecto, y leer un archivo de ahí le pide permiso al usuario cada vez.
6. **Conectala:** en el plugin, mencionala en la etapa que la usa (por ejemplo `/implementar` o `/verificar`) y sumala a la tabla de "Skills técnicas" del README; en un proyecto, nombrala en su `CLAUDE.md`, fuera del bloque de `/iniciar`.
7. **Validá** con `claude plugin validate .` desde la carpeta del plugin (o `claude plugin validate .claude/skills` en el proyecto), y probala con un pedido que la active y otro que no.
8. **Si querés medir qué tan bien se activa,** `claude plugin eval` corre casos de prueba contra el plugin y compara con y sin él.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Hago la descripción larga para que se active siempre." | Ocupa contexto en cada sesión y se activa cuando no debe. |
| "La tabla de excusas no hace falta." | Es lo que evita que Claude se saltee los pasos. |
| "La pruebo cuando la necesite." | Si no se activa, no te vas a enterar. |

## Listo cuando

- [ ] La skill sigue la estructura común y pasa la validación.
- [ ] Está enlazada desde una etapa y el README (en el plugin) o desde el `CLAUDE.md` (en un proyecto).
- [ ] Se probó que se activa cuando corresponde.
