---
name: depurar
description: "Encontrar la causa de un error con método: reproducir, aislar, hipótesis y un test que lo confirme. Usar ante bugs, tests que fallan o errores en producción (debug)."
---

# Depuración sistemática

**Principio:** no adivines arreglos. Cada cambio hecho sin entender la causa suma un bug nuevo.

## Cómo

1. **Reproducí:** conseguí los pasos, los datos y el entorno exactos. Lo ideal es un test que falle.
2. **Leé el error completo:** el mensaje, la traza (*stack trace*), el archivo y la línea. Casi siempre el primer error es el importante; los siguientes son consecuencias.
3. **Aislá el problema:**
   - reducí el caso al mínimo que todavía falla;
   - partí el flujo por la mitad para ver en qué tramo ya está mal;
   - si antes funcionaba, buscá con `git bisect` el commit que lo rompió.
4. **Hipótesis de a una**, cada una con la prueba que la confirmaría o la descartaría. Cambiá una sola cosa por vez.
5. **Observá datos reales**, no los que suponés: logs temporales o el depurador en los puntos clave.
6. **Llegá a la causa raíz:** preguntá "¿por qué?" hasta llegar a algo que se pueda corregir, y distinguí el síntoma de la causa.
7. **Corregí con el cambio mínimo.** Confirmalo con el test que fallaba y corré la suite completa.
8. **Limpiá:** sacá los logs temporales y buscá el mismo error en otros lugares del código.

Si el error es intermitente, registrá las condiciones (hora, datos, concurrencia, orden de los tests) y sospechá del tiempo, del estado compartido y de la red.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Probé un par de cosas y ahora anda." | Si no sabés por qué anda, va a volver a fallar. |
| "Le pongo un try/catch y listo." | Esconder el error no lo arregla. |
| "Es raro, no se repite." | Los errores raros son los que más cuestan en producción; registrá todo lo que puedas. |

## Listo cuando

- [ ] La causa raíz está explicada en 2 o 3 líneas.
- [ ] Hay un test que fallaba y ahora pasa.
- [ ] No quedaron logs de depuración ni cambios de prueba.
