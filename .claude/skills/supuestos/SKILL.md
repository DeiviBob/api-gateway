---
name: supuestos
description: "Comprobar con evidencia antes de afirmar que algo funciona, existe o está terminado. Usar antes de cerrar una tarea, dar un diagnóstico o decir que algo ya está."
---

# Revisar supuestos antes de afirmar

**Principio:** "debería funcionar" no es evidencia. Lo que no se comprobó se informa como duda.

## Cómo

1. **Escribí para vos la afirmación** que vas a hacer, por ejemplo "el bug está arreglado", "esta función no se usa en otro lado" o "la librería soporta X".
2. **Listá qué tiene que ser cierto** para que la afirmación lo sea.
3. **Comprobá cada punto** con la herramienta adecuada: ejecutar el test o la app, buscar los usos en el código, leer la documentación o mirar los datos.
4. **Buscá lo que podría refutarla:** un caso borde, otro lugar que llama a la función, otro navegador o datos vacíos.
5. **Al informar**, separá lo comprobado (con su evidencia: el comando y el resultado) de lo que no pudiste comprobar.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es obvio que funciona." | Lo obvio también falla. Ejecutalo. |
| "Los tests pasan." | Pasan los tests que existen. ¿Cubren este caso? |
| "No hay otros usos." | ¿Buscaste en todo el repositorio, incluidos los tests y la configuración? |
| "Lo verifico después." | Después, la afirmación ya le llegó al usuario. |

## Listo cuando

- [ ] Cada afirmación del informe tiene evidencia o está marcada como no verificada.
