---
name: cambio
description: Gestiona un cambio de requisitos o alcance (agregar, quitar o modificar funcionalidad) con análisis de impacto, y actualiza spec, arquitectura y tareas de forma consistente. Usar cuando el usuario pide algo que no está en la spec.
argument-hint: "[descripción del cambio]"
---

# Gestión de cambios

Cambiar de idea es normal; lo que se evita es que el código y los documentos se separen. Este comando no escribe código: actualiza los documentos para que `/implementar` haga el cambio después.

Cambio pedido: $ARGUMENTS

## Pasos
1. Leé `CLAUDE.md`, `docs/02-spec.md`, `docs/03-arquitectura.md` y `docs/04-tareas.md` (los que existan).
2. Si el pedido es ambiguo, hacé hasta 3 preguntas para entenderlo.
3. **Análisis de impacto**, para mostrarle al usuario:
   - Tipo: nuevo, modificación o eliminación.
   - HU, CA y RN nuevos o afectados.
   - Cambios en la arquitectura (datos, API, dependencias), si los hay. Si el cambio suma una integración, elegí el proveedor y la forma de usarlo con la skill del tema: `autenticacion`, `pagos`, `notificaciones`, `archivos`, `busqueda` o `ia`.
   - Si el proyecto usa Graphify: el código afectado, es decir, los archivos y funciones que dependen de lo que cambia, según `graphify affected` (confirmá en el código lo que sea dudoso).
   - Si el proyecto ya está entregado, o el cambio toca datos reales o un contrato que otros usan: aplicá la skill `migraciones` e incluí el respaldo, los pasos y la vuelta atrás.
   - Tareas nuevas, tareas a modificar y tareas ya hechas `[x]` que habría que rehacer.
   - Tamaño estimado (cantidad y tamaño de tareas) y riesgos.
   - Una alternativa más chica, si existe.
4. Esperá la aprobación explícita del usuario. Si no aprueba, no toques ningún archivo.
5. Con la aprobación:
   - Actualizá `docs/02-spec.md` y, si corresponde, `docs/03-arquitectura.md`: subí la versión (1.0 → 1.1, o 2.0 si el cambio es grande), agregá una fila en "Historial de cambios" y actualizá la versión de referencia ("Basada en…", "Basado en…") en el encabezado de los documentos que dependen de ellos.
   - Actualizá `docs/04-tareas.md`: tareas nuevas en la fase que corresponda, con la referencia al cambio (`C-xx`); las tareas hechas que haya que rehacer vuelven a `[ ]` con una nota.
   - Si cambian el stack, el estilo de arquitectura o las convenciones de código, actualizá también "Stack y comandos" en `CLAUDE.md`.
   - Registrá el cambio en `docs/cambios.md` (crealo si no existe): `C-xx`, fecha, pedido, decisión, impacto y documentos tocados.
6. Siguiente paso: `/implementar` con las tareas nuevas.
