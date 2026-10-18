---
name: accesibilidad
description: "Accesibilidad WCAG 2.2 AA: teclado, foco, contraste, etiquetas, textos alternativos y lectores de pantalla. Usar al construir o revisar pantallas y formularios (a11y)."
---

# Accesibilidad

**Principio:** si no se puede usar con teclado, no está terminado.

## Cómo

1. **HTML semántico primero:** botones con `<button>`, enlaces con `<a>`, títulos en orden, listas como listas y un `<label>` en cada campo. Usá ARIA solo cuando no existe un elemento nativo que sirva.
2. **Probá solo con el teclado** (Tab, Shift+Tab, Enter, Espacio, Escape): se llega a todo, el orden tiene sentido y siempre se ve dónde está el foco.
3. **Contraste:** 4,5:1 para el texto normal; 3:1 para el texto grande y para los componentes de la interfaz.
4. **Imágenes con `alt`** descriptivo, o vacío si son decorativas.
5. **Errores de formulario** asociados a su campo y anunciados, nunca indicados solo con color.
6. **Zoom al 200 %** sin perder contenido ni funciones.
7. **Movimiento:** respetá la preferencia de reducir animaciones (`prefers-reduced-motion`).
8. **Revisión automática** con axe o Lighthouse, más la prueba manual con teclado. Si se puede, sumá una pasada con un lector de pantalla (VoiceOver o NVDA).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Nuestros usuarios no usan lector de pantalla." | No lo sabés. Y la accesibilidad también ayuda con sol en la pantalla, una mano ocupada o un mouse roto. |
| "El color ya indica el error." | Para quien no distingue colores, no indica nada. |
| "Lo pasamos por un validador y listo." | Los validadores encuentran una parte; el teclado se prueba a mano. |

## Listo cuando

- [ ] Todo se puede usar con teclado y el foco siempre se ve.
- [ ] Los contrastes cumplen los mínimos.
- [ ] Cada campo tiene su etiqueta y sus errores asociados.
- [ ] La revisión automática no muestra errores graves.
