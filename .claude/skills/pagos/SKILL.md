---
name: pagos
description: "Cobros con un proveedor de pagos: checkout del proveedor, webhooks firmados e idempotentes, montos en enteros, modo de prueba y nunca guardar datos de tarjeta. Usar al integrar pagos o suscripciones (Stripe, Mercado Pago)."
---

# Pagos

**Principio:** el dinero no se toca a mano. El proveedor procesa la tarjeta y tu sistema reacciona a sus confirmaciones.

## Cómo

1. **Elegí un proveedor** que opere en el país del negocio y con la moneda que necesitás (por ejemplo Stripe, Mercado Pago, PayPal o uno local). Es una decisión `D-xx` de `/arquitectura`.
2. **Usá el checkout o los componentes del proveedor:** así los datos de tarjeta nunca pasan por tu servidor y cumplir con PCI es mucho más simple. Nunca guardes números de tarjeta.
3. **El pago se confirma por webhook,** no por la vuelta del navegador. Verificá la firma del webhook, respondé rápido y procesá en segundo plano lo que sea pesado.
4. **Idempotencia:** el mismo evento puede llegar dos veces. Guardá su id y no lo proceses de nuevo (skill `concurrencia`).
5. **Montos en enteros** en la unidad mínima de la moneda, siempre con la moneda explícita (skill `datos`).
6. **Estados claros del pedido** (pendiente, pagado, fallido, reembolsado), que cambian solo por eventos del proveedor.
7. **Modo de prueba** con las tarjetas de prueba del proveedor, y tests de los webhooks con eventos simulados.
8. **Reembolsos, contracargos y facturación,** según lo que pidan la spec y la ley del país.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo marco como pagado cuando vuelve del checkout." | El usuario puede cerrar la pestaña o falsear la vuelta; confiá en el webhook firmado. |
| "Guardo la tarjeta para cobrar más fácil la próxima vez." | Eso lo hace el proveedor con sus clientes y métodos guardados; vos no. |
| "Uso float para los montos." | Los redondeos terminan en reclamos; usá enteros. |

## Listo cuando

- [ ] Ningún dato de tarjeta pasa por el servidor propio.
- [ ] Los webhooks verifican la firma y son idempotentes.
- [ ] Se probaron en modo de prueba el pago exitoso, el fallido y el reembolso.
