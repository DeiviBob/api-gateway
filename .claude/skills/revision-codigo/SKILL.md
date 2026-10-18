---
name: revision-codigo
description: "Revisión de código en cinco ejes (corrección, legibilidad, diseño, seguridad, tests) y cómo responder a una revisión. Usar al revisar un diff o un PR (code review)."
---

# Revisión de código

**Principio:** revisar es buscar problemas, no aprobar. Lo que está bien no hace falta comentarlo.

## Cómo

1. **Entendé el propósito:** qué tarea y qué criterios de aceptación cubre el cambio.
2. **Mirá el diff completo** (`git diff`), no solo los archivos que parecen importantes.
3. **Revisá en cinco ejes:**
   - **Corrección:** ¿hace lo que dice la spec? Casos borde, nulos, errores y concurrencia.
   - **Legibilidad:** nombres claros, funciones cortas, sin código muerto ni comentarios que repiten el código, según las convenciones de código de `docs/03-arquitectura.md` (skill `codigo-limpio`).
   - **Diseño:** respeta el estilo de arquitectura y sus reglas de dependencia, no duplica algo que ya existe y la abstracción es la justa (skills `estilos-arquitectura` y `diseno-modulos`).
   - **Seguridad:** entradas validadas, permisos, secretos e inyección (skill `seguridad`).
   - **Tests:** prueban los criterios de aceptación y fallarían si el código se rompe.
4. **Tamaño:** cuanto más chico el cambio, mejor revisado queda. Si pasa de unas 400 líneas, sugerí partirlo.
5. **Hallazgos:** cada uno con severidad (Crítico, Alto, Medio o Bajo), archivo y línea, el problema, por qué importa y una corrección concreta.

## Cuando recibís una revisión

1. **Leé cada hallazgo y comprobalo** en el código antes de aceptarlo: un revisor también se equivoca.
2. **Si es correcto,** corregilo de a uno y corré los tests después de cada corrección.
3. **Si no estás de acuerdo,** respondé con evidencia (un test, la spec, la documentación), no con opiniones.
4. **Si no se entiende,** preguntá antes de cambiar nada.
5. **No apliques cambios que contradicen la spec o la arquitectura aprobadas:** eso se resuelve con `/cambio`.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es un cambio chico, no hace falta revisarlo." | Los cambios chicos rompen cosas grandes, y revisarlos lleva poco. |
| "Lo escribió Claude, debe estar bien." | Por eso mismo hay que revisarlo. |
| "Los tests pasan." | Revisá si los tests prueban lo correcto. |

## Listo cuando

- [ ] Se revisó el diff completo en los cinco ejes.
- [ ] Cada hallazgo tiene severidad, ubicación y propuesta.
- [ ] Los hallazgos Críticos y Altos se corrigieron o quedaron registrados.
