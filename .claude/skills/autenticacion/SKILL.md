---
name: autenticacion
description: "Login y permisos bien hechos: proveedor o librería probada, sesiones seguras, login social, recuperación de contraseña, 2FA y roles comprobados en el servidor. Usar al implementar cuentas, login o roles (auth, OAuth, JWT)."
---

# Autenticación y permisos

**Principio:** no inventes la autenticación. Usá algo probado y comprobá los permisos en el servidor, siempre.

## Cómo

1. **Proveedor o librería probada** antes que algo hecho a mano: Auth.js, Clerk, Supabase Auth, Firebase Auth, el sistema de Django o Laravel, o el que corresponda al stack. Se decide en `/arquitectura`.
2. **Sesiones o tokens:**
   - para una app web propia, lo más simple y seguro son las sesiones con cookie `HttpOnly`, `Secure` y `SameSite`;
   - los JWT sirven para APIs entre servicios o apps móviles; si los usás, con vencimiento corto y renovación.
3. **Contraseñas,** si las manejás vos: hash con Argon2, bcrypt o scrypt, un largo mínimo razonable y, si se puede, chequeo contra contraseñas filtradas.
4. **Login social** (Google y otros) con OAuth 2.0 u OpenID Connect y la librería del proveedor, validando el parámetro `state` y las URLs de retorno.
5. **Recuperación de contraseña** con un token de un solo uso que vence, sin revelar si el correo está registrado.
6. **Segundo factor (2FA)** para las cuentas con permisos altos.
7. **Permisos:** definí los roles y qué puede hacer cada uno (sale de la spec) y comprobalos en el servidor en cada operación, incluido que el recurso sea del usuario.
8. **Límite de intentos** y registro de los inicios de sesión sospechosos.
9. **Tests** de acceso sin sesión, con el rol equivocado y a recursos de otro usuario.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Hago un login simple con usuario y contraseña en la base." | Ahí aparecen los hashes débiles, los tokens eternos y los agujeros; usá algo probado. |
| "Guardo el JWT en localStorage." | Cualquier XSS lo roba; preferí cookies `HttpOnly`. |
| "El rol lo controla el front." | El front se puede saltear; decide el servidor. |

## Listo cuando

- [ ] La autenticación usa un proveedor o una librería probada.
- [ ] Cada operación comprueba el rol y la pertenencia en el servidor.
- [ ] Hay tests de acceso no autorizado.
