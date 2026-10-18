---
name: observabilidad
description: "Logs estructurados, seguimiento de errores, métricas, chequeo de salud y alertas, sin datos sensibles. Usar al preparar producción (logging, monitoring, Sentry)."
---

# Observabilidad

**Principio:** si no podés ver qué pasa en producción, te enterás de los problemas por los usuarios.

## Cómo

1. **Logs estructurados** (JSON o clave-valor) con nivel (error, advertencia, info), fecha, un identificador de la petición y el contexto útil. Nunca contraseñas, tokens ni datos personales.
2. **Errores:** capturá los que no se manejan y mandalos a un servicio de seguimiento, como Sentry, o al menos a los logs con su traza completa.
3. **Chequeo de salud:** un endpoint, por ejemplo `/health`, que indique si la app y sus dependencias principales responden.
4. **Métricas básicas:** peticiones, errores y tiempo de respuesta por endpoint. En los procesos de negocio, lo que importa, por ejemplo turnos creados o pagos rechazados.
5. **Alertas solo para lo que pide una acción**, como una caída o una tasa de errores alta. No para todo.
6. **Un identificador por petición** que pase entre servicios, para seguir un pedido de punta a punta.
7. **Documentá dónde mirar** (cómo ver los logs y los errores) en el README o en `docs/06-entrega.md`.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Pongo console.log y listo." | Sin estructura ni niveles, en producción no se puede buscar nada. |
| "Registro todo por las dudas." | Los logs de más cuestan plata, tapan lo importante y suelen filtrar datos. |
| "Si se cae, los usuarios nos avisan." | Avisan los que se quejan; los demás se van. |

## Listo cuando

- [ ] Los errores de producción quedan registrados con su contexto.
- [ ] Hay un chequeo de salud.
- [ ] Hay alertas para caídas y para tasas de error altas.
- [ ] Los logs no tienen datos sensibles.
