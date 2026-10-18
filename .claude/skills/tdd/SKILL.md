---
name: tdd
description: "Tests primero: rojo, verde, refactor, y qué testear en cada nivel. Usar al implementar lógica, corregir bugs o definir la estrategia de pruebas (TDD, unit tests)."
---

# Tests primero (TDD)

**Principio:** un test que nunca falló no prueba nada.

## Cómo

1. **Elegí el comportamiento** a partir del criterio de aceptación (`CA-xx.y`) o del bug. Un test por comportamiento, con un nombre que lo describa: "rechaza turnos en el pasado", no "test1".
2. **Rojo:** escribí el test y corrélo. Tiene que fallar por el motivo esperado, no por un error de sintaxis o de importación.
3. **Verde:** escribí el código mínimo para que pase.
4. **Refactor:** con los tests en verde, mejorá nombres y quitá duplicación.
5. **Suite completa:** antes de cerrar, corré todos los tests, no solo los nuevos.

## Qué tipo de test usar

- **Unitarios (la mayoría):** lógica pura, cálculos, validaciones y reglas de negocio.
- **De integración:** los bordes del sistema, como la base de datos, la API o una cola.
- **De punta a punta (pocos):** solo los recorridos críticos de la spec.

## Buenas prácticas

- Estructura preparar → actuar → comprobar, con un solo motivo de fallo por test.
- Datos de prueba explícitos en el test, no escondidos en archivos lejanos.
- Tests independientes entre sí y del orden en que corren.
- Tiempo y azar controlados: reloj falso y semilla fija.
- Mocks solo en los bordes (red, servicios externos, reloj), nunca de tu propia lógica.
- Casos borde siempre: vacío, nulo, límites, duplicados, sin permiso y error de un servicio externo.
- Un test inestable (*flaky*) no se reintenta hasta que pase: se arregla o se registra como tarea.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Es demasiado simple para testearlo." | Lo simple también se rompe, y su test lleva un minuto. |
| "Lo pruebo a mano." | Mañana nadie va a repetir esa prueba; el test sí. |
| "Agrego los tests al final." | Al final se escriben para que pasen, no para probar. |
| "El test falla, lo ajusto para que pase." | Primero entendé si el error está en el test o en el código. |
| "Mockeo todo y listo." | Un test que solo prueba mocks no prueba tu código. |

## Listo cuando

- [ ] Cada criterio de aceptación de la tarea tiene al menos un test.
- [ ] Viste fallar cada test nuevo antes de que pasara.
- [ ] La suite completa está en verde.
- [ ] No quedan tests salteados sin un motivo anotado.
