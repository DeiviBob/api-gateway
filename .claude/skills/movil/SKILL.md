---
name: movil
description: "Apps para celular: elegir entre web responsive, PWA, multiplataforma (React Native, Flutter) o nativa; permisos, uso sin conexión, push y publicación en tiendas. Usar si la app se usa o instala en el celular (mobile)."
---

# Apps móviles

**Principio:** elegí la opción más simple que cubra lo que el celular realmente tiene que hacer.

## Opciones

| Opción | Conviene cuando |
|---|---|
| Web responsive | Alcanza con usarla desde el navegador del celular. |
| PWA (web instalable) | Querés un ícono en la pantalla de inicio, algo de funcionamiento sin conexión y notificaciones, sin pasar por las tiendas. |
| Multiplataforma (React Native con Expo, o Flutter) | Necesitás estar en las tiendas o usar funciones del teléfono (cámara, ubicación en segundo plano) con un solo código. |
| Nativa (Swift, Kotlin) | Hace falta un rendimiento o una integración con el sistema muy específicos. |

## Cómo

1. **Decidí la opción en `/arquitectura`** según la spec, como decisión `D-xx`.
2. **Diseñá primero para pantalla chica** y uso con el pulgar (skill `frontend`).
3. **Sin conexión:** definí qué tiene que funcionar sin red, cómo se sincroniza después y qué pasa con los conflictos.
4. **Permisos:** pedilos en el momento en que se usan, explicando para qué, y manejá el "no".
5. **Notificaciones push** con consentimiento (skill `notificaciones`).
6. **Rendimiento** en teléfonos de gama media y con redes lentas (skill `rendimiento`).
7. **Publicación en tiendas:** cuentas de desarrollador, política de privacidad, capturas y tiempos de revisión. Para las versiones siguientes, actualizaciones remotas si la herramienta las ofrece (por ejemplo, EAS Update en Expo).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Hagamos apps nativas para iOS y Android." | Son dos códigos y dos equipos, para algo que quizás resuelve una PWA. |
| "Que funcione sin conexión", sin definir qué. | Sin reglas de sincronización, aparecen datos pisados. |
| "Pido todos los permisos al abrir la app." | La gente dice que no y no vuelve. |

## Listo cuando

- [ ] La opción móvil está elegida y justificada.
- [ ] Funciona bien en un celular de gama media con una red lenta.
- [ ] Los permisos y el uso sin conexión están definidos y probados.
