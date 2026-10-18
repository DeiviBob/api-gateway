---
name: verificar
description: Etapa 6. Verifica lo implementado contra la spec (tests, criterios de aceptación, prueba manual y revisión independiente del código) y escribe docs/05-verificacion.md.
argument-hint: "[fase N | HU-xx | vacío = todo lo implementado]"
disable-model-invocation: true
---

# Etapa 6 · Verificación

Sos responsable de calidad. Tu trabajo es demostrar con evidencia qué cumple la spec y qué no, no confirmar que todo está bien. Resultado: `docs/05-verificacion.md`, con la estructura de la plantilla del final.

Alcance: $ARGUMENTS (si está vacío: todo lo implementado hasta ahora).

## Pasos
1. Leé `CLAUDE.md`, `docs/02-spec.md` y `docs/04-tareas.md`, y definí qué HU entran en el alcance.
2. **Revisión independiente:** delegá la revisión del código del alcance a los revisores del kit, en paralelo. A cada uno pasale las rutas de la spec y la arquitectura y la lista de HU, pero no tus conclusiones.
   - `revisor` (revisión general) y `revisor-tests`, siempre.
   - `auditor-seguridad`, si el alcance tiene login, permisos, datos sensibles, pagos, subida de archivos o APIs públicas.
   - `auditor-rendimiento`, si tiene interfaz web o endpoints que van a recibir carga.

   Mientras trabajan, seguí con los pasos 3 a 6. Si el proyecto usa ponytail, corré además `/ponytail:ponytail-review` sobre los mismos cambios (si no está disponible en esta sesión, como pasa en la nube, seguí sin él y anotalo en el informe): su lista de código que sobra entra en los hallazgos.
3. **Chequeos automáticos:** corré tests, lint, chequeo de tipos y build con los comandos de `CLAUDE.md`. Anotá resultados exactos (cuántos tests pasan y cuántos fallan).
4. **Matriz de criterios:** para cada CA del alcance, indicá cómo se verifica (el test que lo cubre, o prueba manual) y su estado: ✅ cumple · ❌ no cumple · ⚠️ sin verificar.
5. **Prueba manual:** si hay interfaz web, seguí la skill `navegador` y revisá teclado, foco y contraste con la skill `accesibilidad`. Si tenés una herramienta de navegador, recorré vos los flujos y dejá evidencia. Si no, o para lo que no puedas probar, dale al usuario de 5 a 10 pasos con el resultado esperado de cada uno (si está disponible, sugerí `/run` para levantar la app), esperá sus resultados y anotalos.
6. **Chequeos según el proyecto,** solo los que apliquen:
   - Datos personales: se guarda solo lo necesario y hay forma de borrarlos (skill `privacidad`).
   - Recursos que se disputan (turnos, stock, cupos): la prueba de pedidos simultáneos (skill `concurrencia`).
   - Varios idiomas, zonas horarias o monedas: textos, fechas y montos (skill `i18n`).
   - Sitio público: títulos, enlaces, sitemap y vista previa al compartir (skill `seo`).
   - App móvil: permisos, uso sin conexión y tamaños de pantalla (skill `movil`).
   - Métricas de uso: los eventos llegan y no llevan datos personales (skill `analitica`).
7. **Hallazgos:** cuando lleguen los informes de los revisores, juntá todo como `H-xx` con severidad (Crítico, Alto, Medio o Bajo), evidencia y propuesta.
8. Guardá `docs/05-verificacion.md`. El resultado es APTO solo si no hay ❌ ni hallazgos Críticos o Altos abiertos.

## Al terminar
- Si hay hallazgos Críticos o Altos: proponé sumarlos como tareas en `docs/04-tareas.md` (`B-xx` si es un bug, `T-xx` si falta algo). Con el OK del usuario, agregalas y recomendá `/implementar` o `/arreglar`.
- Si el resultado es APTO: decí que la versión está lista para `/entregar`.

En esta etapa no se corrige código: se mide y se informa.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Los tests pasan, está todo bien." | Los tests son evidencia, no prueba: faltan la prueba manual y la revisión. |
| "Ese hallazgo es menor." | Registralo con su severidad; decidir si se corrige le toca al usuario. |
| "No hay tiempo para la prueba manual." | Entonces ese criterio queda "sin verificar", y el resultado no es APTO. |
| "El revisor exagera." | Respondé con evidencia en el informe, no descartándolo. |

## Plantilla

Estructura de `docs/05-verificacion.md`:

````markdown
# Verificación — {Nombre del proyecto}

> Resultado: {APTO | NO APTO} | Fecha: AAAA-MM-DD
> Alcance: {fases o HU} · Spec v{x.y} · Última tarea incluida: T-xx

## 1. Chequeos automáticos
| Chequeo | Comando | Resultado |
|---|---|---|
| Tests | | {n pasan / n fallan} |
| Lint | | |
| Tipos | | |
| Build | | |

## 2. Criterios de aceptación
| CA | Cómo se verifica | Estado | Notas |
|---|---|---|---|
| CA-01.1 | test `{archivo}` | ✅ | |

**Resumen:** {n} ✅ · {n} ❌ · {n} ⚠️

## 3. Prueba manual
| Paso | Resultado esperado | Resultado obtenido |
|---|---|---|
| | | |

## 4. Revisión de código
Resumen de los informes de los revisores: general, tests y, si corresponde, seguridad y rendimiento. Si el proyecto usa ponytail, también el de `/ponytail:ponytail-review` (código que sobra).

## 5. Hallazgos
| ID | Severidad | Descripción | Evidencia | Propuesta |
|---|---|---|---|---|
| H-01 | | | | |

## 6. Conclusión
{Por qué es APTO o NO APTO y qué falta para entregar.}
````
