---
name: frontend
description: "Pantallas y componentes con estados de carga, vacío y error, formularios validados y diseño responsive. Usar al crear o cambiar interfaces (UI, React, Vue, CSS)."
---

# Interfaces de usuario

**Principio:** una pantalla tiene que funcionar en todos sus estados, no solo en el camino feliz.

## Cómo

1. **Partí de la spec:** la pantalla de la sección "Pantallas" y las historias que cubre.
2. **Componentes chicos**, con una sola responsabilidad. Separá los que muestran datos de los que los buscan o modifican. Antes de crear uno nuevo, reutilizá los que ya tiene el proyecto.
3. **Todos los estados:** cargando, vacío, error (con un mensaje útil y forma de reintentar), éxito y sin permiso.
4. **Formularios:**
   - Etiquetas visibles en cada campo.
   - Validación en el cliente para guiar y, siempre, también en el servidor.
   - Mensajes de error al lado del campo.
   - Botón de envío deshabilitado mientras se procesa, para evitar envíos dobles.
   - Si falla, lo cargado no se pierde.
5. **Responsive:** probá en ancho de celular (360 px) y en escritorio. Nada de scroll horizontal, y botones y enlaces fáciles de tocar (idealmente 44×44 px; nunca menos de 24×24).
6. **Consistencia:** usá los colores, tipografías y espaciados definidos en el proyecto (variables o tokens), no valores sueltos.
7. **Accesibilidad:** aplicá la skill `accesibilidad`.
8. **Textos** claros y en el idioma del usuario, sin jerga técnica en los mensajes de error.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "El estado de error casi nunca pasa." | Pasa con la peor conexión del peor día; sin él, la pantalla queda en blanco. |
| "Lo valido solo en el cliente." | El cliente se puede saltear; la validación del servidor es la que protege. |
| "La versión de celular la vemos después." | Arreglarla al final cuesta el doble; probala en cada pantalla. |
| "Copio el componente y lo cambio un poco." | Las dos copias se van a separar; extraé lo común o usá el que existe. |

## Listo cuando

- [ ] La pantalla muestra bien los estados de carga, vacío, error y éxito.
- [ ] Los formularios validan en el cliente y en el servidor, y no permiten envíos dobles.
- [ ] Se ve y se usa bien a 360 px y en escritorio.
- [ ] Pasa el chequeo básico de la skill `accesibilidad`.
