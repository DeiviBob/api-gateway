---
name: segundo-plano
description: "Trabajo fuera del pedido del usuario: colas, workers y tareas programadas con reintentos, idempotencia y monitoreo. Usar para correos, recordatorios, reportes, procesar archivos o sincronizar (background jobs, cron, queue)."
---

# Tareas en segundo plano

**Principio:** lo lento o lo que puede fallar no se hace mientras el usuario espera.

## Cómo

1. **Mandá a segundo plano** lo que tarda más de un segundo o depende de terceros: correos, notificaciones, reportes, imágenes y sincronizaciones.
2. **Usá la cola o el sistema de tareas** que defina la arquitectura: por ejemplo BullMQ, Celery o Sidekiq, las colas de tu nube, o las tareas programadas de la plataforma de hosting.
3. **Cada tarea es idempotente:** correrla dos veces no duplica nada (skill `concurrencia`).
4. **Reintentos** con una espera que crece y un máximo. Lo que sigue fallando va a una cola de fallidas y genera un aviso.
5. **Tareas programadas (cron):** con zona horaria explícita, sin superponerse si una corrida se demora, y con un registro de cada ejecución.
6. **Mensajes chicos:** mandá ids, no objetos enteros; la tarea busca el estado actual cuando corre.
7. **Monitoreo** de las tareas pendientes, fallidas y demoradas (skill `observabilidad`).
8. **Tests:** la lógica de la tarea se prueba como cualquier función, y los reintentos y la idempotencia con casos específicos.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo hago en el mismo pedido, es más simple." | Hasta que el proveedor tarda y el usuario recibe un timeout. |
| "Si falla, que falle." | Un recordatorio perdido es un turno perdido; reintentá y avisá. |
| "El cron corre una vez por día, no se puede pisar." | Alcanza con una corrida lenta para que se superpongan. |

## Listo cuando

- [ ] Lo lento corre fuera del pedido del usuario.
- [ ] Las tareas son idempotentes y tienen reintentos con límite.
- [ ] Las fallidas se ven y se pueden volver a procesar.
