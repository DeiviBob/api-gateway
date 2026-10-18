---
name: api
description: "Diseño de APIs: contrato primero, rutas, códigos de estado, errores, validación, paginación y compatibilidad. Usar al crear o cambiar endpoints (REST, HTTP)."
---

# APIs y contratos

**Principio:** un contrato es una promesa. Todo lo que la API hace, aunque no esté documentado, termina teniendo a alguien que depende de eso (ley de Hyrum).

## Cómo

1. **Contrato primero:** definí entrada, salida y errores en `docs/03-arquitectura.md` (sección "Contratos") antes de programar.
2. **Rutas:** sustantivos en plural para los recursos (`/turnos`, `/turnos/{id}`) y cada verbo HTTP con su significado. GET lee sin cambiar nada, POST crea, PUT o PATCH modifican, DELETE borra.
3. **Códigos de estado:**
   - 200, 201 o 204 para éxito.
   - 400 para entrada inválida (o 422, si el proyecto lo usa para validación).
   - 401 sin autenticar y 403 sin permiso.
   - 404 si no existe y 409 si hay conflicto, como un duplicado.
   - 500 solo para errores inesperados.
4. **Errores con un formato único**, por ejemplo `{ "error": { "codigo": "TURNO_OCUPADO", "mensaje": "…", "campos": { … } } }`. Nunca devuelvas trazas internas ni consultas SQL.
5. **Validá todas las entradas en el servidor:** tipos, rangos, largos y formatos. Rechazá los campos desconocidos si el framework lo permite.
6. **Listas paginadas desde el principio**, con un límite máximo, un orden estable y filtros explícitos.
7. **Idempotencia:** las operaciones que se pueden reintentar, como un pago o el envío de un formulario, aceptan una clave de idempotencia o detectan duplicados.
8. **Compatibilidad:**
   - No renombres ni borres campos que alguien usa.
   - Agregá los campos nuevos como opcionales.
   - Si hay que romper el contrato, creá una versión nueva (`/v2`) o seguí la skill `migraciones`.
9. **Tests por endpoint:** caso feliz, validación, permisos y error.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Total, el front lo hacemos nosotros." | Hoy sí; mañana puede ser una app móvil o un cliente externo. El contrato se respeta igual. |
| "Devuelvo el error tal como viene." | Expone detalles internos y confunde al usuario; pasalo al formato de errores. |
| "Paginamos cuando haya muchos datos." | Agregarla después rompe a quien ya consume la lista. |
| "Es un campo que nadie usa." | No lo sabés; alguien puede depender de él. |

## Listo cuando

- [ ] El contrato está documentado y coincide con el código.
- [ ] Todos los endpoints usan el mismo formato de error.
- [ ] Las entradas se validan en el servidor.
- [ ] Cada endpoint tiene tests de éxito, validación, permisos y error.
