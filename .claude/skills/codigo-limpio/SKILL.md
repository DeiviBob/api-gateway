---
name: codigo-limpio
description: "Código limpio: nombres que explican, funciones cortas, poco anidamiento, sin números mágicos, comentarios del porqué y convenciones con linter y formateador. Usar al escribir o revisar código (clean code)."
---

# Código limpio

**Principio:** el código se lee muchas más veces de las que se escribe.

## Cómo

1. **Nombres que dicen qué es o qué hace:** `turnosDisponibles`, no `data2`. Verbos para las funciones (`reservarTurno`), sustantivos para los datos, y nada de abreviaturas raras. El idioma de los nombres es el que indica "Preferencias" en `CLAUDE.md`.
2. **Funciones cortas que hacen una sola cosa,** con pocos parámetros. Si son más de tres o cuatro, agrupalos en un objeto.
3. **Poco anidamiento:** salí temprano con cláusulas de guarda en vez de poner un `if` dentro de otro.
4. **Sin números ni textos mágicos:** usá constantes con nombre, como `MAX_TURNOS_POR_DIA`.
5. **Sin efectos escondidos:** una función que se llama `calcular…` no guarda nada en la base.
6. **Comentarios para el porqué, no para el qué.** Borrá el código comentado: para eso está git.
7. **Errores explícitos,** nunca silenciados (skill `errores`).
8. **Consistencia:** un formateador y un linter configurados en el proyecto (por ejemplo, Prettier con ESLint, o Ruff), que corren en el editor y en el CI. Las convenciones del proyecto mandan sobre los gustos personales.
9. **Regla del boy scout:** dejá el código que tocás un poco mejor de lo que estaba, sin salirte de la tarea.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Ya sé lo que significa `x`." | Hoy sí. Dentro de un mes, ni vos. |
| "Sin el linter voy más rápido." | Escribís más rápido, pero leer y revisar se vuelve más lento. |
| "Dejo el código comentado por si lo necesito." | Para eso está git. |

## Listo cuando

- [ ] Los nombres se entienden sin leer la implementación.
- [ ] El linter y el formateador pasan sin advertencias nuevas.
- [ ] No hay código comentado, números mágicos ni funciones con varias responsabilidades.
