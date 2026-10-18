---
name: diseno-visual
description: "Diseño visual consistente: tokens de color, tipografía y espaciado, jerarquía, componentes base con todos sus estados y modo oscuro. Usar al definir la apariencia de la app o crear componentes (design system, UI kit, Tailwind)."
---

# Diseño visual y sistema de diseño

**Principio:** la consistencia se diseña una vez, en tokens y componentes, no en cada pantalla.

## Cómo

1. **Tokens:** definí colores (primario, neutros, éxito, error, advertencia), tipografías, tamaños, espaciados, radios y sombras como variables (en CSS, en el tema de Tailwind o en el de la librería de componentes).
2. **Escala:** espaciados y tamaños tomados de una escala fija, por ejemplo múltiplos de 4 u 8 px, no valores sueltos.
3. **Jerarquía:** un solo elemento principal por pantalla; tamaño, peso y color ordenan la lectura.
4. **Componentes base reutilizables** (botón, campo, tarjeta, tabla, aviso, diálogo) con todos sus estados: normal, al pasar el mouse, con foco, deshabilitado, cargando y con error.
5. **Una librería de componentes accesible** (por ejemplo shadcn/ui, Radix o MUI) suele ser mejor que crear todo desde cero. Es una decisión de `/arquitectura`.
6. **Modo oscuro** desde los tokens, si la spec lo pide.
7. **Contraste y foco visibles** (skill `accesibilidad`).
8. **Para ver opciones antes de decidir,** armalas con `/prototipo`.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Este gris es casi igual al otro." | Así se juntan doce grises distintos; usá los tokens. |
| "Lo estilo directo en esta pantalla." | La próxima pantalla lo va a hacer distinto. |
| "El foco se ve feo." | Sin foco visible, quien usa teclado se pierde. |

## Listo cuando

- [ ] Colores, tipografías y espaciados salen de los tokens.
- [ ] Los componentes base tienen todos sus estados.
- [ ] Las pantallas nuevas usan los componentes base.
