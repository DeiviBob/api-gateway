---
name: notificaciones
description: "Correos, push, SMS o WhatsApp: proveedor transaccional, SPF/DKIM/DMARC, plantillas, envío en segundo plano sin duplicados, preferencias y bajas. Usar al mandar avisos, recordatorios o correos (email, push, WhatsApp)."
---

# Correos y notificaciones

**Principio:** una notificación que no llega, llega tarde o llega diez veces es peor que ninguna.

## Cómo

1. **Correo:** usá un proveedor transaccional (por ejemplo Resend, Postmark, SendGrid o Amazon SES) y configurá SPF, DKIM y DMARC en el dominio para no caer en spam.
2. **Envío siempre en segundo plano,** con reintentos (skill `segundo-plano`): la acción del usuario no espera al proveedor.
3. **Plantillas** con texto plano además de HTML, probadas en los clientes de correo más comunes y en el celular.
4. **WhatsApp, SMS y push:** a través del proveedor o la API oficial (por ejemplo, la API de WhatsApp Business), respetando sus reglas de plantillas aprobadas y de consentimiento.
5. **Preferencias y bajas:** el usuario elige qué recibe, y los mensajes que no son transaccionales llevan un enlace para darse de baja.
6. **Sin duplicados:** un recordatorio se envía una sola vez aunque el proceso se reintente; guardá lo que ya se envió.
7. **Horarios** en la zona horaria del destinatario (skill `i18n`).
8. **Registro de envíos y fallos,** para poder responder "¿me llegó?".
9. **En desarrollo, nunca a personas reales:** usá un buzón de prueba o el modo sandbox del proveedor.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo mando desde Gmail por SMTP." | Límites bajos, spam y una cuenta personal atada a producción. |
| "Lo envío dentro del pedido, tarda un segundo." | Hasta que el proveedor tarda 30 segundos o falla y el usuario ve un error. |
| "Le mando a todos, después vemos las bajas." | Además de molesto, puede ser ilegal, y te bloquean el dominio. |

## Listo cuando

- [ ] El dominio tiene SPF, DKIM y DMARC.
- [ ] Los envíos son en segundo plano, con reintentos y sin duplicados.
- [ ] El usuario puede elegir qué recibe y darse de baja.
