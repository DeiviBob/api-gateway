---
name: errores
description: "Manejo de errores: validar en los bordes, errores con código, mensajes útiles al usuario, timeouts, reintentos con espera y nunca silenciar fallas. Usar al llamar servicios externos o escribir flujos que pueden fallar (error handling)."
---

# Manejo de errores

**Principio:** un error tiene que verse, entenderse y, si se puede, recuperarse. Nunca desaparecer.

## Cómo

1. **Distinguí dos tipos de error:**
   - **esperables** (validación, no encontrado, sin permiso, conflicto): se informan al usuario;
   - **inesperados** (bugs, caídas): se registran con detalle y el usuario ve un mensaje genérico.
2. **Validá en los bordes** (formularios, API, archivos) y rechazá temprano con mensajes claros.
3. **Errores con código** (`TURNO_OCUPADO`), no solo con texto, para poder manejarlos y traducirlos.
4. **Nunca silencies:** nada de `catch` vacíos. Si atrapás un error, hacé algo con él: reintentar, convertirlo o registrarlo y propagarlo.
5. **Mensajes al usuario:** qué pasó y qué puede hacer, sin detalles técnicos. El detalle va al log (skill `observabilidad`).
6. **Servicios externos:** siempre con timeout. Reintentá solo los errores transitorios, con una espera que crece y un máximo, y solo si la operación se puede repetir sin duplicar nada.
7. **Degradación:** si falla algo secundario (por ejemplo, el envío de un recordatorio), el flujo principal sigue y lo pendiente se reintenta en segundo plano (skill `segundo-plano`).
8. **Probá los caminos de error** con tests (skill `tdd`).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Un try/catch general y listo." | Atrapa todo y no maneja nada; capturá lo que sabés manejar. |
| "Ese servicio nunca falla." | Todos fallan; la pregunta es qué hace tu app cuando pasa. |
| "Muestro el error tal cual viene." | Confunde al usuario y expone detalles internos. |

## Listo cuando

- [ ] No hay errores silenciados.
- [ ] Las llamadas externas tienen timeout y reintentos con límite.
- [ ] El usuario ve mensajes útiles y el log guarda el detalle.
- [ ] Los caminos de error tienen tests.
