---
name: estado-frontend
description: "Dónde vive cada dato en el front: datos del servidor con caché e invalidación, estado en la URL, formularios y estado local, sin duplicados. Usar al manejar estado en la interfaz (state management, React Query, Zustand)."
---

# Estado en el frontend

**Principio:** cada dato vive en un solo lugar; todo lo demás se deriva de ahí.

## Cómo

1. **Clasificá el estado:**
   - **del servidor** (turnos, clientes): con una librería que maneje caché, carga, errores y revalidación, como TanStack Query o SWR, o lo que traiga el framework;
   - **de la URL** (filtros, página, pestaña): en la URL, así se puede compartir y volver atrás;
   - **de formularios:** con la librería de formularios del proyecto y validación por esquema (skill `tipos`);
   - **de la interfaz** (un menú abierto): local al componente;
   - **global de verdad** (usuario actual, tema): un almacén chico, con el contexto del framework o una librería simple.
2. **No copies datos del servidor a un estado global:** se desincronizan.
3. **Derivá en vez de guardar:** si un valor se puede calcular a partir de otro, no lo guardes aparte.
4. **Después de crear, editar o borrar,** actualizá o invalidá la caché que corresponde. Usá actualizaciones optimistas solo si sabés deshacerlas.
5. **Estados de carga y error** para cada consulta (skill `frontend`).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Pongo todo en el estado global." | Todo depende de todo, y los datos del servidor quedan viejos. |
| "Guardo la lista y también la cantidad." | Son dos fuentes de verdad que tarde o temprano no coinciden. |
| "El filtro lo guardo en memoria." | Al recargar o compartir el enlace, se pierde. |

## Listo cuando

- [ ] Cada dato tiene un único dueño: el servidor, la URL, un formulario o un componente.
- [ ] Cada cambio actualiza o invalida la caché correcta.
- [ ] No hay estado duplicado que pueda desincronizarse.
