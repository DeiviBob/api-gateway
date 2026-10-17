# Relevamiento — API Gateway

> Estado: APROBADO | Versión: 1.0 | Fecha: 2026-10-17

Fuente: `docs/fuente/especificacion-api-gateway.md` (spec técnica del 2026-10-17, autor @Devi).

## 1. Problema y objetivo

| Tema | Detalle |
|---|---|
| Problema | Los clientes hablan con muchos microservicios; cada uno repite CORS, auth, límites y resiliencia. |
| Solución | Un único punto de entrada que enruta y aplica políticas comunes, reconfigurable en caliente sin reiniciar. |
| Éxito | Registrar un servicio y cambiar rutas, pesos, límites y upstreams sin cortes, en todas las instancias en < 5 s. |

## 2. Usuarios y actores

| Actor | Qué hace |
|---|---|
| Cliente final | Llama a la API pública con JWT. |
| Socio / integración M2M | Llama con API key. |
| Servicio (microservicio) | Se registra solo al arrancar (`POST /gateway/register`) y publica su OpenAPI con `x-gateway-*`. |
| Operador (rol admin) | Gestiona rutas, pesos, límites, upstreams, servicios y API keys. |
| Operador (rol lectura) | Solo consulta (GET). |
| Health poller | Actor interno: activa/desactiva servicios según su salud. |
| Prometheus / orquestador | Raspa `/metrics`; usa `/healthz` y `/readyz`. |

## 3. Alcance

**Dentro (decidido por el usuario: todo, incluida la sección 13).**

| Bloque | Resumen | Sección spec |
|---|---|---|
| Pipeline de 8 etapas | Logging, CORS, SizeLimit, RouteMatch, Auth, RateLimit, Filters, Proxy | 4 |
| Auth por ruta | `jwt` (secreto o JWKS), `apikey`, `none`; extensible | 5 |
| Enrutamiento | Prefijo más largo, canary por peso, varias instancias, reescritura de path, WebSocket | 6 |
| Resiliencia | Rate limit distribuido, timeout y reintentos, circuit breaker, health poller | 7 |
| API de administración | 18 endpoints, 2 roles, auditoría | 3, 8 |
| Registro y auto-descubrimiento | Desde OpenAPI 3.x, respeta lo editado a mano | 9 |
| Configuración y migraciones | Solo variables de entorno; migraciones con subida y bajada | 10, 12.1 |
| Observabilidad | Logs JSON, 9 métricas, 10 alertas, trazas OTLP | 11 |
| Despliegue | Imagen < 20 MB, compose local con Prometheus, apagado ordenado | 12 |
| Deseables (sección 13) | Canary por header/cookie, enrutamiento por host, caché de respuestas, compresión, TLS/mTLS a upstreams, listas de IPs, validación contra OpenAPI, gRPC/HTTP2 | 13 |

**Fuera** (sección 1 de la spec): TLS de clientes, mTLS en administración, auth por introspección OAuth2/mTLS de clientes (solo dejar la interfaz), balanceo dentro de una conexión WebSocket, interfaz gráfica, transformación del body.

## 4. Restricciones

| Tipo | Restricción |
|---|---|
| Datos | PostgreSQL (fuente de verdad) y Redis (contadores, caché de API keys, lock del poller). |
| Rendimiento | Resolver ruta sin tocar la base de datos, submilisegundo. |
| Disponibilidad | Si Redis cae: rate limit falla abierto y las API keys se validan en la base. |
| Seguridad | API keys solo como hash SHA-256; secretos solo en variables de entorno; puerto 9090 nunca a internet. |
| Empaquetado | Binario estático, imagen < 20 MB, con certificados CA. |
| Lenguaje | **Go** (confirmado por el usuario; no se compara con Rust). |
| Entorno | Por ahora solo local con Docker Compose (12.2). El hosting de producción se define en `/arquitectura`. |
| Usuario | Programador con experiencia: explicaciones breves. |

## 5. Contradicciones y vacíos detectados en la spec

El usuario aceptó todas las propuestas (la 3 y la 4 las confirmó de forma explícita).

| # | Hallazgo | Propuesta |
|---|---|---|
| 1 | **Actor de auditoría.** La sección 3 dice "nombre del token", la 5.5 dice "el rol". Con solo dos tokens fijos no hay nombre propio. | `actor` = `admin`, `readonly` o `health-poller`. |
| 2 | **Desactivación manual vs. por salud.** El health poller reactiva solo los servicios que él desactivó (7.4), pero `services` solo tiene `is_active`. | Agregar un campo `deactivated_by` (`manual` / `health`) al modelo. |
| 3 | **Salud por instancia no está en el modelo.** Los conteos de fallos y "fuera del balanceo" por instancia se mencionan, pero no dónde viven. Con varias instancias del gateway, solo una corre el poller. | Guardar el estado de salud por instancia en Redis, y que todas las instancias del gateway lo lean al balancear. **Confirmado.** |
| 4 | **Estado local vs. compartido.** El circuit breaker, la expulsión pasiva y el presupuesto de reintentos no dicen si se comparten entre instancias. | Locales a cada instancia (más simple, sin Redis en el camino caliente). **Confirmado.** |
| 5 | **Apagado.** 2 dice que ambos servidores dejan de aceptar conexiones; 12 dice que `/readyz` pasa a 503 durante el drenaje. | Cerrar el público primero, mantener el de administración durante el drenaje y cerrarlo al final. |
| 6 | **`gateway_config_version`** no está definida. | Un contador de versión que sube en cada reconstrucción de la tabla (por instancia). |
| 7 | **Peso con rutas por método.** El canary compara rutas con el mismo prefijo; si v1 y v2 tienen distintos métodos, el reparto se aplica solo entre las candidatas que pasan el filtro de método. | Aceptar tal cual (ya lo implica 6.1). |
| 8 | **`info.version` del OpenAPI** (9.1) se lee pero no dice qué hace frente al `version` del registro. | Gana el `version` del body; si falta, el del spec. |
| 9 | **Reglas de alerta.** La spec las define, pero no dónde viven. | Entregarlas como archivo de reglas de Prometheus dentro del compose local. |
| 10 | **Sección 13 sin detalle.** Cada deseable tiene una línea de comportamiento; falta, por ejemplo, el modelo de datos de `host`, CIDR y certificados por servicio. | Se detalla en `/spec`; se pregunta lo que cambie el resultado. |

## 6. Supuestos

- Un solo repositorio, un solo binario (dos servidores HTTP en un proceso).
- Los servicios existen y exponen `/openapi.json` y su `health_path`; el gateway no los crea.
- Un balanceador delante termina TLS de clientes.
- Prometheus es el único sistema de métricas.
- "Todo" incluye la sección 13, pero se implementará **después** de las secciones 2 a 12 (ordenado en `/tareas`).

## 7. Riesgos

| Riesgo | Mitigación |
|---|---|
| Alcance grande (spec + 8 deseables). | Tareas pequeñas; núcleo (2–12) primero y deseables al final, cada uno independiente. |
| Consistencia entre instancias (tabla, salud, locks). | Pruebas con 2 instancias en el compose local. |
| Rendimiento del camino caliente. | Tabla inmutable con reemplazo atómico; medir con benchmark. |
| Seguridad (JWT, API keys, headers falsificables). | Revisión con auditor de seguridad en `/verificar`. |
| gRPC/HTTP2 y mTLS agregan complejidad al proxy. | Dejarlos de últimos y aislarlos tras interfaces. |

## 8. Preguntas abiertas

| # | Pregunta | Estado |
|---|---|---|
| 1 | Salud por instancia en Redis (hallazgo 3) y breaker local (hallazgo 4). | Resuelta: confirmadas. |
| 2 | Lenguaje. | Resuelta: Go. |
| 3 | Hosting de producción. | Pendiente, se decide en `/arquitectura`. Por ahora, Docker Compose local. |

## Historial de cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | 2026-10-17 | Borrador inicial desde la spec fuente. |
| 0.2 | 2026-10-17 | Se incorporan las decisiones del usuario: salud en Redis, estado local del breaker, Go, hosting pendiente, aceptación de los 10 hallazgos. |
| 1.0 | 2026-10-17 | Aprobado por el usuario. |
