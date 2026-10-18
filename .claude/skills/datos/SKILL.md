---
name: datos
description: "Modelo de datos: esquema, restricciones, índices, migraciones versionadas, transacciones y consultas sin N+1. Usar al tocar la base de datos (SQL, ORM)."
---

# Modelo de datos y base de datos

**Principio:** los datos duran más que el código. Un error en el esquema se arrastra durante años; uno en la lógica se arregla en una tarde.

## Cómo

1. **Partí del modelo** conceptual de la spec y del modelo de datos de la arquitectura.
2. **Integridad en la base, no solo en el código:** claves primarias y foráneas, `NOT NULL`, `UNIQUE` y `CHECK` donde corresponda.
3. **Tipos correctos:**
   - Dinero en decimal o en centavos enteros, nunca en coma flotante.
   - Fechas con zona horaria, guardadas en UTC.
   - Identificadores que no revelen información si se muestran en una URL.
4. **Migraciones versionadas en el repositorio**, una por cambio y con su vuelta atrás si la herramienta lo permite. Nunca cambies la base a mano.
5. **Índices** para las claves foráneas y para las columnas que se filtran u ordenan en tablas grandes. No indexes todo.
6. **Consultas:**
   - Evitá el problema N+1, es decir, una consulta por cada fila dentro de un bucle.
   - Traé solo las columnas necesarias y paginá.
   - Usá consultas parametrizadas; nunca concatenes texto del usuario.
7. **Transacciones** para las operaciones que tienen que pasar completas o no pasar, como reservar un turno y descontar disponibilidad.
8. **Datos iniciales y de prueba** con scripts repetibles (*seeds*), nunca con datos reales de personas.
9. **Si la base ya tiene datos reales**, cualquier cambio de esquema pasa por la skill `migraciones`.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Lo valido en el código, la restricción no hace falta." | Cualquier script o error se la saltea; la base es la última barrera. |
| "Uso float para los precios, es más simple." | 0,1 + 0,2 no da 0,3. Con plata, eso termina en reclamos. |
| "Cambio la columna directo en la base." | Ese cambio no queda registrado en ningún lado y no se repite en producción. |
| "Los índices los vemos si se pone lento." | Las claves foráneas y los filtros frecuentes necesitan índice desde el primer día. |

## Listo cuando

- [ ] El esquema tiene claves, restricciones e índices pensados.
- [ ] Cada cambio está en una migración versionada que corre desde cero.
- [ ] Lo nuevo no tiene consultas N+1.
- [ ] Las operaciones compuestas usan transacciones.
