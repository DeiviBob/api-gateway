---
name: infraestructura
description: "Dónde y cómo se publica: hosting según el proyecto, entornos separados, dominio y HTTPS, base de datos administrada, infraestructura como código, accesos y costos con alertas. Usar en /arquitectura y al preparar producción (hosting, cloud)."
---

# Infraestructura, hosting y costos

**Principio:** primero lo administrado y simple. Cada pieza de infraestructura que mantenés vos es trabajo para siempre.

## Cómo

1. **Elegí el nivel de hosting según el proyecto** (decisión `D-xx`):
   - plataformas administradas (por ejemplo Vercel, Netlify, Render, Railway o Fly.io) para empezar rápido;
   - servicios de nube (AWS, Google Cloud o Azure) cuando hace falta más control o más escala;
   - un servidor propio solo si hay un motivo claro y alguien que lo mantenga.
2. **Base de datos administrada,** con respaldos automáticos (skill `respaldos`).
3. **Entornos separados** (desarrollo, staging si existe y producción), con sus propios datos y credenciales.
4. **Dominio y DNS en una cuenta del negocio,** con HTTPS automático y redirección de HTTP a HTTPS.
5. **Infraestructura como código** cuando crece (por ejemplo, Terraform o la configuración de la plataforma), para poder recrearla.
6. **Costos:** estimalos antes de elegir (incluido el tráfico, la base de datos y los servicios pagos como IA o correo), configurá alertas de presupuesto en cada proveedor y revisá la primera factura.
7. **Accesos:** cuentas del negocio, no personales, con 2FA y una lista de quién tiene acceso a qué.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Pongo un servidor y lo configuro a mano." | Nadie se acuerda cómo, y el día que se rompe no se puede recrear. |
| "El dominio lo registro con mi cuenta personal." | El día que te vas, el negocio pierde su dominio. |
| "Los costos los vemos con la primera factura." | La primera factura puede ser la sorpresa; poné alertas antes. |

## Listo cuando

- [ ] El hosting y la base de datos están elegidos y justificados.
- [ ] Hay HTTPS, entornos separados y accesos con cuentas del negocio.
- [ ] Hay una estimación de costos y alertas de presupuesto.
