---
name: seo
description: "SEO técnico: páginas públicas renderizadas e indexables, títulos y descripciones, URLs limpias, sitemap, robots, datos estructurados y vista previa al compartir. Usar en sitios públicos y landings (SEO, Open Graph)."
---

# SEO técnico

**Principio:** si un buscador no puede leer la página, para la mayoría de la gente no existe.

## Cómo

1. **Solo para las páginas públicas:** lo que requiere iniciar sesión no se indexa.
2. **Contenido indexable:** las páginas públicas se renderizan en el servidor o se generan estáticas, sin depender solo de JavaScript en el navegador.
3. **Cada página con su `<title>` y su `<meta name="description">`,** únicos, un solo `<h1>` y los encabezados en orden.
4. **URLs legibles y estables** (`/servicios/corte-de-pelo`), con redirecciones 301 si cambian y una URL canónica.
5. **`sitemap.xml` y `robots.txt` correctos,** sin bloquear por error las páginas importantes.
6. **Vista previa al compartir** con etiquetas Open Graph: título, descripción e imagen.
7. **Datos estructurados** (schema.org) cuando aplican; por ejemplo, `LocalBusiness` para un comercio.
8. **Velocidad y celular** (skill `rendimiento`), e imágenes con texto alternativo (skill `accesibilidad`).
9. **Registrá el sitio en Google Search Console** para ver los errores de indexación.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "El SEO lo vemos después del lanzamiento." | Las URLs y el renderizado se deciden al construir; cambiarlos después cuesta. |
| "Es una SPA, Google ejecuta JavaScript." | Lo hace a veces y tarde; las páginas públicas, mejor renderizadas en el servidor. |
| "Todas las páginas con el mismo título." | Para el buscador son la misma página. |

## Listo cuando

- [ ] Las páginas públicas se ven completas sin JavaScript o se renderizan en el servidor.
- [ ] Cada página tiene su título, su descripción y su vista previa.
- [ ] El sitemap y el robots son correctos, y el sitio está en Search Console.
