---
name: analitica
description: "Medir el uso real: preguntas antes que datos, eventos con nombres consistentes, embudos, privacidad y un tablero simple. Usar al lanzar funciones o cuando hay que decidir con datos (analytics, events, funnels)."
---

# Analítica de producto

**Principio:** medí para responder preguntas concretas, no para juntar todo.

## Cómo

1. **Empezá por las preguntas,** por ejemplo "¿cuántos turnos se reservan online?" o "¿dónde abandonan la reserva?". Cada pregunta define los eventos que hacen falta.
2. **Eventos con nombres consistentes** (`turno_reservado`, `pago_fallido`), con propiedades útiles y un catálogo en `docs/` que explica qué significa cada uno.
3. **Embudos** para los recorridos clave de la spec, con la conversión de cada paso.
4. **Herramienta** según la arquitectura: una respetuosa de la privacidad (por ejemplo Plausible o Umami para el tráfico web, o PostHog para los eventos de producto) o la que pida el negocio.
5. **Privacidad:** los eventos no llevan datos personales, y hay consentimiento donde la ley lo exija (skill `privacidad`).
6. **Los eventos importantes del negocio, desde el servidor,** para que no dependan de que el navegador los bloquee.
7. **Un tablero simple,** con pocos números que se miren de verdad.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Registremos todos los clics, por las dudas." | Mucho ruido, pocas respuestas y más datos personales para proteger. |
| "Lo medimos cuando crezca." | Sin datos desde el principio, no hay con qué comparar. |
| "El correo del usuario en el evento ayuda." | Ayuda a filtrar datos personales; usá un id anónimo. |

## Listo cuando

- [ ] Cada evento responde una pregunta definida y está en el catálogo.
- [ ] Los eventos no llevan datos personales.
- [ ] Hay un tablero con los indicadores clave.
