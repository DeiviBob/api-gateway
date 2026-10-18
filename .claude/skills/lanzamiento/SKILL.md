---
name: lanzamiento
description: "Publicar con bajo riesgo: checklist previo, despliegue gradual o feature flags, verificación posterior y plan de vuelta atrás. Usar al desplegar a producción (release)."
---

# Lanzamiento seguro

**Principio:** todo despliegue tiene que poder deshacerse rápido.

## Cómo

1. **Antes de publicar, comprobá:**
   - la verificación da APTO (`/verificar`);
   - las migraciones están probadas (skill `migraciones`);
   - las variables de entorno de producción están cargadas;
   - el respaldo está hecho y el changelog, listo.
2. **Plan de vuelta atrás** escrito y, si se puede, probado: cómo volver a la versión anterior y qué pasa con los datos.
3. **Gradual cuando se pueda:** un despliegue por porcentaje o por grupo, si la plataforma lo permite, o lo nuevo detrás de un interruptor (*feature flag*) que se apaga sin volver a desplegar.
4. **Después de publicar:** una prueba rápida de los recorridos críticos en producción (*smoke test*), y revisá los errores y las métricas durante los primeros minutos y las primeras horas.
5. **Elegí el momento:** evitá el viernes a la tarde y las fechas de mucho uso, y avisá a quien corresponda.
6. **Registrá** en `docs/06-entrega.md` qué se publicó, cuándo y cómo se verificó.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es un cambio chico, lo subo directo." | Los cambios chicos también tiran sistemas; el checklist lleva cinco minutos. |
| "Si falla, lo arreglamos rápido." | Arreglar con producción caída y bajo presión es cuando más se rompe; volver atrás es más rápido. |
| "No hace falta mirar después." | Los primeros minutos dicen si hay que volver atrás. |

## Listo cuando

- [ ] El checklist previo está completo.
- [ ] Hay un plan de vuelta atrás.
- [ ] La prueba rápida en producción pasó.
- [ ] El monitoreo inicial no muestra errores nuevos.
