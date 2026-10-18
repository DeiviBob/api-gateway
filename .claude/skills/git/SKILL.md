---
name: git
description: "Git ordenado: commits chicos y claros, ramas, pull requests, versiones semver y nada de secretos en el repositorio. Usar al commitear, crear PRs o versionar."
---

# Git y versionado

**Principio:** el historial es documentación. Cada commit tendría que poder entenderse y revertirse solo.

## Cómo

1. **Un commit por unidad de trabajo** (en este flujo, uno por tarea), que compile y pase los tests.
2. **Mensajes con el formato del proyecto**, por ejemplo `feat(T-07): permitir cancelar turnos`. Tipos: `feat`, `fix`, `refactor`, `test`, `docs` y `chore`.
3. **Ramas cortas** que salen de la rama principal, integradas seguido para evitar conflictos grandes.
4. **Pull requests chicos**, con una descripción (qué cambia, por qué y cómo probarlo) y la referencia a la tarea o la historia de usuario.
5. **`.gitignore`** con dependencias, compilados, `.env`, logs y carpetas de herramientas, como `graphify-out/`.
6. **Versiones con etiquetas semver** (`v1.2.0`): sube el número mayor si rompe la compatibilidad, el menor si agrega funciones y el último si solo corrige.
7. **Nunca reescribas historia compartida** (`push --force` sobre la rama principal o sobre ramas de otros) sin acordarlo antes.
8. **Conflictos:** resolvelos entendiendo los dos cambios y corré los tests después.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Hago un solo commit grande al final." | Si algo se rompe, no hay forma de saber qué fue ni de volver atrás solo una parte. |
| "El mensaje da igual." | Dentro de tres meses es lo único que explica por qué se hizo. |
| "Subo el .env un ratito." | Queda en el historial para siempre, y hay que rotar las claves. |

## Listo cuando

- [ ] Los commits son chicos, con mensajes claros, y cada uno pasa los tests.
- [ ] No hay secretos ni archivos generados en el repositorio.
- [ ] Cada versión tiene su etiqueta.
