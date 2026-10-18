---
name: ci-cd
description: "Pipeline de CI/CD: lint, tipos, tests y build en cada cambio, checks obligatorios y despliegue automático con vuelta atrás. Usar al automatizar (GitHub Actions)."
---

# Integración y despliegue continuos

**Principio:** lo que no corre solo en cada cambio, tarde o temprano deja de correr.

## Cómo

1. **Pipeline mínimo en cada push y cada pull request:** instalar dependencias desde el lockfile, lint, chequeo de tipos, tests y build. En GitHub, con GitHub Actions; si el proyecto usa otra plataforma, con su equivalente.
2. **Que sea rápido**, idealmente menos de 10 minutos: caché de dependencias y tests en paralelo.
3. **Rama principal protegida:** no se puede integrar un cambio si el pipeline falla.
4. **Secretos en el gestor de secretos** de la plataforma de CI, nunca escritos en el archivo del pipeline.
5. **Entornos:** una vista previa por pull request si la plataforma lo ofrece, un staging opcional y producción. A producción se publica solo desde la rama principal o desde una etiqueta.
6. **Despliegue automático** con una prueba rápida después de publicar (*smoke test*) y una forma de volver a la versión anterior.
7. **Versiones fijas** de las acciones y herramientas del pipeline, para que sea reproducible.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Corro los tests en mi máquina." | Tu máquina no es la de los demás ni la de producción. |
| "El pipeline falla a veces; lo reintento." | Un pipeline inestable enseña a ignorarlo. Arreglá la causa. |
| "Desplegar a mano es más rápido." | Hasta el día en que alguien se olvida un paso. |

## Listo cuando

- [ ] Cada pull request corre lint, tipos, tests y build.
- [ ] La rama principal no acepta cambios con el pipeline en rojo.
- [ ] El despliegue está automatizado y documentado, con su vuelta atrás.
