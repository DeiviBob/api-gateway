---
name: tipos
description: "Tipado estricto y validación en los bordes: TypeScript estricto o type hints, sin any, y esquemas (Zod, Pydantic) para todo dato que entra. Usar al definir modelos, contratos o leer datos externos (TypeScript, typing)."
---

# Tipos y validación de datos

**Principio:** dentro del código, los tipos garantizan la forma de los datos; en los bordes, la validación la comprueba.

## Cómo

1. **Modo estricto:** `strict` en TypeScript; type hints y un verificador (mypy o pyright) en Python; lo equivalente en otros lenguajes.
2. **Nada de `any`** (o su equivalente) sin un comentario que explique por qué. Preferí `unknown` y validá.
3. **Validá todo lo que entra de afuera** (peticiones, formularios, archivos, respuestas de APIs externas, variables de entorno) con un esquema, por ejemplo Zod en TypeScript o Pydantic en Python. Derivá el tipo del esquema para no definirlo dos veces.
4. **Modelá los estados posibles con tipos:** uniones con un campo que las distingue (`{ estado: "confirmado" } | { estado: "cancelado", motivo: string }`) en vez de muchos campos opcionales.
5. **Tipos compartidos** entre front y back si están en el mismo repositorio, o generados a partir del contrato de la API.
6. **El chequeo de tipos corre en el CI** (skill `ci-cd`).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Le pongo any y sigo." | Apagás el chequeo justo donde hacía falta. |
| "La API externa siempre manda lo mismo." | Hasta que cambia; validá la respuesta. |
| "Los tipos me frenan." | Te frenan ahora para no frenarte en producción. |

## Listo cuando

- [ ] El chequeo de tipos estricto pasa sin errores.
- [ ] Todo dato externo pasa por un esquema de validación.
- [ ] No hay `any` sin justificar.
