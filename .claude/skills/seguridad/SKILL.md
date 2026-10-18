---
name: seguridad
description: "Seguridad con checklist: permisos, validación de entradas, inyección, XSS, CSRF, secretos y dependencias. Usar en login, roles, formularios, pagos o APIs públicas (OWASP)."
---

# Seguridad

**Principio:** toda entrada es hostil hasta que se valida, y todo permiso se comprueba en el servidor.

## Cómo

1. **Identificá qué se protege** (datos, cuentas, dinero) y **por dónde entra información** (formularios, API, archivos, URLs, webhooks).
2. **Aplicá el checklist** del final a lo que toca el cambio.
3. **Para cada hallazgo**, indicá la severidad, cómo se aprovecharía en una frase y la corrección.
4. **Dependencias:** corré la auditoría del ecosistema (`npm audit`, `pip-audit` o la que corresponda) y actualizá lo vulnerable.
5. **Secretos:** buscá claves o tokens en el código y en el historial de git. Si alguno se subió, hay que rotarlo (generar uno nuevo), no alcanza con borrarlo.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es una app interna." | Las apps internas también se filtran y se reutilizan. |
| "El front ya oculta ese botón." | Ocultar no es proteger; el permiso se valida en el servidor. |
| "Nadie va a adivinar esa URL." | Las URLs se comparten, quedan registradas y se prueban. |
| "Después la hacemos segura." | La seguridad agregada al final cuesta más y suele quedar con agujeros. |

## Listo cuando

- [ ] El checklist aplicado no deja hallazgos Críticos ni Altos abiertos.
- [ ] La auditoría de dependencias no tiene vulnerabilidades altas o críticas sin un plan.
- [ ] No hay secretos en el código ni en el historial de git.

## Checklist de seguridad

Aplicalo a lo que toca el cambio; no hace falta recorrer todo en cada tarea.

## Autenticación
- Contraseñas con un hash lento y con sal (bcrypt, scrypt o Argon2). Nunca en texto plano, ni con MD5 o SHA sin sal.
- Límite de intentos de inicio de sesión, y respuestas que no revelen si el usuario existe.
- Sesiones o tokens con vencimiento. Cookies con `HttpOnly`, `Secure` y `SameSite`.
- Recuperación de contraseña con un token de un solo uso que vence.
- Siempre que se pueda, un proveedor de autenticación probado antes que uno hecho a mano.

## Autorización
- Cada endpoint comprueba los permisos en el servidor, por rol y por dueño del recurso: el usuario A no puede ver el turno del usuario B cambiando un id en la URL.
- Todo lo que no está permitido explícitamente, está denegado.

## Entradas
- Validación en el servidor de tipo, largo, rango y formato.
- Consultas parametrizadas o el ORM. Nunca concatenar texto del usuario en SQL ni en comandos del sistema.
- Salida escapada en HTML (los frameworks lo hacen; ojo al insertar HTML crudo).
- Subida de archivos: tipo y tamaño limitados, nombre generado por el sistema y guardado fuera de cualquier carpeta pública que pueda ejecutarse.
- Si el servidor descarga URLs que manda el usuario, solo hacia destinos permitidos (evita SSRF).

## Web
- Protección CSRF en formularios que usan cookies de sesión.
- Encabezados `Content-Security-Policy`, `Strict-Transport-Security`, `X-Content-Type-Options: nosniff` y protección contra *framing* (`frame-ancestors`).
- CORS abierto solo para los orígenes que lo necesitan.
- HTTPS siempre en producción.

## Secretos y configuración
- Secretos en variables de entorno o en un gestor de secretos, con `.env` en `.gitignore`.
- Modo debug apagado en producción, y mensajes de error sin trazas internas.
- Credenciales distintas para cada entorno.

## Datos
- Datos sensibles cifrados en tránsito (HTTPS) y, si corresponde, también guardados cifrados.
- Nada de contraseñas, tokens ni datos personales en los logs.
- Guardar solo los datos que hacen falta.

## Abuso
- Límite de peticiones (*rate limiting*) en inicio de sesión, registro, recuperación de contraseña y endpoints costosos.

## Dependencias
- Auditoría sin vulnerabilidades altas o críticas pendientes.
- Versiones fijadas con lockfile.
