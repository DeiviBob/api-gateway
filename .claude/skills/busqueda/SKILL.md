---
name: busqueda
description: "Búsqueda en la app: filtros con índices, texto completo en la base y un motor dedicado solo si hace falta, sin distinguir acentos, con permisos y paginación. Usar al agregar buscadores o filtros (search, full-text)."
---

# Búsqueda

**Principio:** empezá con lo que ya tenés. Un motor de búsqueda aparte se justifica con datos.

## Cómo

1. **Definí qué se busca y cómo:** por nombre exacto, por texto libre o con filtros (fecha, estado, categoría), y en qué orden se muestran los resultados.
2. **Filtros y orden** con índices en las columnas que se filtran (skill `datos`) y resultados paginados.
3. **Texto libre:** primero, la búsqueda de texto completo de la base de datos (por ejemplo, la de PostgreSQL), sin distinguir acentos ni mayúsculas.
4. **Motor dedicado** (Meilisearch, Typesense, Algolia o Elasticsearch) solo si hace falta tolerar errores de tipeo, una relevancia avanzada o mucho volumen. En ese caso, definí cómo se sincroniza con la base.
5. **En la interfaz:** buscá después de una pausa breve al escribir, mostrá un estado de "sin resultados" con sugerencias y resaltá las coincidencias si ayuda.
6. **Seguridad:** los resultados respetan los permisos del usuario, y el texto buscado nunca se concatena en SQL.
7. **Medí** el tiempo de respuesta y las búsquedas sin resultados: muestran lo que falta.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Pongo Elasticsearch desde el primer día." | Es otro sistema para operar y sincronizar, para cien registros. |
| "Uso LIKE '%texto%' y listo." | Sin índice se vuelve lento con los datos, y no maneja acentos. |
| "Los resultados muestran todo." | Incluso lo de otros usuarios, si no filtrás por permisos. |

## Listo cuando

- [ ] La búsqueda cubre los casos de la spec con tiempos aceptables.
- [ ] No distingue acentos ni mayúsculas.
- [ ] Respeta los permisos y está paginada.
