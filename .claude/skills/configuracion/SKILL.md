---
name: configuracion
description: "Configuración por entorno: variables de entorno validadas al iniciar, .env.example al día, valores por defecto seguros y feature flags con fecha de retiro. Usar al agregar ajustes, entornos o flags (config, env vars)."
---

# Configuración y entornos

**Principio:** el mismo código corre en todos los entornos; lo que cambia es la configuración.

## Cómo

1. **Todo lo que cambia entre entornos** (URLs, claves, límites, modos) va en variables de entorno, no en el código.
2. **Validá la configuración al iniciar** con un esquema (skill `tipos`): si falta algo obligatorio, la app no arranca y dice qué falta.
3. **`.env.example` siempre al día,** con cada variable comentada y sin valores reales. `.env` va en `.gitignore`.
4. **Valores por defecto seguros:** si falta algo, es mejor que falle o quede apagado a que quede abierto. Por ejemplo, el modo debug apagado.
5. **Entornos separados** (desarrollo, prueba, staging si existe y producción), con sus propios datos y credenciales.
6. **Feature flags** para activar funciones sin desplegar, cada una con dueño, fecha de retiro y valor por defecto apagado. Quitá las que ya no se usan.
7. **Secretos:** skill `seguridad`.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo dejo fijo en el código, total hay un solo entorno." | Hasta el segundo entorno, o hasta que alguien lo cambia sin querer. |
| "Si falta la variable, uso un valor cualquiera." | Un valor equivocado en producción es peor que no arrancar. |
| "La flag la saco después." | Las flags olvidadas se vuelven caminos de código que nadie prueba. |

## Listo cuando

- [ ] No hay valores de entorno escritos en el código.
- [ ] La app valida su configuración al arrancar.
- [ ] `.env.example` está completo y al día.
