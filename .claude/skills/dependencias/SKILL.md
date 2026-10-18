---
name: dependencias
description: "Sumar, actualizar y auditar dependencias con criterio: necesidad real, mantenimiento, licencia, lockfile, actualizaciones chicas y frecuentes y saltos mayores con su guía. Usar al instalar o actualizar paquetes (npm, pip)."
---

# Dependencias

**Principio:** cada dependencia es código de otros que pasás a mantener.

## Cómo

1. **Antes de sumar una,** preguntate si lo resuelve la plataforma, la librería estándar o algo que ya está instalado. Con ponytail, ese es su primer escalón.
2. **Si hace falta,** que esté mantenida, que sea conocida, que tenga una licencia compatible (MIT, Apache 2.0 o BSD; ojo con GPL si el código es privado) y un tamaño razonable (skill `fuentes-oficiales`).
3. **Lockfile siempre en el repositorio,** y el CI instala desde él (por ejemplo, `npm ci`).
4. **Actualizaciones chicas y frecuentes,** de a una o por grupos relacionados, con los tests corriendo. Un bot como Dependabot o Renovate ayuda.
5. **Saltos de versión mayor:** leé la guía de migración, hacelos en una tarea aparte y probá bien.
6. **Seguridad:** auditoría en el CI (skill `seguridad`), y atención a los paquetes con nombres parecidos a otros conocidos.
7. **Quitá lo que ya no se usa.**

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Instalo esta librería para una sola función." | Una función se escribe una vez; una dependencia se mantiene para siempre. |
| "Actualizo todo junto una vez por año." | Saltos grandes, roturas grandes, y nadie sabe qué falló. |
| "La versión no importa, uso la última." | Sin lockfile, cada instalación puede traer algo distinto. |

## Listo cuando

- [ ] Cada dependencia nueva está justificada (necesidad, mantenimiento y licencia).
- [ ] El lockfile está en el repositorio y el CI lo usa.
- [ ] La auditoría no tiene vulnerabilidades altas pendientes.
