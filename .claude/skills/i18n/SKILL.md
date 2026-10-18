---
name: i18n
description: "Idiomas, fechas y monedas: textos fuera del código, plurales, formatos regionales, zonas horarias y monedas sin decimales como el guaraní. Usar si hay varios idiomas o países, o al manejar fechas y montos (i18n, timezone)."
---

# Idiomas, fechas y monedas

**Principio:** aunque hoy haya un solo idioma, las fechas, las horas y los montos ya dependen de la región.

## Cómo

1. **Fechas y horas:** guardalas en UTC y mostralas en la zona horaria del usuario o del negocio (por ejemplo, `America/Asuncion`), con cuidado en los cambios de horario.
2. **Formatos** con las funciones de la plataforma (`Intl` en JavaScript, Babel en Python): fecha, número y moneda según la región (`es-PY`, `es-AR`, `en-US`).
3. **Monedas** con su código explícito (PYG, ARS, USD) y la cantidad de decimales de cada una: el guaraní, por ejemplo, no usa decimales.
4. **Si hay más de un idioma:** los textos van en archivos de traducción con claves, nunca concatenando frases, y los plurales con las reglas de la librería (por ejemplo, i18next o el sistema del framework).
5. **Diseño que aguante textos más largos** y, si hiciera falta, idiomas que se escriben de derecha a izquierda.
6. **Idioma elegible por el usuario** y recordado; lo que detecta el navegador es solo una sugerencia.
7. **Tests** con más de una zona horaria y con fechas límite (fin de mes, cambio de horario).

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es solo para Paraguay." | Igual tenés zona horaria, una moneda sin decimales y usuarios que viajan. |
| "Concateno 'Tenés ' + n + ' turnos'." | Con un turno queda mal, y no se puede traducir. |
| "Guardo la hora local, es más fácil." | Hasta el primer cambio de horario o el primer usuario de otro país. |

## Listo cuando

- [ ] Las fechas se guardan en UTC y se muestran en la zona correcta.
- [ ] Números, fechas y montos tienen formato regional.
- [ ] Si hay varios idiomas, ningún texto visible está escrito en el código.
