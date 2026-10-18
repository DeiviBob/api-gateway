---
name: navegador
description: "Probar la app en un navegador real: flujos, consola, red, formularios y tamaños de pantalla. Usar al verificar pantallas o reproducir bugs de interfaz (DevTools, Playwright)."
---

# Pruebas en el navegador

**Principio:** que compile y que pasen los tests no significa que la pantalla funcione.

## Cómo

1. **Levantá la app** con el comando de desarrollo de `CLAUDE.md`, o con `/run` si está disponible.
2. **Usá la herramienta de navegador que haya en la sesión:** Claude in Chrome, el navegador integrado de la app de escritorio, Playwright o el que tenga el proyecto. Si no hay ninguna, guiá al usuario con pasos concretos y pedile que te cuente qué ve.
3. **Recorré los flujos principales** de la spec, en orden y con datos realistas.
4. **En cada pantalla, revisá:**
   - errores en la consola;
   - peticiones de red fallidas (4xx o 5xx) o demasiado lentas;
   - los estados de carga, vacío y error.
5. **Probá los formularios** con datos válidos, inválidos, vacíos y muy largos, y con doble clic en enviar.
6. **Probá en ancho de celular y de escritorio.**
7. **Automatizá los recorridos críticos:** convertí la prueba en un test de punta a punta (Playwright o el que defina la arquitectura) para no repetirla a mano.
8. **Dejá evidencia:** pasos, resultados y capturas cuando ayuden.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Los tests unitarios pasan." | No ven la consola, ni los estilos, ni la red. |
| "En mi pantalla se ve bien." | Probala en celular y con datos reales. |
| "Ese error de consola siempre estuvo." | Entonces es un bug viejo: registralo. |

## Listo cuando

- [ ] Los flujos principales funcionan en el navegador, sin errores en la consola ni peticiones fallidas inesperadas.
- [ ] Los recorridos críticos tienen su test de punta a punta.
- [ ] Hay evidencia de lo que se probó.
