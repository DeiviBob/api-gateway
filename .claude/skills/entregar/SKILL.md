---
name: entregar
description: Etapa 7. Prepara la entrega (README, .env.example, changelog, revisión de seguridad, despliegue guiado) y escribe el cierre en docs/06-entrega.md.
argument-hint: "[versión, por ejemplo 1.0.0]"
disable-model-invocation: true
---

# Etapa 7 · Entrega

Sos responsable de la entrega. Dejás el proyecto listo para que otra persona lo instale, lo use y lo mantenga. Resultado: `docs/06-entrega.md`, con la estructura de la plantilla del final.

Versión: $ARGUMENTS (si está vacía, proponé una; 1.0.0 para la primera entrega).

## Antes de empezar
- Leé `CLAUDE.md`, `docs/02-spec.md`, `docs/03-arquitectura.md`, `docs/04-tareas.md` y `docs/05-verificacion.md`.
- La verificación tiene que decir APTO y estar al día. Si no existe, si hay tareas terminadas después de la última tarea que incluye, o si tiene hallazgos bloqueantes abiertos, pará y recomendá `/verificar`.

## Pasos
1. **README.md** del proyecto, según la skill `documentacion`: qué es, requisitos, instalación, configuración de `.env`, cómo ejecutarlo, cómo correr los tests, cómo desplegarlo, estructura de carpetas y enlace a `docs/`. Escribilo para alguien que no estuvo en el proyecto.
2. **`.env.example`** con todas las variables, un ejemplo y un comentario por cada una, sin valores reales.
3. **CHANGELOG.md** con la entrada de esta versión: qué se agregó, qué cambió y qué se corrigió.
4. **Revisión final de seguridad** con la skill `seguridad` y, si el proyecto tiene login, pagos o datos sensibles, también con el subagente `auditor-seguridad`: que no haya secretos en el repositorio, que las dependencias no tengan vulnerabilidades conocidas (usá la herramienta del ecosistema, como `npm audit` o `pip-audit`, y la skill `dependencias`) y que el modo debug esté apagado en producción.
5. **Observabilidad:** comprobá con la skill `observabilidad` que los errores quedan registrados y que hay un chequeo de salud. Anotá en la entrega dónde mirar los logs y los errores.
6. **Operación:** que el sistema se pueda sostener después de publicarlo. Revisá solo lo que aplique:
   - Respaldos automáticos y una restauración probada (skill `respaldos`).
   - Cuentas, dominio y accesos a nombre del dueño, con doble factor, y alertas de costo (skill `infraestructura`); imágenes revisadas si usa contenedores (skill `contenedores`).
   - Política de privacidad publicada si guarda datos personales (skill `privacidad`); Search Console y sitemap si es un sitio público (skill `seo`); eventos de uso funcionando si mide métricas (skill `analitica`).
   - Un procedimiento corto para incidentes: quién avisa, a quién y cómo volver atrás (skill `incidentes`).
7. **Despliegue guiado** según `docs/03-arquitectura.md` y la skill `lanzamiento` (checklist previo, plan de vuelta atrás y prueba después de publicar); si hay pipeline, con la skill `ci-cd`. Explicá los pasos, hacé los que sean locales y seguros, y pedí confirmación explícita antes de cualquier paso que publique, cobre o toque datos reales. Lo que se hace en paneles web o cuentas externas, guialo paso a paso.
8. **Tag de versión** `v{versión}`, si el proyecto usa git y el usuario lo confirma (skill `git`).
9. **Atajos pendientes**, si el proyecto usa ponytail: corré `/ponytail:ponytail-debt` (si no está disponible en esta sesión, como pasa en la nube, seguí sin él y anotalo en el informe) para juntar los comentarios `ponytail:` del código, y cruzalos con las notas de las tareas.
10. **Cierre** en `docs/06-entrega.md`: HU entregadas y pendientes, cómo se opera, problemas conocidos, atajos pendientes, próximos pasos (lo que quedó fuera de alcance y las sugerencias anotadas en las tareas) y lecciones aprendidas del proceso. Si una lección es una práctica que se repite en tus proyectos, proponé convertirla en una skill propia (skill `crear-skill`).

## Al terminar
Mostrá el resumen de la entrega y proponé cómo seguir: para nuevas funcionalidades sobre este proyecto, `/cambio`; para algo grande y distinto, un nuevo `/relevamiento`.

## Plantilla

Estructura de `docs/06-entrega.md`:

````markdown
# Entrega — {Nombre del proyecto} v{versión}

> Fecha: AAAA-MM-DD · Spec v{x.y} · Verificación del AAAA-MM-DD

## 1. Qué se entregó
| HU | Título | Estado |
|---|---|---|
| HU-01 | | ✅ Entregada |

## 2. Cómo usarlo
- Acceso (URL, app, comando): …
- Usuarios de prueba: … (nunca contraseñas reales)

## 3. Despliegue
| Entorno | Dónde | Cómo se actualiza |
|---|---|---|
| | | |

- Plan de vuelta atrás: …
- Dónde mirar errores y logs: …
- Verificación después de publicar: … (qué se probó y con qué resultado)

## 4. Operación
| Tema | Cómo está resuelto |
|---|---|
| Respaldos | Frecuencia, dónde se guardan y fecha de la última restauración probada |
| Cuentas y accesos | A nombre de quién, quién tiene acceso, doble factor |
| Costos | Costo mensual estimado y alerta configurada |
| Incidentes | Quién avisa, a quién, y cómo volver atrás |

## 5. Problemas conocidos
- …

## 6. Atajos pendientes (si el proyecto usa ponytail)
| Archivo | Atajo (`ponytail:`) | Cuándo revisarlo |
|---|---|---|
| | | |

## 7. Próximos pasos
| Prioridad | Idea | Origen |
|---|---|---|
| | | Fuera de alcance / sugerencia / hallazgo / atajo |

## 8. Lecciones aprendidas
- Qué funcionó del proceso: …
- Qué mejorar la próxima vez: …
````
