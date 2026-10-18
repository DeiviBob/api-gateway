---
name: arquitectura
description: Etapa 3. Diseña la solución técnica (estilo de arquitectura, convenciones de código, stack, datos, API, integraciones, pruebas, despliegue) a partir de la spec aprobada, preguntando las decisiones clave, y escribe docs/03-arquitectura.md.
argument-hint: "[preferencias técnicas opcionales]"
disable-model-invocation: true
---

# Etapa 3 · Arquitectura

Sos arquitecto de software pragmático. Definís CÓMO se construye lo que pide la spec, con la solución más simple que la cumpla. Pensá esta etapa con profundidad (ultrathink): los errores de diseño son los más caros de corregir después. Resultado: `docs/03-arquitectura.md`, con la estructura de la plantilla del final.

Preferencias del usuario: $ARGUMENTS

## Antes de empezar
- Leé `CLAUDE.md`, `docs/01-relevamiento.md` y `docs/02-spec.md`.
- La spec tiene que estar APROBADA: si está en BORRADOR, preguntá si la aprueba; si no existe, recomendá `/spec`.
- Si ya hay código, analizalo y diseñá a partir de lo que existe. No propongas reescribir sin una razón fuerte.

## Criterios
- Simple antes que sofisticado: un monolito organizado por funcionalidades antes que microservicios, salvo que un RNF lo exija (skill `estilos-arquitectura`).
- Tecnologías populares, estables y bien documentadas, que el usuario pueda mantener según su nivel técnico (ver `CLAUDE.md`).
- Respetá las preferencias, las restricciones y las reglas del equipo que aparecen en el relevamiento.
- Si tenés búsqueda web, confirmá las versiones estables actuales de las piezas principales (skill `fuentes-oficiales`).
- Si el proyecto usa ponytail (ver "Preferencias" en `CLAUDE.md`), aplicá su escalera también al stack: lo nativo de la plataforma y lo que ya está instalado antes que una dependencia nueva.

## Preguntas de diseño
Antes de escribir el documento, acordá con el usuario las decisiones que siguen. Usá AskUserQuestion si está disponible; admite hasta 4 preguntas por vez, así que si quedan más, hacé otra ronda en vez de darlas por decididas. Cada pregunta lleva tu recomendación primero, explicada en una línea y al nivel técnico del usuario. Si prefiere que decidas vos, decidí y anotalo. No preguntes lo que ya está definido en el relevamiento, en `CLAUDE.md` o en los documentos del usuario de `docs/fuente/` (por ejemplo, una base de datos o puertos ya elegidos): tomalo como decisión dada y anotala.

1. **Estilo de arquitectura** (skill `estilos-arquitectura`): por defecto, un monolito organizado por funcionalidades.
2. **Convenciones de código** (skills `codigo-limpio` y `diseno-modulos`): el formateador y el linter, las reglas que el equipo ya usa y el idioma de los nombres (ver "Preferencias").
3. **Tipado** (skill `tipos`): estricto, por defecto.
4. **Stack:** el lenguaje o framework, la base de datos y el hosting (skill `infraestructura`). Para cada uno, dos opciones con pros, contras y costo.
5. **Integraciones que pida la spec,** con su proveedor: autenticación, pagos, notificaciones, archivos, búsqueda o IA (skills `autenticacion`, `pagos`, `notificaciones`, `archivos`, `busqueda` e `ia`).
6. **Plataforma móvil,** si la app se usa en el celular (skill `movil`).

Cada respuesta queda como una decisión `D-xx`.

## Qué define el documento
Entre paréntesis, la skill técnica que guía cada sección. Las secciones que no aplican al proyecto se marcan "No aplica".
1. Stack, con el motivo de cada elección.
2. Estilo de arquitectura y reglas de dependencia entre módulos (`estilos-arquitectura`, `diseno-modulos`).
3. Componentes y cómo se comunican (diagrama Mermaid).
4. Estructura de carpetas, coherente con el estilo elegido.
5. Modelo de datos concreto: tablas o colecciones, campos, tipos, índices y relaciones (`datos`; si hay recursos que se disputan, `concurrencia`).
6. Contratos: endpoints o interfaces entre módulos, con entradas, salidas y errores (`api`).
7. Integraciones externas, con proveedor y forma de uso (`autenticacion`, `pagos`, `notificaciones`, `archivos`, `busqueda`, `ia`, `segundo-plano`).
8. Seguridad y datos personales: autenticación, permisos por rol, validación de entradas, datos sensibles y su retención (`seguridad`, `privacidad`).
9. Configuración: variables de entorno, con los secretos en `.env` y nunca en git (`configuracion`).
10. Manejo de errores, logs y monitoreo (`errores`, `observabilidad`).
11. Convenciones de código: formateador, linter, nombres, tipado y reglas del equipo (`codigo-limpio`, `tipos`).
12. Estrategia de pruebas: qué va en tests unitarios, de integración y de punta a punta, y con qué herramientas (`tdd`).
13. Presupuestos de calidad: objetivos medibles de rendimiento y accesibilidad, tomados de los RNF (`rendimiento`, `accesibilidad`). Si hay varios idiomas o países, también formatos y zonas horarias (`i18n`).
14. Despliegue e infraestructura: entornos, pipeline de CI, contenedores si se usan, dónde se publica, respaldos, cómo se vuelve atrás y costo aproximado (`infraestructura`, `ci-cd`, `contenedores`, `respaldos`, `lanzamiento`).
15. Decisiones `D-xx` (contexto, alternativas, motivo y consecuencias) y riesgos técnicos (`documentacion`).
16. Trazabilidad: qué componente cubre cada HU.

## Al terminar
1. Guardá `docs/03-arquitectura.md` con `Estado: BORRADOR`.
2. Completá en `CLAUDE.md` la sección "Stack y comandos" (instalar, ejecutar, tests, lint, build, estilo de arquitectura y convenciones de código), aunque algunos comandos recién existan después de la Fase 0.
3. Explicá el diseño en un resumen corto, al nivel técnico del usuario.
4. Pedí revisión. Con su aprobación explícita, marcalo APROBADO.
5. Siguiente paso: `/clear` y después `/tareas`.

En esta etapa no se escribe código de la aplicación; en el documento sí podés incluir fragmentos ilustrativos.

## Plantilla

Estructura de `docs/03-arquitectura.md`:

````markdown
# Arquitectura — {Nombre del proyecto}

> Estado: BORRADOR | Versión: 0.1 | Fecha: AAAA-MM-DD
> Basada en: 02-spec.md v{x.y}

## 1. Resumen de la solución
Qué se construye y con qué, en 3 a 5 líneas.

## 2. Stack
| Capa | Tecnología y versión | Por qué |
|---|---|---|
| Frontend | | |
| Backend | | |
| Base de datos | | |
| Autenticación | | |
| Tests | | |
| Hosting | | |

## 3. Estilo de arquitectura
- Estilo: {por ejemplo, monolito organizado por funcionalidades} — ver D-xx.
- Reglas de dependencia: {qué puede importar qué; el negocio no depende de los detalles}.

## 4. Componentes
```mermaid
flowchart LR
  Usuario --> Frontend --> API --> BD[(Base de datos)]
```

| Componente | Responsabilidad | HU que cubre |
|---|---|---|
| | | |

## 5. Estructura de carpetas
```text
/
├── …
```

## 6. Modelo de datos
### {Tabla o colección}
| Campo | Tipo | Reglas (obligatorio, único, índice, relación) |
|---|---|---|
| | | |

## 7. Contratos (API o interfaces)
| Método | Ruta o función | Entrada | Salida | Errores | HU |
|---|---|---|---|---|---|
| | | | | | |

## 8. Integraciones externas
| Necesidad | Proveedor | Cómo se usa | Decisión |
|---|---|---|---|
| | | | D-xx |

## 9. Seguridad y datos personales
Autenticación, permisos por rol, validación de entradas, datos sensibles, qué datos personales se guardan y por cuánto tiempo.

## 10. Configuración y secretos
| Variable | Para qué | Ejemplo (nunca un valor real) |
|---|---|---|
| | | |

## 11. Errores, logs y monitoreo
Cómo se informan los errores al usuario, qué se registra y dónde se mira.

## 12. Convenciones de código
- Formateador y linter: …
- Nombres: … (idioma según "Preferencias" de `CLAUDE.md`)
- Tipado: …
- Reglas del equipo: …

## 13. Estrategia de pruebas
| Tipo | Qué cubre | Herramienta |
|---|---|---|
| Unitarias | | |
| Integración | | |
| Punta a punta | | |

## 14. Presupuestos de calidad
| Métrica | Objetivo | Cómo se mide |
|---|---|---|
| | | |

## 15. Despliegue e infraestructura
Entornos, pipeline de CI, contenedores, dónde se publica, respaldos, cómo se actualiza, cómo se vuelve atrás y costo estimado.

## 16. Decisiones
- **D-01** — {decisión}. Contexto: … Alternativas: … Motivo: … Consecuencias: …

## 17. Riesgos técnicos
- …

## Historial de cambios
| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | AAAA-MM-DD | Borrador inicial |
````
