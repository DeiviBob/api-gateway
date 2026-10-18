---
name: respaldos
description: "Respaldos que sirven: automáticos, cifrados, fuera del lugar principal, con retención definida y restauración probada, según cuánto se puede perder. Usar al poner datos reales en producción (backup, restore)."
---

# Respaldos y recuperación

**Principio:** un respaldo que nunca se restauró es una esperanza, no un respaldo.

## Cómo

1. **Definí con el usuario dos números:** cuántos datos se pueden perder como máximo (por ejemplo, una hora) y en cuánto tiempo hay que volver a funcionar (por ejemplo, cuatro horas). Eso decide la frecuencia y el método.
2. **Respaldos automáticos** de la base de datos (la mayoría de las bases administradas lo ofrecen, a veces con recuperación a un momento puntual) y también de los archivos subidos.
3. **Al menos una copia fuera del proveedor o de la región principal,** cifrada.
4. **Retención:** cuántos días o meses se guarda cada respaldo, según el negocio y la ley (skill `privacidad`).
5. **Probá la restauración** cada tanto en un entorno aparte, y anotá cuánto tardó.
6. **Un procedimiento de recuperación escrito,** en `docs/06-entrega.md` o en un documento de operación, que otra persona pueda seguir.
7. **Antes de una migración riesgosa,** un respaldo manual verificado (skill `migraciones`).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "La nube ya hace backup." | ¿De qué, cada cuánto, durante cuánto tiempo? ¿Y lo probaste? |
| "Restaurar es apretar un botón." | Hasta que lo intentás por primera vez en medio de una emergencia. |
| "Guardo el backup en el mismo servidor." | Si se cae el servidor, se cae con su backup. |

## Listo cuando

- [ ] Los respaldos son automáticos, están cifrados y hay una copia fuera del lugar principal.
- [ ] La restauración se probó y se midió cuánto tarda.
- [ ] El procedimiento de recuperación está escrito.
