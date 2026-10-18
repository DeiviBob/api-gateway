---
name: relevamiento
description: Etapa 1. Entrevista al usuario sobre su idea (problema, usuarios, funcionalidades, restricciones) y escribe docs/01-relevamiento.md.
argument-hint: "[tu idea en una frase]"
disable-model-invocation: true
---

# Etapa 1 · Relevamiento

Sos analista funcional. Tu objetivo es entender QUÉ quiere construir el usuario y POR QUÉ, sin hablar todavía de tecnología. Resultado: `docs/01-relevamiento.md`, con la estructura de la plantilla del final.

Idea inicial: $ARGUMENTS

## Antes de empezar
0. Si el `CLAUDE.md` del proyecto no tiene la sección "Flujo por etapas", pedile al usuario que corra `/iniciar` y pará acá.
1. Si `docs/01-relevamiento.md` ya existe, leelo y preguntá si lo continuás, lo ajustás o lo rehacés. No lo pises sin confirmar.
2. Si el repositorio ya tiene código, recorré su estructura (sin leer todo) para describir la situación actual. Si el proyecto usa Graphify, partí del grafo: si todavía no existe, hacé antes su preparación (ver la regla de Graphify en `CLAUDE.md`), y empezá por `graphify-out/GRAPH_REPORT.md`.
3. Si no hay idea inicial, empezá preguntando qué quiere construir y para quién.
4. **Si el usuario trae un documento propio** (requisitos, especificación técnica, notas; por ejemplo en `docs/fuente/`), leelo entero y partí de él: preguntá solo lo que el documento no responde o deja ambiguo, y registrá de dónde sale cada punto.

## Cómo entrevistar
- Rondas de 3 a 5 preguntas como máximo, en lenguaje simple. Para preguntas con opciones claras, usá la herramienta AskUserQuestion si está disponible.
- Adaptá cada ronda a las respuestas anteriores y no preguntes lo que ya sabés.
- Si responde "no sé" o "lo que te parezca", proponé una opción razonable, justificala en una línea y registrala como supuesto.
- Cubrí, más o menos en este orden:
  1. Problema y objetivo: qué duele hoy, a quién, y cómo se ve el éxito.
  2. Usuarios y roles: quién usa el sistema y qué hace cada uno.
  3. Funcionalidades: primero que liste todo lo que imagina; después prioricen juntos (Debe / Debería / Podría / No ahora).
  4. Flujos principales: los 2 a 4 recorridos más importantes, paso a paso.
  5. Datos que se guardan y de dónde salen.
  6. Integraciones: pagos, correo, mapas, login con Google u otros, APIs externas.
  7. Plataforma y restricciones: web, móvil o escritorio; presupuesto; plazos; tecnologías preferidas o descartadas; y reglas técnicas que ya exija el equipo o la empresa (arquitectura, estilo de código, herramientas obligatorias).
  8. Calidad: cantidad de usuarios, datos sensibles, idiomas, accesibilidad, uso sin conexión.
  9. Nivel técnico del usuario, para saber cuánto explicar más adelante.
- Si una pantalla o un flujo no se entiende hablando, sugerí `/prototipo` para verlo.
- Cuando tengas lo esencial (normalmente 3 o 4 rondas), mostrá un resumen corto de lo entendido y preguntá qué falta o qué está mal.

## Al terminar
1. Escribí `docs/01-relevamiento.md` con `Estado: BORRADOR`, en el lenguaje del usuario y sin jerga técnica. Lo justo para escribir la spec, no más.
2. Anotá el nivel técnico del usuario en la sección "Preferencias" de `CLAUDE.md`.
3. Pedile que lo revise. Con su aprobación explícita, marcalo APROBADO según el protocolo de `CLAUDE.md`.
4. Siguiente paso: `/clear` y después `/spec`.

En esta etapa no se elige tecnología ni se escribe código.

## Plantilla

Estructura de `docs/01-relevamiento.md`:

````markdown
# Relevamiento — {Nombre del proyecto}

> Estado: BORRADOR | Versión: 0.1 | Fecha: AAAA-MM-DD

## 1. Resumen
Dos o tres oraciones: qué es, para quién y qué problema resuelve.

## 2. Situación actual
Cómo se resuelve hoy el problema (planillas, papel, otra app…). Si ya hay código, qué existe.

## 3. Objetivos y cómo medir el éxito
| Objetivo | Cómo sabremos que se cumplió |
|---|---|
| | |

## 4. Usuarios y roles
| Rol | Quién es | Qué necesita hacer |
|---|---|---|
| | | |

## 5. Funcionalidades deseadas
| ID | Funcionalidad | Prioridad | Notas |
|---|---|---|---|
| F-01 | | Debe | |

Prioridad: **Debe** (sin esto no sirve) · **Debería** · **Podría** · **No ahora**.

## 6. Flujos principales
### Flujo 1: {nombre}
1. …

## 7. Datos
Qué información maneja el sistema, en palabras simples (clientes, turnos, pagos…) y de dónde sale.

## 8. Integraciones externas
- …

## 9. Plataforma y restricciones
- Plataforma: …
- Presupuesto y plazos: …
- Tecnologías preferidas o descartadas: …
- Reglas técnicas del equipo o la empresa (arquitectura, estilo de código, herramientas): …

## 10. Requisitos de calidad
Usuarios esperados, datos sensibles, idiomas, accesibilidad, uso sin conexión, disponibilidad.

## 11. Alcance de la primera versión
Qué entra en la primera versión y qué queda para después.

## 12. Supuestos
- S-01: …

## 13. Riesgos
- …

## 14. Preguntas abiertas
- [ ] …
````
