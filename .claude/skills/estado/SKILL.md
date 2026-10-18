---
name: estado
description: Muestra en qué etapa está el proyecto (documentos, aprobaciones, avance de tareas) y cuál es el siguiente paso. Usar cuando el usuario pregunte dónde estamos, qué falta o qué sigue.
---

# Estado del proyecto

Solo lectura: no modifiques ningún archivo.

1. Leé `CLAUDE.md`. Si no tiene la sección "Flujo por etapas", decí que el proyecto todavía no usa el flujo y que se activa con `/iniciar`, y terminá ahí. Si la tiene, fijate qué documentos existen en `docs/`. De cada uno leé la línea `Estado:` (en la verificación, la línea `Resultado:`).
2. En `docs/04-tareas.md`, contá las tareas por estado (`[ ]`, `[~]`, `[x]`, `[!]`) y por fase.
3. Si el proyecto usa git, mirá los últimos 5 commits y si hay cambios sin commitear.
4. Respondé con esta tabla:

| Etapa | Documento | Estado |
|---|---|---|
| 1 · Relevamiento | 01-relevamiento.md | ✅ Aprobado · 📝 Borrador · ⬜ Sin empezar |
| 2 · Spec | 02-spec.md | |
| 3 · Arquitectura | 03-arquitectura.md | |
| 4 · Tareas | 04-tareas.md | |
| 5 · Implementación | — | x / y tareas · fase actual |
| 6 · Verificación | 05-verificacion.md | APTO / NO APTO / desactualizada |
| 7 · Entrega | 06-entrega.md | |

5. Debajo, en pocas líneas: tareas en curso o bloqueadas, cambios sin commitear, preguntas abiertas de la spec y hallazgos abiertos de la verificación.
6. Cerrá con **el siguiente comando recomendado** y una línea de por qué, usando la primera regla que aplique:
   - Falta un documento de las etapas 1 a 4 → el comando de esa etapa.
   - Hay un documento en BORRADOR → revisarlo y aprobarlo.
   - Hay una tarea en curso `[~]` → `/implementar`, que la retoma desde donde quedó.
   - Hay tareas pendientes → `/implementar`.
   - Todas las tareas hechas y la verificación no existe o es anterior a la última tarea → `/verificar`.
   - Verificación NO APTO → `/implementar` o `/arreglar` sobre las correcciones pendientes.
   - Verificación APTO sin entrega → `/entregar`.
   - Entrega hecha → `/cambio` para la próxima funcionalidad.
