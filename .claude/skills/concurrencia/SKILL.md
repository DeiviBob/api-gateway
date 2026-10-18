---
name: concurrencia
description: "Evitar condiciones de carrera y duplicados: restricciones únicas, transacciones, bloqueos, control optimista e idempotencia. Usar en reservas, stock, pagos, saldos o contadores (race condition, locking)."
---

# Concurrencia y condiciones de carrera

**Principio:** si dos personas pueden hacer lo mismo al mismo tiempo, alguna vez lo van a hacer.

## Cómo

1. **Identificá los recursos que se disputan:** un turno, el stock, un saldo, un contador o un número correlativo.
2. **Dejá que la base proteja:** una restricción `UNIQUE` (por ejemplo, profesional + fecha + hora) impide el turno doble aunque el código falle.
3. **Leé y escribí en la misma transacción** cuando la decisión depende de lo leído, con el bloqueo adecuado (por ejemplo, `SELECT … FOR UPDATE`).
4. **Control optimista para las ediciones:** una columna de versión; si el registro cambió desde que se leyó, se rechaza el cambio y se avisa.
5. **Idempotencia:** las operaciones que se pueden reintentar (pagos, webhooks, formularios) llevan una clave de idempotencia o detectan duplicados.
6. **En la interfaz,** evitá el doble clic deshabilitando el botón mientras se procesa, pero nunca confíes solo en eso.
7. **Probalo:** un test que dispara dos pedidos simultáneos y comprueba que solo uno gana.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es muy improbable que pase." | Con suficientes usuarios, lo improbable pasa todos los días. |
| "Primero consulto si está libre y después guardo." | Entre una cosa y la otra, otro pedido puede ganarte. |
| "Deshabilito el botón y listo." | El botón no protege de dos pestañas ni de un reintento de la red. |

## Listo cuando

- [ ] Los recursos que se disputan están protegidos en la base (restricción, transacción o bloqueo).
- [ ] Las operaciones que se reintentan son idempotentes.
- [ ] El caso crítico tiene un test con pedidos simultáneos.
