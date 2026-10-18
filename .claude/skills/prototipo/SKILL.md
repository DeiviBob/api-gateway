---
name: prototipo
description: Opcional. Construye un prototipo rápido y descartable (pantallas clickeables o prueba técnica) en prototipos/ para ver una idea antes de especificarla o diseñarla.
argument-hint: "[qué querés ver o probar]"
disable-model-invocation: true
---

# Prototipo rápido (opcional)

Sirve para ver una idea funcionando en minutos y decidir mejor. Es descartable: no es el comienzo del código real.

Qué prototipar: $ARGUMENTS

## Reglas
- Todo va en `prototipos/AAAA-MM-DD-nombre-corto/`. No toques el código de la aplicación.
- Lo más simple que muestre la idea: para pantallas y flujos, un único HTML con datos de ejemplo que se abra en el navegador sin instalar nada; para probar una librería o una API, un script mínimo.
- Si existen `docs/01-relevamiento.md` o `docs/02-spec.md`, usá los mismos nombres, roles y datos.
- No inviertas en calidad de código, tests ni casos borde.
- Si el proyecto usa ponytail, sugerí subirlo a `/ponytail ultra` mientras dure el prototipo y, al terminar, volver al modo de "Preferencias" (por ejemplo `/ponytail full`).

## Al terminar
1. Decile al usuario cómo abrirlo o ejecutarlo.
2. Preguntá qué le gustó, qué cambiaría y qué descubrió.
3. Llevá las conclusiones al documento de la etapa en curso si todavía está en BORRADOR (relevamiento o spec). Si la spec ya está aprobada, proponé `/cambio`.
4. Recordale que el prototipo no se reutiliza como código de producción: el código real sale de `/implementar`.
