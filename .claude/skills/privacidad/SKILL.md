---
name: privacidad
description: "Datos personales con cuidado: recolectar lo mínimo, finalidad y consentimiento, acceso restringido, retención y borrado, derechos de las personas y ley de cada país. Usar cuando la app guarda datos de personas (privacy, GDPR)."
---

# Privacidad y datos personales

**Principio:** los datos personales son de las personas; la app solo los cuida mientras los necesita.

## Cómo

1. **Inventario:** qué datos personales se guardan (nombre, teléfono, correo, documentos, salud, ubicación), para qué y dónde.
2. **Lo mínimo necesario:** si un dato no tiene una finalidad clara en la spec, no se pide.
3. **Aviso y consentimiento:** una política de privacidad clara, y consentimiento explícito para lo que no hace falta para dar el servicio (marketing, analítica no esencial).
4. **Acceso restringido** por rol, con registro de quién accede a los datos sensibles (skill `autenticacion`).
5. **Protección:** cifrado en tránsito y, para los datos sensibles, también al guardarlos. Nunca en logs, eventos de analítica ni prompts de IA sin necesidad (skills `seguridad`, `analitica` e `ia`).
6. **Retención y borrado:** cuánto tiempo se guarda cada dato, y un proceso para borrarlo o anonimizarlo, incluidos los respaldos.
7. **Derechos de las personas:** poder ver, corregir, exportar y pedir el borrado de sus datos.
8. **Ley aplicable:** revisá la ley de protección de datos de los países donde opera la app (por ejemplo, el RGPD si hay usuarios en Europa) y, ante dudas, consultá con un profesional.
9. **Proveedores:** anotá qué terceros reciben datos (hosting, correo, analítica, IA) y en qué país están.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Pedimos el documento por las dudas." | "Por las dudas" es un dato más para proteger, y que puede filtrarse. |
| "Guardamos todo para siempre." | Más datos guardados significan más riesgo y más obligaciones. |
| "Es una app chica, la ley no aplica." | Muchas leyes aplican por el tipo de dato, no por el tamaño de la app. |

## Listo cuando

- [ ] Hay un inventario de los datos personales y de su finalidad.
- [ ] Hay política de privacidad, y consentimiento donde corresponde.
- [ ] La retención está definida y hay un proceso de borrado y de exportación.
