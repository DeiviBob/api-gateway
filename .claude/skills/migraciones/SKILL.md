---
name: migraciones
description: "Cambiar datos reales, esquemas o contratos en uso sin romper nada: respaldo, expandir y contraer, vuelta atrás. Usar con datos en producción (migration, deprecation)."
---

# Migraciones y cambios que rompen

**Principio:** con datos y usuarios reales, ningún cambio se hace en un solo paso irreversible.

## Cómo

1. **Inventario:** qué datos, endpoints o formatos cambian y quién los usa (código, apps, integraciones, reportes).
2. **Respaldo verificado** antes de tocar datos reales: comprobá que se puede restaurar.
3. **Expandir y contraer:**
   - **Expandir:** agregá lo nuevo sin quitar lo viejo (una columna nueva, un campo nuevo, un endpoint `/v2`).
   - **Migrar:** copiá o transformá los datos con un script que se pueda correr dos veces sin romper nada, por lotes si son muchos. Mientras tanto, el código escribe en los dos lados, o lee lo nuevo con lo viejo como respaldo.
   - **Contraer:** cuando nadie usa lo viejo, quitalo en un cambio aparte.
4. **Probá la migración** con una copia de los datos reales (anonimizada si tiene datos personales) y medí cuánto tarda.
5. **Plan de vuelta atrás por escrito:** cómo se revierte cada paso y hasta dónde es posible.
6. **Retiro de lo viejo:** avisá con anticipación (documentación, encabezados `Deprecation` y `Sunset`, registros de uso) y retiralo solo cuando el uso llegue a cero.
7. **En producción**, ejecutá con la confirmación explícita del usuario y verificá después (conteos y muestras de datos).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es solo renombrar una columna." | Renombrar en un solo paso rompe todo el código que todavía lee la vieja mientras se despliega. |
| "Tenemos backup." | ¿Probaste restaurarlo? |
| "Migramos todo junto, es más rápido." | Si falla a la mitad, no queda un estado consistente al que volver. |

## Listo cuando

- [ ] Hay un respaldo verificado.
- [ ] La migración se probó con datos realistas.
- [ ] Cada paso tiene su vuelta atrás.
- [ ] Lo viejo se retira solo cuando su uso llega a cero.
