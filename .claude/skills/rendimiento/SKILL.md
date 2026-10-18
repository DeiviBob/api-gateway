---
name: rendimiento
description: "Medir y mejorar rendimiento: Core Web Vitals, tiempos de respuesta, consultas lentas, caché y tamaño de descarga. Usar cuando algo es lento o al fijar presupuestos (performance)."
---

# Rendimiento

**Principio:** medí antes de optimizar. Sin una medición no sabés si mejoraste, ni qué.

## Cómo

1. **Definí un objetivo medible:** el de los requisitos no funcionales de la spec o uno del checklist del final.
2. **Medí el estado actual** con datos y condiciones realistas:
   - en la web, con Lighthouse o el panel de rendimiento del navegador;
   - en el backend, con los tiempos de respuesta y el plan de ejecución de las consultas (`EXPLAIN`).
3. **Encontrá el cuello de botella principal** y optimizá solo eso.
4. **Medí otra vez** y anotá el antes y el después.
5. **Repetí** hasta cumplir el objetivo.

**Lo más común:**
- consultas N+1 o sin índice;
- traer datos de más o no paginar;
- imágenes pesadas o sin dimensiones;
- JavaScript de más en la carga inicial;
- falta de caché para lo que casi no cambia;
- trabajo pesado dentro del pedido del usuario que podría ir a segundo plano.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Seguro que lo lento es esto." | Medilo. El cuello de botella casi nunca está donde uno cree. |
| "En mi computadora anda rápido." | Probalo con red móvil lenta y con muchos datos. |
| "Optimizo todo por las dudas." | Optimizar sin medir suma complejidad sin beneficio. |

## Listo cuando

- [ ] Hay mediciones del antes y el después.
- [ ] Se cumple el objetivo, o queda anotado cuánto falta y por qué.

## Presupuestos y checklist de rendimiento

Son valores de referencia. Si la spec define otros, mandan los de la spec.

## Web (Core Web Vitals, en el percentil 75 de las visitas)
- LCP (cuánto tarda en verse el contenido principal): 2,5 s o menos.
- INP (cuánto tarda en responder a una interacción): 200 ms o menos.
- CLS (cuánto salta la página mientras carga): 0,1 o menos.
- Imágenes en formatos modernos (WebP o AVIF), con ancho y alto definidos, y carga diferida para lo que está fuera de la primera pantalla.
- JavaScript de la carga inicial lo más chico posible, dividido por ruta.
- Fuentes con `font-display: swap` y precarga solo de lo crítico.
- Archivos estáticos con caché larga y un hash en el nombre.

## Backend
- Tiempo de respuesta objetivo, por ejemplo menos de 500 ms en el percentil 95 de los endpoints comunes (ajustalo a la spec).
- Sin consultas N+1; índices para los filtros y órdenes frecuentes; listas paginadas.
- Trabajo pesado (correos, reportes, procesamiento de imágenes) en segundo plano.
- Caché para lecturas frecuentes que cambian poco, con una forma clara de invalidarla.
- Timeouts en todas las llamadas a servicios externos.

## Cómo medir
- Lighthouse o PageSpeed Insights, y el panel Performance de las herramientas del navegador.
- `EXPLAIN` o `EXPLAIN ANALYZE` en la base de datos.
- Logs con el tiempo de cada endpoint.
