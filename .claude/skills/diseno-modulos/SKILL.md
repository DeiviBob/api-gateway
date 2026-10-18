---
name: diseno-modulos
description: "Principios de diseño: responsabilidad única, alta cohesión y bajo acoplamiento, SOLID, inversión de dependencias, composición y patrones solo cuando hacen falta. Usar al estructurar módulos o clases (SOLID, design patterns)."
---

# Diseño de módulos y principios

**Principio:** cada pieza con una sola razón para cambiar, y lo más independiente posible de las demás.

## Cómo

1. **Responsabilidad única:** un módulo, una clase o una función tiene un solo motivo para cambiar. Si para describirla necesitás un "y", probablemente son dos.
2. **Alta cohesión y bajo acoplamiento:** lo que cambia junto vive junto, y los módulos se comunican por interfaces chicas.
3. **SOLID, en simple:**
   - **S:** una sola responsabilidad.
   - **O:** se extiende sin modificar lo que ya funciona; por ejemplo, sumar un medio de pago sin tocar los existentes.
   - **L:** una implementación tiene que poder reemplazar a otra sin sorpresas.
   - **I:** interfaces chicas y específicas, no una gigante.
   - **D:** depender de abstracciones (un "repositorio de turnos"), no de detalles (Postgres directo).
4. **Composición antes que herencia.**
5. **Patrones solo cuando resuelven un problema que ya tenés:**
   - estrategia, para varias variantes de un algoritmo;
   - adaptador, para envolver un servicio externo;
   - repositorio, para aislar el acceso a datos;
   - fábrica, para crear objetos complejos.
6. **Dependencias explícitas:** pasá lo que se necesita como parámetro, así se puede testear sin trucos.
7. **DRY con criterio:** esperá a la tercera repetición para abstraer. Dos cosas parecidas que cambian por motivos distintos no son duplicación.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Hago una clase base para todo." | La herencia profunda ata todo con todo; componé. |
| "Le pongo una interfaz a cada clase." | Si hay una sola implementación y nada que aislar, es ruido. |
| "Lo dejo todo en un archivo, es más fácil." | Hasta que dos tareas lo tocan a la vez. |
| "Este patrón lo vi en un curso." | Usalo cuando aparezca el problema que resuelve. |

## Listo cuando

- [ ] Cada módulo tiene una responsabilidad que se describe en una frase.
- [ ] Las dependencias externas están aisladas detrás de una interfaz o un adaptador.
- [ ] Cada patrón usado resuelve un problema concreto.
