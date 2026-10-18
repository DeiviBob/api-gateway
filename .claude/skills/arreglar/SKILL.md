---
name: arreglar
description: Corrige un bug con método (reproducir, encontrar la causa, test que falla, arreglo mínimo, verificar y registrar).
argument-hint: "[qué pasa, mensaje de error o pasos para reproducirlo]"
disable-model-invocation: true
allowed-tools: Bash(git add *) Bash(git commit *) Bash(git status *) Bash(git diff *) Bash(git log *)
---

# Corrección de bugs

Un bug es cuando el sistema no hace lo que dice la spec. Si lo que se pide es un comportamiento nuevo, no es un bug: proponé `/cambio`.

Problema: $ARGUMENTS

Si el problema está afectando a usuarios en producción ahora (el sistema no responde, datos en riesgo, cobros mal hechos), primero estabilizá según la skill `incidentes` (volver atrás o apagar la función) y después seguí con estos pasos.

Seguí el método de la skill `depurar`, y escribí el test que falla según la skill `tdd`.

## Pasos
1. **Entender:** si falta información, pedí los pasos para reproducirlo, qué esperaba el usuario y qué pasó (mensaje de error, captura, logs). Identificá qué CA o RN de `docs/02-spec.md` se incumple.
2. **Reproducir:** lográ que falle de forma confiable, idealmente con un test automatizado que falle.
3. **Causa raíz:** encontrá por qué pasa, no solo dónde. Si el proyecto usa Graphify, seguí con `graphify path` el camino desde donde aparece el error hasta su origen y usá `graphify explain` para entender cada parte; después confirmalo leyendo el código. Explicá la causa en 2 o 3 líneas simples.
4. **Arreglo mínimo:** corregí la causa, sin refactors ni mejoras que nadie pidió.
5. **Verificar:** el test nuevo pasa, y la suite completa, el lint y el build siguen en verde.
6. **Registrar** en `docs/04-tareas.md`, sección "Correcciones": `- [x] **B-xx** — {título} · causa: … · test: {archivo}`. Si el arreglo dejó un atajo marcado con `ponytail:`, agregalo a esa línea.
7. **Commit**, si el proyecto usa git y las preferencias de `CLAUDE.md` lo indican: `fix(B-xx): resumen`.
8. Contale al usuario la causa, el arreglo y cómo comprobarlo. Si viste otros problemas parecidos, listalos sin arreglarlos.

Si después de 3 hipótesis descartadas no encontrás la causa, pará: resumí lo que probaste y proponé el próximo experimento.
