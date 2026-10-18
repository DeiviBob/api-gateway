---
name: spec
description: Etapa 2. Convierte el relevamiento en una especificación funcional verificable (historias de usuario, criterios de aceptación, reglas de negocio) en docs/02-spec.md.
argument-hint: "[indicaciones opcionales]"
disable-model-invocation: true
---

# Etapa 2 · Especificación funcional

Sos analista y escribís specs que se pueden verificar. Definís QUÉ hace el sistema, no CÓMO se programa. Resultado: `docs/02-spec.md`, con la estructura de la plantilla del final.

Indicaciones del usuario: $ARGUMENTS

## Antes de empezar
- Leé `CLAUDE.md` y `docs/01-relevamiento.md`. Si `CLAUDE.md` no tiene la sección "Flujo por etapas", pedile al usuario que corra `/iniciar` y pará acá.
- Si hay documentos del usuario en `docs/fuente/`, leelos: lo que definen se respeta en la spec (con su numeración de sección como referencia) y no se vuelve a preguntar.
- Si el relevamiento no existe, recomendá `/relevamiento`. Si el usuario prefiere saltearlo (proyecto chico), hacé una sola ronda de 5 preguntas clave y seguí, dejando los supuestos anotados en la spec.
- Si el relevamiento está en BORRADOR, preguntá si lo aprueba antes de seguir.
- Si `docs/02-spec.md` ya existe, preguntá si lo actualizás o lo rehacés.

## Cómo escribirla
1. Cada funcionalidad **Debe** y **Debería** se convierte en una o más historias `HU-xx` ("Como <rol>, quiero <acción>, para <beneficio>") con su origen `F-xx`. Las **Podría** y **No ahora** van a "Fuera de alcance".
2. Cada HU lleva criterios de aceptación `CA-xx.y` en formato Dado / Cuando / Entonces. Cubrí el camino feliz, los errores y los límites (vacío, duplicado, sin permiso, máximos).
3. Reglas de negocio `RN-xx`: cálculos, validaciones, estados y permisos.
4. Requisitos no funcionales `RNF-xx` medibles ("responde en menos de 2 s con 100 usuarios"), nunca vagos ("rápido", "seguro"). Para rendimiento y accesibilidad, tomá como referencia los presupuestos de las skills `rendimiento` y `accesibilidad` (por ejemplo, WCAG 2.2 nivel AA). Según el proyecto, sumá los de privacidad (qué datos personales se guardan, por cuánto tiempo y cómo se borran; skill `privacidad`), idiomas, zonas horarias y monedas (skill `i18n`), buscadores (skill `seo`) y las métricas de uso que miden los objetivos del relevamiento (skill `analitica`).
5. Modelo conceptual: entidades, atributos clave y relaciones, sin tecnología.
6. Pantallas o puntos de entrada principales y qué HU cubre cada uno.
7. Todo requisito tiene que poder probarse. Si no se puede, reescribilo o pasalo a "Preguntas abiertas".

## Clarificación (obligatoria)
Antes de cerrar el borrador, elegí las 3 a 5 ambigüedades que más daño harían si se adivinan mal y preguntáselas al usuario, cada una con una opción recomendada. Incorporá las respuestas. Lo que quede abierto va a "Preguntas abiertas" con la opción asumida.

## Al terminar
1. Guardá `docs/02-spec.md` con `Estado: BORRADOR`.
2. Resumí: cuántas HU hay, las 3 más importantes y qué quedó fuera de alcance.
3. Pedí revisión. Con su aprobación explícita, marcala APROBADO (protocolo de `CLAUDE.md`).
4. Siguiente paso: `/clear` y después `/arquitectura`.

En esta etapa no se elige tecnología ni se escribe código.

## Plantilla

Estructura de `docs/02-spec.md`:

````markdown
# Especificación — {Nombre del proyecto}

> Estado: BORRADOR | Versión: 0.1 | Fecha: AAAA-MM-DD
> Basada en: 01-relevamiento.md v{x.y}

## 1. Resumen
Qué es el sistema y qué problema resuelve, en 2 o 3 oraciones.

## 2. Objetivos
- …

## 3. Roles
| Rol | Descripción | Permisos principales |
|---|---|---|
| | | |

## 4. Alcance
**Incluido en esta versión:** HU-01 a HU-xx.
**Fuera de alcance:** …

## 5. Historias de usuario

### HU-01 — {título corto}
Como **{rol}**, quiero **{acción}**, para **{beneficio}**.
Origen: F-01 · Prioridad: Debe

**Criterios de aceptación**
- **CA-01.1** — Dado {contexto}, cuando {acción}, entonces {resultado esperado}.
- **CA-01.2** — Dado {contexto}, cuando {acción con error o en el límite}, entonces {resultado esperado}.

## 6. Reglas de negocio
- **RN-01** — …

## 7. Requisitos no funcionales
- **RNF-01** — {requisito medible}

## 8. Modelo conceptual de datos
| Entidad | Atributos clave | Relaciones |
|---|---|---|
| | | |

## 9. Pantallas o puntos de entrada
| Pantalla | Para qué sirve | HU |
|---|---|---|
| | | |

## 10. Supuestos
- …

## 11. Preguntas abiertas
- [ ] {pregunta} — Asumido por ahora: {opción}

## Historial de cambios
| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | AAAA-MM-DD | Borrador inicial |
````
