---
name: incidentes
description: "Qué hacer cuando producción falla: medir el impacto, estabilizar volviendo atrás antes que arreglar en caliente, comunicar, corregir con test y una revisión sin culpables. Usar ante caídas o errores masivos (incident, postmortem)."
---

# Incidentes en producción

**Principio:** primero se recupera el servicio; después se entiende por qué cayó.

## Cómo

1. **Confirmá el impacto:** qué no funciona, a quiénes afecta y desde cuándo, mirando logs, errores y métricas (skill `observabilidad`).
2. **Estabilizá:** volver a la versión anterior, apagar una feature flag o sumar recursos suele ser más rápido y más seguro que arreglar en caliente (skill `lanzamiento`). Cualquier acción sobre producción o sobre los datos, con confirmación del usuario.
3. **Comunicá** a los usuarios afectados y al equipo qué pasa y cuándo vas a volver a informar.
4. **Registrá la línea de tiempo mientras pasa:** qué se vio, qué se hizo y a qué hora.
5. **Corregí la causa con `/arreglar`** (skill `depurar`), con un test que la cubra.
6. **Revisión posterior sin culpables:** qué pasó, por qué no se detectó antes y qué se cambia (alertas, tests, procesos). Las acciones se cargan como tareas.
7. **Si se expusieron datos personales,** avisale al usuario: puede haber obligación legal de notificar (skill `privacidad`).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo arreglo rápido directo en producción." | Bajo presión se rompe más; volvé atrás y arreglá con calma. |
| "Ya volvió a andar, sigamos." | Si no sabés por qué cayó, va a volver a caer. |
| "¿De quién fue la culpa?" | Lo útil es qué falló en el sistema, no quién. |

## Listo cuando

- [ ] El servicio está estable y los afectados recibieron información.
- [ ] La causa está corregida y cubierta con un test.
- [ ] Hay una revisión escrita, con acciones concretas cargadas como tareas.
