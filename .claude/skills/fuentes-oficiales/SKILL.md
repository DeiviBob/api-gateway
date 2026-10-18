---
name: fuentes-oficiales
description: "Usar librerías, APIs y comandos según su documentación oficial para la versión instalada, no de memoria. Usar al sumar dependencias o ante dudas de uso (docs, SDK)."
---

# Basarse en la documentación oficial

**Principio:** la memoria de un modelo envejece y mezcla versiones. La documentación de la versión instalada no.

## Cómo

1. **Fijate la versión** que usa el proyecto, en el archivo de dependencias o en el lockfile.
2. **Buscá en la documentación oficial de esa versión:** la guía, la referencia de la API y las notas de migración.
   - Si en la sesión hay búsqueda web o un servidor MCP de documentación, usalos.
   - Si no, leé los tipos o el código de la dependencia instalada (por ejemplo, en `node_modules` o en el paquete de Python).
3. **Usá el patrón recomendado** por la documentación, no el de un artículo de hace años.
4. **Si algo no está documentado**, decilo y elegí la alternativa que sí lo está.
5. **Dejá la referencia:** en un comentario si el uso no es obvio, o como decisión en `docs/03-arquitectura.md`.
6. **Antes de sumar una dependencia nueva**, comprobá que esté mantenida (versiones y respuestas recientes), su licencia y su tamaño. Preferí lo que ya está instalado o lo nativo de la plataforma.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Sé cómo se usa." | Sabés cómo se usaba. Verificarlo lleva un minuto; depurar una API inventada, una hora. |
| "Si no anda, pruebo de otra forma." | Probar a ciegas deja código que funciona de casualidad. |
| "La documentación es muy larga." | Leé solo la sección de la función que vas a usar. |

## Listo cuando

- [ ] Cada uso nuevo de una librería o API coincide con la documentación de la versión instalada.
- [ ] Cada dependencia nueva está justificada (mantenimiento, licencia y tamaño).
- [ ] Las decisiones quedaron registradas.
