---
name: documentacion
description: "Documentación: README, decisiones de arquitectura (ADR), comentarios del porqué, docs de API y changelog. Usar al decidir algo importante o preparar una entrega."
---

# Documentación y decisiones

**Principio:** documentá el porqué; el qué ya lo dice el código.

## Cómo

1. **Decisiones:** cada decisión importante va como `D-xx` en `docs/03-arquitectura.md`, con el contexto, las opciones que se consideraron, la decisión y sus consecuencias (formato ADR). No se borran: si una decisión cambia, se agrega otra que la reemplaza.
2. **README del proyecto:** qué es, cómo instalarlo y correrlo, cómo correr los tests, la configuración (`.env.example`) y cómo desplegarlo. Probá los comandos tal como quedan escritos.
3. **Comentarios en el código** solo para lo que no es obvio: el porqué de una decisión, un parche para un problema externo o una restricción, con su enlace.
4. **API:** el contrato en la arquitectura, o en un archivo OpenAPI si el proyecto lo usa, con ejemplos.
5. **CHANGELOG por versión**, con las secciones Agregado, Cambiado, Corregido y Eliminado.
6. **Mantenela al día:** si cambia el código, la documentación se actualiza en el mismo commit.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "El código se explica solo." | Explica qué hace, no por qué se eligió hacerlo así. |
| "Lo documento al final." | Al final ya no te acordás de las razones. |
| "Nadie lee la documentación." | La vas a leer vos dentro de seis meses. |

## Listo cuando

- [ ] Las decisiones nuevas están registradas.
- [ ] Con el README se puede instalar y correr el proyecto desde cero.
- [ ] La documentación coincide con el código.
