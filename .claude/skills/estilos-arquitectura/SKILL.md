---
name: estilos-arquitectura
description: "Elegir y aplicar el estilo de arquitectura (monolito por funcionalidades, capas, limpia o hexagonal, microservicios, eventos) y sus reglas de dependencia. Usar en /arquitectura o al reorganizar (clean architecture)."
---

# Estilos de arquitectura

**Principio:** la arquitectura correcta es la más simple que soporta los requisitos de hoy y deja cambiar mañana.

## Opciones, de la más simple a la más compleja

| Estilo | Qué es | Conviene cuando | Evitalo cuando |
|---|---|---|---|
| Monolito por funcionalidades | Una sola app, con una carpeta por funcionalidad (`turnos/`, `clientes/`) que tiene su interfaz, su lógica y sus datos | Casi todos los proyectos nuevos y los equipos chicos | — |
| Capas o MVC | Separación clásica en presentación, negocio y datos; la traen muchos frameworks | Apps de altas, bajas y modificaciones, y equipos que conocen el framework | La lógica de negocio es compleja y termina repartida entre capas |
| Limpia o hexagonal | El negocio en el centro, sin depender de frameworks ni de la base; los detalles se conectan por interfaces (puertos y adaptadores) | Reglas de negocio ricas, varias entradas y salidas (web, API, colas) y una vida larga | Proyectos chicos o simples: suma capas sin beneficio |
| Microservicios | Servicios que se despliegan por separado, cada uno con sus datos | Varios equipos independientes o partes con escalas muy distintas | Casi siempre al empezar: el costo de operarlos es alto |
| Eventos | Las partes se comunican publicando y escuchando eventos | Procesos asíncronos e integraciones | Flujos simples que necesitan una respuesta inmediata |
| Serverless | Funciones que administra la nube | Cargas esporádicas y tareas puntuales | Procesos largos o con estado |

## Cómo

1. **Partí de los requisitos** no funcionales y del tamaño del equipo, no de la moda.
2. **Por defecto, recomendá un monolito organizado por funcionalidades.** Subí de complejidad solo con un motivo escrito.
3. **Regla de dependencias:** el código de negocio no depende de los detalles (framework, base de datos, proveedores externos); los detalles dependen del negocio. Así se pueden cambiar sin reescribir todo.
4. **Límites claros entre módulos:** cada uno expone una interfaz pública chica, y nadie lee las tablas ni las funciones internas de otro.
5. **Registrá la decisión** como `D-xx` en `docs/03-arquitectura.md`: el estilo, el motivo y la estructura de carpetas que resulta.
6. **Hacé que se cumpla:** con la estructura de carpetas, reglas de importación en el linter cuando se pueda, y en la revisión de código.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Usemos microservicios para que escale." | Escala lo que se mide. Un monolito bien dividido llega lejos y se puede partir después. |
| "Hexagonal siempre, por las dudas." | En una app simple son capas que nadie necesita; elegí según la complejidad del negocio. |
| "La estructura de carpetas la vemos después." | Después cuesta mover todo; definila antes de la primera funcionalidad. |

## Listo cuando

- [ ] El estilo está elegido y justificado en una decisión `D-xx`.
- [ ] La estructura de carpetas y las reglas de dependencia están documentadas.
- [ ] El código nuevo las respeta.
