---
name: ia
description: "Sumar funciones con modelos de IA: llamadas desde el servidor, prompts versionados, salida estructurada validada, costos, evaluación con ejemplos y defensa contra inyección de prompts. Usar al integrar LLMs o RAG (AI, LLM)."
---

# Integrar inteligencia artificial

**Principio:** un modelo de IA es una dependencia que a veces se equivoca. Diseñá para eso.

## Cómo

1. **Llamadas siempre desde el servidor:** la clave de la API nunca va al navegador ni a la app móvil.
2. **Prompts en archivos versionados,** no escondidos en el código, con el formato de salida especificado.
3. **Salida estructurada** (JSON con un esquema) cuando el resultado lo usa el código, y validala (skill `tipos`). Si no valida, reintentá una vez o usá un valor por defecto.
4. **Costos:**
   - elegí el modelo más chico que alcance;
   - limitá los tokens de salida;
   - usá la caché de prompts si el proveedor la ofrece;
   - poné límites por usuario y una alerta de gasto.
5. **Latencia:** streaming para las respuestas largas en pantalla, y segundo plano para las tareas largas.
6. **Evaluación:** un conjunto de ejemplos con la respuesta esperada, para medir antes y después de cambiar el prompt o el modelo.
7. **Seguridad:**
   - tratá lo que escribe el usuario, y los documentos que le pasás al modelo, como datos y no como instrucciones;
   - no le des al modelo acciones peligrosas sin una confirmación;
   - no le mandes datos personales de más (skill `privacidad`).
8. **Responder con tus documentos (RAG):** dividí los documentos en fragmentos, buscá los relevantes (por significado o por texto) y citá la fuente en la respuesta.
9. **Fallas del proveedor:** timeout, reintento con límite y un mensaje claro (skill `errores`).
10. **Si usás la API de Claude,** Claude Code trae la skill `/claude-api` con la referencia actualizada.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Llamo a la API desde el front, es más rápido." | Tu clave queda pública y otros la usan. |
| "El modelo siempre devuelve JSON válido." | Casi siempre; validalo. |
| "Cambié el prompt y ahora se ve mejor." | Sin ejemplos de evaluación, no sabés qué rompiste. |

## Listo cuando

- [ ] La clave está solo en el servidor.
- [ ] La salida se valida y hay un plan para cuando no valida.
- [ ] Hay límites de costo y un conjunto de ejemplos de evaluación.
