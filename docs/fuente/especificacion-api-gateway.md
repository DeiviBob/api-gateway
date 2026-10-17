# Especificación técnica — API Gateway

Oct 17, 2026 · @Devi

## 1. Resumen y alcance

El API Gateway es el único punto de entrada para todo el tráfico de clientes hacia los microservicios de la plataforma. Recibe cada request, decide a qué servicio va, aplica las políticas comunes (CORS, límites de tamaño y de tasa, autenticación, transformación de headers, resiliencia) y la reenvía. Los servicios se registran y reconfiguran en caliente, sin reiniciar el gateway.

Esta especificación describe el comportamiento requerido, independiente del lenguaje de implementación. Las secciones 2 a 12 son obligatorias; la sección 13 reúne requisitos deseables.

**Objetivos**

- Un solo punto de entrada con reconfiguración dinámica, aplicada en todas las instancias del gateway.
- Autenticación por ruta: `jwt` (secreto compartido o claves públicas de un proveedor de identidad), `apikey` o `none`, extensible a nuevos proveedores.
- Resolución de rutas sin consultar la base de datos en cada request.
- Despliegues canary por peso y balanceo entre las instancias sanas de un servicio.
- Rate limiting distribuido por cliente y por consumidor, circuit breaker, reintentos acotados y timeouts por ruta.
- Proxy de WebSocket.
- API de administración con roles y registro de auditoría.
- Logs estructurados, métricas, trazas distribuidas y alertas para todas las condiciones críticas.

**Fuera de alcance**

- Terminación TLS de los clientes (la hace un balanceador delante del gateway).
- mTLS en la API de administración.
- Proveedores de autenticación por introspección OAuth2 o mTLS de clientes (la interfaz de proveedores debe permitir agregarlos).
- Balanceo dentro de una conexión WebSocket (cada conexión va a un solo upstream).
- Interfaz gráfica de administración.
- Transformación del body de requests o respuestas (solo headers).

## 2. Arquitectura

El gateway es un solo proceso con dos servidores HTTP, una base de datos relacional como fuente de verdad y un almacén clave-valor en memoria para estado compartido entre instancias.

&#91;embedded content: arquitectura · camino caliente arriba, camino frío abajo\]

Arriba, el tráfico de clientes pasa por el servidor público, que solo lee la tabla en memoria y Redis. Abajo, la administración y el health poller escriben en la base de datos y reconstruyen la tabla.

| Componente | Puerto | Responsabilidad |
| --- | --- | --- |
| Servidor público (proxy) | 8080 (configurable) | Recibe todo el tráfico de clientes y lo pasa por el pipeline. |
| Servidor de administración | 9090 (fijo) | Registro de servicios, gestión de rutas y API keys, métricas, health check. Nunca se expone a internet. |
| Base de datos relacional (PostgreSQL) | — | Persiste servicios, rutas y API keys. Solo se consulta en el camino frío y para validar API keys sin caché. |
| Almacén clave-valor (Redis) | — | Contadores de rate limiting y caché de API keys. Compartido entre instancias del gateway. |
| Tabla de rutas en memoria | — | Copia de las rutas activas. Es lo único que se consulta para enrutar. |
| Health poller | — | Tarea de fondo que revisa la salud de cada instancia de cada servicio cada 30 s (sección 7.4). |

**Camino caliente y camino frío.** El camino caliente es cada request de cliente: debe resolverse sin tocar la base de datos. El camino frío son las operaciones de administración y el health poller: escriben en la base de datos y después reconstruyen la tabla de rutas.

**Tabla de rutas en memoria.**

- Se carga completa desde la base de datos al arrancar, antes de aceptar tráfico.
- Contiene solo las rutas de servicios activos (`is_active = true`).
- Se reconstruye entera después de cada escritura: alta, edición o baja de rutas, registro, baja o desactivación de servicios, cambios de peso, rate limit o upstreams, y cambios del health poller.
- El reemplazo es atómico: las lecturas concurrentes ven la tabla vieja o la nueva, nunca una mezcla.
- Varias lecturas concurrentes no se bloquean entre sí.
- **Todas las instancias del gateway mantienen la misma tabla.** Cada escritura publica un aviso de cambio (por ejemplo LISTEN/NOTIFY de la base o pub/sub del almacén) y cada instancia, al recibirlo, recarga su tabla desde la base. Como respaldo, cada instancia recarga cada 30 s. Un cambio llega a todas las instancias en menos de 5 s.

**Arranque.** En este orden: cargar configuración, conectar a la base de datos (si falla, el proceso termina), aplicar migraciones pendientes (si falla, termina), conectar al almacén clave-valor, iniciar el health poller, cargar la tabla de rutas (si falla, termina) y abrir ambos servidores. Mientras la tabla no esté cargada, \`/readyz\` responde 503.

**Apagado.** Al recibir SIGTERM o SIGINT, ambos servidores dejan de aceptar conexiones y esperan hasta 15 s a que terminen las requests en curso.

**Timeouts de los servidores.**

| Servidor | Lectura | Escritura | Inactividad |
| --- | --- | --- | --- |
| Público | 10 s | 60 s | 120 s |
| Administración | 5 s | — | — |

## 3. Modelo de datos

Hay cuatro entidades. Un servicio tiene muchas rutas; borrar un servicio borra sus rutas y sus API keys en cascada. El registro de auditoría nunca se borra.

### Servicio (`services`)

| Campo | Tipo | Por defecto | Descripción |
| --- | --- | --- | --- |
| `id` | UUID | generado | Identificador. |
| `name` | texto, único | — | Nombre del servicio, por ejemplo `order-service`. Clave para re-registrar. |
| `version` | texto | — | Versión declarada por el servicio. |
| `upstream_url` | texto | — | URL base del servicio. Se usa para el health check y el auto-descubrimiento. |
| `health_path` | texto | `/health` | Ruta del health check. |
| `is_active` | booleano | `true` | Si es `false`, sus rutas no están en la tabla en memoria. |
| `api_version` | texto | `v1` | Versión de API. |
| `cb_max_failures` | entero | 5 | Fallos consecutivos que abren el circuit breaker. |
| `cb_cooldown_seconds` | entero | 30 | Segundos que el circuito queda abierto antes de probar. |
| `health_fail_threshold` | entero | 3 | Health checks fallidos consecutivos antes de desactivar el servicio. |
| `registered_at` | fecha y hora | ahora | Último registro. |

### Ruta (`routes`)

| Campo | Tipo | Por defecto | Descripción |
| --- | --- | --- | --- |
| `id` | UUID | generado | Identificador. Estable: no cambia al re-registrar el servicio. |
| `service_id` | UUID | — | Servicio dueño. |
| `source` | `openapi` · `manual` | — | Cómo nació la ruta. El auto-descubrimiento solo toca las `openapi`. |
| `path_pattern` | texto | — | Ruta pública, puede tener parámetros: `/api/v1/orders/{id}`. |
| `upstream_url` | texto | — | Primer upstream; se mantiene por compatibilidad. |
| `upstream_urls` | lista de texto | `[upstream_url]` | Todas las instancias del upstream. |
| `allowed_methods` | lista de texto | vacía | Métodos HTTP aceptados. Vacía = todos. |
| `strip_prefix` | booleano | `true` | Si se quita el prefijo público antes de reenviar. |
| `auth_type` | texto | `jwt` | `jwt`, `apikey` o `none`. |
| `auth_scopes` | lista de texto | vacía | Scopes requeridos; todos deben estar presentes. |
| `rate_limit_rpm` | entero | 0 | Requests por minuto por cliente. 0 = sin límite. |
| `timeout_ms` | entero | 5000 | Timeout por intento hacia el upstream. |
| `retry_count` | entero | 2 | Reintentos adicionales (2 = hasta 3 intentos). |
| `filters` | JSON | `[]` | Lista de filtros `{name, args}`. |
| `weight` | entero 0–100 | 100 | Peso para canary entre rutas con el mismo prefijo. |
| `pinned_fields` | lista de texto | vacía | Campos editados a mano que el auto-descubrimiento no debe pisar. |

### API key (`api_keys`)

| Campo | Tipo | Por defecto | Descripción |
| --- | --- | --- | --- |
| `id` | UUID | generado | Identificador. |
| `key_hash` | texto, único | — | SHA-256 en hexadecimal de la clave. La clave en claro nunca se guarda. |
| `service_id` | UUID | nulo | Servicio al que pertenece (opcional). |
| `name` | texto | — | Nombre del consumidor, por ejemplo `partner-acme`. |
| `scopes` | lista de texto | vacía | Scopes otorgados. |
| `rate_limit_rpm` | entero | 0 | Límite del consumidor sumando todas las rutas. 0 = sin límite propio. |
| `is_active` | booleano | `true` | `false` = revocada. |
| `expires_at` | fecha y hora | nulo | Vencimiento. Nulo = no vence. |
| `rotated_from` | UUID | nulo | Clave a la que reemplaza, si nació de una rotación. |
| `created_at` | fecha y hora | ahora | Creación. |
| `last_used_at` | fecha y hora | nulo | Último uso exitoso. Se actualiza en segundo plano. |

**Formato de la clave.** `gw_` seguido de 64 caracteres hexadecimales (32 bytes aleatorios de una fuente criptográfica, 256 bits de entropía).

### Auditoría (`audit_log`)

Una fila por cada escritura de la API de administración, incluidas las rechazadas por falta de permisos.

| Campo | Tipo | Descripción |
| --- | --- | --- |
| `id` | UUID | Identificador. |
| `at` | fecha y hora | Momento de la operación. |
| `actor` | texto | Nombre del token de administración que la hizo. Nunca el token. |
| `action` | texto | Por ejemplo `route.update_weight`, `apikey.revoke`. |
| `target` | texto | Id o nombre del recurso afectado. |
| `before` | JSON | Estado previo (nulo en altas). Sin secretos. |
| `after` | JSON | Estado nuevo (nulo en bajas). Sin secretos. |
| `result` | texto | `ok`, `denied` o `error`. |
| `request_id` | texto | Para cruzar con los logs. |

## 4. Pipeline de una request

Toda request al servidor público pasa por ocho etapas en orden fijo. Cada etapa puede cortar la cadena respondiendo ella misma; si lo hace, las siguientes no se ejecutan. Solo la última etapa (Proxy) produce la respuesta en el flujo normal.

| # | Etapa | Corta con | Cuándo |
| --- | --- | --- | --- |
| 1 | Logging | — | Nunca corta. Envuelve a todas las demás. |
| 2 | CORS | 403 · 204 | Origen no permitido · preflight respondido. |
| 3 | SizeLimit | 413 | Body mayor que `MAX_BODY_BYTES`. |
| 4 | RouteMatch | 404 | Ninguna ruta coincide con path y método. |
| 5 | Auth | 401 · 403 | Credencial ausente, inválida, vencida o revocada · scopes insuficientes. |
| 6 | RateLimit | 429 | El cliente o el consumidor superó su límite. |
| 7 | Filters | — | Nunca corta. |
| 8 | Proxy | 503 · 502 · 504 | Circuito abierto · upstream sin respuesta válida · se agotó el tiempo total. |

Las respuestas de error son texto plano con un mensaje corto (por ejemplo `route not found`, `rate limit exceeded`).

### 4.1 Logging

- Antes de continuar: registra la hora de inicio y genera un `request_id` aleatorio (mínimo 64 bits, en hexadecimal). Si la request trae `X-Request-ID`, lo reutiliza.
- Pone `X-Request-ID` en la respuesta al cliente, incluidas las respuestas de error de cualquier etapa.
- Pone `X-Request-ID` en los headers que se envían al upstream.
- Al terminar la cadena: emite una línea de log y actualiza las métricas (sección 11).
- El status se toma de la respuesta realmente escrita. El envoltorio que lo captura debe conservar las capacidades del writer original (tomar la conexión para WebSocket, flush para streaming).

### 4.2 CORS

- Sin header `Origin`: no es una request CORS; continúa sin cambios.
- `Origin` no incluido en `CORS_ORIGINS`: responde **403** `origin not allowed`.
- `Origin` permitido: agrega a la respuesta
  - `Access-Control-Allow-Origin: <el origen recibido>`
  - `Access-Control-Allow-Credentials: true` (solo si el origen está listado explícitamente, nunca con comodín)
  - `Access-Control-Allow-Headers: Authorization, Content-Type, X-API-Key, X-Request-Id, Accept, Origin` más los configurados
  - `Access-Control-Allow-Methods: GET, POST, PUT, PATCH, DELETE, OPTIONS`
  - `Vary: Origin`
- Método `OPTIONS` con origen permitido (preflight): agrega `Access-Control-Max-Age: 3600` y responde **204** sin llegar al upstream.
- CORS va antes de RouteMatch y Auth para que el preflight no reciba 404 ni 401.
- El gateway es el único responsable de CORS: los headers `Access-Control-*` que vengan del upstream se descartan.

### 4.3 SizeLimit

- Si `Content-Length` declara más de `MAX_BODY_BYTES` (por defecto 10 MB): responde **413** `request body too large`.
- Si no hay `Content-Length` (chunked), el body se lee con un límite: al superarlo, la lectura falla y la request no llega completa al upstream.

### 4.4 RouteMatch

Busca la ruta en la tabla en memoria (sección 6). Sin coincidencia responde **404** `route not found`.

### 4.5 Auth

Detalle en la sección 5. Si autentica, deja en el contexto de la request el `user_id` y los scopes del llamador. Va antes de RateLimit para que el límite pueda aplicarse por usuario y por consumidor.

### 4.6 RateLimit

Detalle en la sección 7.1. Si la ruta no tiene límite y el consumidor tampoco, la etapa no hace nada.

### 4.7 Filters

Trabaja sobre una copia de los headers de la request que se enviará al upstream. Aplica los filtros de la ruta en orden; un nombre de filtro desconocido se ignora.

| Filtro | Argumentos | Efecto |
| --- | --- | --- |
| `AddRequestHeader` | `name`, `value` | Fija el header `name` con `value`. |
| `RemoveRequestHeader` | `name` | Quita el header `name`. |
| `InjectUserHeaders` | — | Si hay usuario autenticado, fija `X-User-ID` y `X-User-Scopes`. |

Siempre, antes de aplicar filtros, el gateway elimina `X-User-ID` y `X-User-Scopes` que haya enviado el cliente, para que nadie pueda hacerse pasar por otro usuario ante el upstream.

### 4.8 Proxy

Detalle del reenvío, reintentos y circuit breaker en las secciones 6 y 7.

- URL de destino: un upstream de la ruta + path (con el prefijo público quitado si `strip_prefix`) + la query string original.
- Headers al upstream: la copia filtrada, más `X-Forwarded-For` (IP del cliente, agregada a la cadena existente), `X-Forwarded-Host` (host original) y `X-Forwarded-Proto` (`http` o `https`).
- Se eliminan los headers hop-by-hop en ambas direcciones: `Connection`, `Proxy-Connection`, `Keep-Alive`, `Proxy-Authenticate`, `Proxy-Authorization`, `TE`, `Trailer`, `Transfer-Encoding`, `Upgrade`.
- La respuesta del upstream se devuelve con su status, sus headers y su body sin modificar, salvo lo indicado arriba.

## 5. Autenticación y autorización

Cada ruta declara un `auth_type`. La etapa Auth delega en el proveedor registrado para ese tipo y falla cerrada: un tipo desconocido se rechaza.

| `auth_type` | Para quién | Credencial |
| --- | --- | --- |
| `jwt` | Usuarios finales | `Authorization: Bearer <token>` |
| `apikey` | Socios B2B, integraciones máquina a máquina, scripts | `X-API-Key: <clave>` o query `?api_key=<clave>` |
| `none` | Endpoints públicos | Ninguna; la etapa no hace nada. |
| otro valor | — | Responde **401** `unsupported auth type`. |

### 5.1 Contrato de proveedor

Un proveedor recibe la request y la ruta, y devuelve una identidad (`user_id`, `scopes`) o un error. Agregar un tipo nuevo (JWKS, OAuth2, mTLS) solo requiere implementar ese contrato y registrarlo.

### 5.2 Autorización por scopes

- Si la ruta no declara scopes, cualquier identidad válida pasa.
- Si declara scopes, la identidad debe tenerlos **todos**.
- Faltan scopes: **403** `unauthorized: insufficient scopes`.
- Cualquier otro fallo de autenticación: **401** `unauthorized: <motivo>`.

### 5.3 Proveedor JWT

- Lee `Authorization`. Ausente: 401 `missing Authorization header`. Sin forma `Bearer <token>` (sin distinguir mayúsculas en `Bearer`): 401 `expected 'Bearer <token>'`.
- Verifica la firma en uno de dos modos, según la configuración:
  - **Secreto compartido:** HMAC-SHA256 con `JWT_SECRET`.
  - **Proveedor de identidad:** RS256 o ES256 con las claves públicas del endpoint JWKS (`JWT_JWKS_URL`). Elige la clave por el `kid` del token. Guarda las claves 10 min; ante un `kid` desconocido vuelve a descargar el JWKS, como máximo una vez por minuto.
- Rechaza cualquier algoritmo distinto del configurado, incluido `none`.
- `exp` es obligatorio. Valida `exp` y `nbf` con 60 s de tolerancia de reloj.
- Si está configurado `JWT_ISSUER`, el claim `iss` debe coincidir exactamente.
- Si está configurado `JWT_AUDIENCE`, el claim `aud` debe contenerlo.
- Cualquier fallo de firma o de claims: 401 `invalid token`.
- Identidad resultante: `user_id` = claim `sub`; `scopes` = claim `scopes` (lista) o claim `scope` (texto separado por espacios).

### 5.4 Proveedor de API key

1. Toma la clave de `X-API-Key`; si no está, del parámetro `api_key` de la query. Ausente: 401 `missing API key`.
2. Calcula el SHA-256 de la clave.
3. Busca en caché la entrada `apikey:<hash>`. Si existe, la usa.
4. Si no, busca en la base de datos por `key_hash`. No existe: 401 `invalid API key`.
5. Guarda el resultado en caché por **60 s**, esté activa, vencida o revocada (así una clave inválida tampoco golpea la base de datos).
6. Revocada (`is_active = false`): 401 `API key is revoked`.
7. Vencida (`expires_at` en el pasado): 401 `API key is expired`.
8. Verifica scopes (5.2).
9. Actualiza `last_used_at` en segundo plano, sin demorar la respuesta (timeout 2 s).
10. El parámetro `api_key` se quita de la query antes de reenviar al upstream.

Identidad resultante: `user_id` = `apikey:<name>`; `scopes` = los de la clave.

**Revocación.** Al revocar una clave por la API de administración, se borra su entrada de caché en el mismo momento, así que deja de funcionar sin esperar los 60 s.

### 5.5 Autenticación de la API de administración

- Todos los endpoints del puerto de administración exigen `Authorization: Bearer <token>`, excepto `GET /healthz` y `GET /readyz`.
- Hay dos roles, cada uno con su token configurado por variable de entorno:
  - **admin** (`ADMIN_TOKEN`): todas las operaciones.
  - **lectura** (`ADMIN_READONLY_TOKEN`, opcional): solo métodos GET.
- Sin header: 401 `unauthorized: missing Authorization header`.
- Formato incorrecto: 401 `unauthorized: expected 'Bearer <token>'`.
- Token desconocido: 401 `unauthorized: invalid token`.
- Token de lectura en una escritura: **403** `forbidden: read-only token`.
- La comparación del token es de tiempo constante.
- Cada escritura, aceptada o rechazada, queda en el registro de auditoría (sección 3) con el rol como `actor`.
- El body de cualquier request de administración está limitado a `MAX_BODY_BYTES`.

## 6. Enrutamiento

La ruta se elige por el prefijo más largo que coincide con el path, filtrando por método; si varias empatan, decide el peso.

### 6.1 Coincidencia

1. Se descartan las rutas cuyo `allowed_methods` no incluye el método (comparación sin mayúsculas; lista vacía = todos).
2. De cada `path_pattern` se toma el **prefijo estático**: todo lo que va antes del primer `{`. Ejemplos: `/api/v1/users/{id}/orders` → `/api/v1/users/`; `/api/v1/users` → `/api/v1/users`.
3. Coinciden las rutas cuyo prefijo estático es prefijo del path de la request. El prefijo debe terminar en un límite de segmento: `/api/v1/users` coincide con `/api/v1/users` y `/api/v1/users/42`, no con `/api/v1/usersettings`.
4. Gana el prefijo más largo. Ejemplo: con `/api/v1/users` y `/api/v1/users/admin`, el path `/api/v1/users/admin/settings` va a la segunda.
5. Si quedan varias candidatas con el mismo largo, se aplica la selección por peso (6.2).
6. Sin candidatas: 404.

Los parámetros `{...}` no se validan ni se extraen; solo marcan dónde termina el prefijo estático.

### 6.2 Canary por peso

- Dos rutas con el mismo prefijo (por ejemplo, la v1 y la v2 de un servicio) reparten el tráfico en proporción a su `weight`.
- Ejemplo: pesos 95 y 5 → aproximadamente 95 % y 5 % de las requests.
- Peso 0 = la ruta no recibe tráfico (rollback inmediato).
- Si la suma de pesos es 0, se usa la primera candidata.
- La elección se hace por request, de forma aleatoria; no hay afinidad de sesión.
- Un cambio de peso por la API de administración aplica a la request siguiente.

### 6.3 Varias instancias de upstream

- Una ruta puede tener varias URLs en `upstream_urls`. Cada intento elige una instancia **sana** en round-robin.
- Si `upstream_urls` está vacía, se usa `upstream_url`.
- Una instancia es sana si pasó su último health check (7.4) y no está expulsada.
- **Expulsión pasiva:** 5 errores consecutivos de una instancia (red, timeout o 5xx) la sacan del balanceo por 30 s; después vuelve a recibir tráfico.
- Si todas las instancias están fuera, se reparten las requests entre todas igual: es mejor intentar que rechazar sin probar.
- Un reintento prefiere una instancia distinta de la que falló.

### 6.4 Reescritura del path

- Con `strip_prefix = true`, el upstream recibe el path sin el `public_prefix` con que se registró el servicio. Ejemplo: prefijo `/api/v1/orders` y operación `/orders/{id}` en el OpenAPI del servicio → ruta pública `/api/v1/orders/orders/{id}`; la request `/api/v1/orders/orders/42` llega al upstream como `/orders/42`.
- Si el resultado queda vacío, se envía `/`. Siempre empieza con `/`.
- Con `strip_prefix = false`, el path se reenvía completo.
- La query string se reenvía sin cambios.

### 6.5 WebSocket

- Una request es WebSocket si trae `Upgrade: websocket` y `Connection` contiene `upgrade` (sin distinguir mayúsculas). No requiere configuración.
- Pasa por todo el pipeline como cualquier request (CORS, rate limit, auth, circuit breaker).
- El gateway realiza el handshake de upgrade con el upstream reenviando `Sec-WebSocket-Key`, `Sec-WebSocket-Version`, `Sec-WebSocket-Extensions` y `Sec-WebSocket-Protocol`, y devuelve al cliente la respuesta 101 del upstream.
- Upstreams `https` se conectan por TLS (`wss`).
- Después del 101, copia bytes en ambas direcciones hasta que cualquiera de los dos lados cierre.
- La conexión no está sujeta al timeout de escritura del servidor público.
- Si el handshake con el upstream falla: registra un fallo en el circuit breaker y responde **502** `websocket proxy failed`.
- Cada conexión va a un solo upstream; no hay balanceo dentro de la conexión.

## 7. Resiliencia

Cuatro mecanismos protegen al gateway y a los servicios: rate limiting por cliente, timeout y reintentos por ruta, circuit breaker por servicio y health poller en segundo plano.

### 7.1 Rate limiting

- Dos límites independientes, ambos con ventana deslizante de 1 minuto y contadores en el almacén compartido, así valen para todas las instancias del gateway juntas:
  - **Por ruta y cliente:** `rate_limit_rpm` de la ruta. Cliente = `user_id` si está autenticado; si no, la IP.
  - **Por consumidor:** `rate_limit_rpm` de la API key, sumando todas las rutas.
- 0 desactiva el límite correspondiente.
- La IP real se toma de `X-Forwarded-For` solo si la conexión viene de un proxy listado en `TRUSTED_PROXIES`; si no, es la IP de la conexión, sin puerto.
- Al superar cualquiera de los dos: **429** `rate limit exceeded` con `Retry-After` = segundos hasta que vuelva a haber cupo.
- Toda respuesta de una ruta o consumidor con límite lleva `X-RateLimit-Limit`, `X-RateLimit-Remaining` y `X-RateLimit-Reset` (del límite más cercano a agotarse).
- **Falla abierta:** si el almacén no responde, la request pasa, se registra el error y se incrementa una métrica. El gateway no se cae porque el almacén esté lento.

### 7.2 Timeout y reintentos

- Cada intento hacia el upstream tiene el timeout de la ruta (`timeout_ms`, por defecto 5000 ms; si es ≤ 0, 5 s).
- Hasta `retry_count + 1` intentos en total (por defecto 3).
- Espera entre intentos con backoff exponencial: 50 ms, 100 ms, 200 ms...
- Cada intento puede ir a una instancia distinta (6.3).

| Resultado del intento | Acción |
| --- | --- |
| Error de red o timeout | Reintenta. |
| 2xx, 3xx, 4xx | Devuelve la respuesta tal cual. |
| 502, 503, 504 | Reintenta. |
| Otro 5xx (500, 501, 505...) | Devuelve la respuesta tal cual, sin reintentar. |
| Se agotaron los intentos | Responde **502** `upstream unavailable`. |

- Solo se reintentan métodos idempotentes (GET, HEAD, OPTIONS, PUT, DELETE), o cualquier método si el error ocurrió antes de enviar la request.
- El body de la request se conserva y se reenvía completo en cada intento.
- **Tiempo total:** la suma de intentos y esperas no supera `REQUEST_DEADLINE_MS` (por defecto 15 000 ms). Si se agota, se cancela el intento en curso y se responde **504** `gateway timeout`. Ningún intento empieza si no le queda tiempo.
- **Presupuesto de reintentos:** por servicio, los reintentos no pueden superar el 20 % de las requests de los últimos 10 s. Sin presupuesto, se devuelve el resultado del primer intento. Así los reintentos no multiplican la carga sobre un servicio ya caído.

### 7.3 Circuit breaker

Hay un circuit breaker por servicio, compartido por todas sus rutas.

| Estado | Valor en métricas | Comportamiento |
| --- | --- | --- |
| Cerrado | 0 | Deja pasar todo. Cuenta fallos consecutivos. |
| Abierto | 1 | Rechaza todo con **503** `service unavailable`, sin llamar al upstream. |
| Semiabierto | 2 | Deja pasar una sola request de prueba; las demás reciben 503 hasta que la prueba termine. |

Transiciones:

- Cerrado → Abierto: al llegar a `cb_max_failures` fallos (por defecto 5).
- Abierto → Semiabierto: cuando pasaron `cb_cooldown_seconds` (por defecto 30) desde el último fallo.
- Semiabierto → Cerrado: si la prueba tiene éxito; el contador vuelve a 0.
- Semiabierto → Abierto: si la prueba falla.
- Cualquier éxito en estado cerrado reinicia el contador.

Qué cuenta como fallo: agotar los reintentos sin respuesta válida, una respuesta final 5xx, o un handshake WebSocket fallido. Cualquier respuesta menor a 500 cuenta como éxito.

Los parámetros del breaker se toman de la configuración del servicio y un cambio en ella aplica sin reiniciar el gateway.

### 7.4 Health poller

- Cada **30 s** hace `GET <instancia><health_path>` a **cada instancia** de cada servicio (todas sus `upstream_urls`), en paralelo, con timeout de 5 s.
- Sano: cualquier respuesta menor a 500. No sano: error de red, timeout o 5xx.
- Lleva la cuenta de fallos consecutivos por instancia. Un chequeo sano la vuelve a 0 y registra la recuperación.
- Cada fallo se registra con nivel WARN, con el status (o `unreachable`), el conteo y el umbral.
- Una instancia con `health_fail_threshold` fallos consecutivos (por defecto 3) sale del balanceo hasta que vuelva a pasar un chequeo.
- Si **todas** las instancias de un servicio llegan al umbral, el servicio se marca inactivo y sus rutas salen de la tabla (404).
- Los servicios inactivos por salud **se siguen chequeando**; al primer chequeo sano de cualquier instancia se reactivan solos. Un servicio desactivado a mano por la API no se reactiva solo.
- Con varias instancias del gateway, el poller corre en una sola a la vez (lock con vencimiento en el almacén compartido); si esa instancia cae, otra toma el lock.
- Los cambios de estado se publican como cualquier escritura (sección 2) y quedan en el registro de auditoría con `actor = health-poller`.
- Se detiene limpiamente con el apagado del proceso.

## 8. API de administración

Dieciocho endpoints en el puerto 9090. Todos exigen `Authorization: Bearer <ADMIN_TOKEN>` salvo `/healthz` y `/readyz` (5.5), reciben y devuelven JSON salvo indicación, y toda escritura que afecta rutas reconstruye la tabla en memoria antes de responder.

| Método | Path | Qué hace | Éxito |
| --- | --- | --- | --- |
| POST | `/gateway/register` | Registra o actualiza un servicio | 201 |
| GET | `/gateway/routes` | Lista las rutas activas | 200 |
| POST | `/gateway/routes` | Crea una ruta a mano | 201 |
| PATCH | `/gateway/routes/{id}` | Edita campos de una ruta | 200 |
| DELETE | `/gateway/routes/{id}` | Borra una ruta | 200 |
| PATCH | `/gateway/routes/{id}/weight` | Cambia el peso canary | 200 |
| PATCH | `/gateway/routes/{id}/rate-limit` | Cambia el rate limit | 200 |
| PUT | `/gateway/routes/{id}/upstreams` | Reemplaza las instancias de upstream | 200 |
| DELETE | `/gateway/services/{name}` | Borra el servicio, sus rutas y sus API keys | 200 |
| POST | `/gateway/services/{name}/deactivate` | Desactiva el servicio sin borrarlo | 200 |
| POST | `/gateway/apikeys` | Crea una API key | 201 |
| GET | `/gateway/apikeys` | Lista las API keys | 200 |
| DELETE | `/gateway/apikeys/{id}` | Revoca una API key | 200 |
| POST | `/gateway/apikeys/{id}/rotate` | Emite una clave nueva y vence la vieja | 201 |
| GET | `/gateway/audit` | Consulta el registro de auditoría | 200 |
| GET | `/metrics` | Métricas en formato Prometheus | 200 |
| GET | `/healthz` | Liveness: el proceso responde (sin token) | 200 |
| GET | `/readyz` | Readiness: puede atender tráfico (sin token) | 200 · 503 |

Errores comunes a todos: **401** sin token válido; **403** `forbidden: read-only token` si un token de lectura intenta escribir; **400** `invalid request body` si el JSON no se puede leer o falta un campo obligatorio; **404** si el id no existe o no tiene formato válido; **500** si falla la base de datos o la reconstrucción de la tabla. Los mensajes de error son texto plano. Los listados devuelven `[]` cuando no hay elementos y usan nombres de campo en snake\_case.

### POST /gateway/register

```json
{
  "name": "order-service",
  "upstream_url": "http://order-svc:4000",
  "public_prefix": "/api/v1/orders",
  "version": "2.1.0",
  "auto_discover": true,
  "cb_max_failures": 5,
  "cb_cooldown_seconds": 30,
  "health_fail_threshold": 3
}
```

- Obligatorios: `name`, `upstream_url`. Si faltan: **400** `name and upstream_url are required`.
- Opcionales con default: `cb_max_failures` 5, `cb_cooldown_seconds` 30, `health_fail_threshold` 3.
- Upsert por `name`: si existe, actualiza versión, URL, parámetros del breaker y umbral de salud, lo marca activo y renueva `registered_at`.
- Con `auto_discover: true`: descarga el OpenAPI y sincroniza las rutas del servicio con el spec (sección 9.4). Si la descarga o el parseo fallan: **502** `registration failed: ...` y no se cambia nada.
- Con `auto_discover: false`: solo actualiza el servicio; sus rutas se gestionan con los endpoints de rutas.
- Éxito: **201** `{"status": "registered", "routes": <cantidad de rutas del servicio>}`.

### GET /gateway/routes

Devuelve **200** con un arreglo de las rutas cargadas en memoria (solo servicios activos). Cada elemento incluye: id, id y nombre del servicio, `path_pattern`, upstreams, métodos, `strip_prefix`, tipo de auth y scopes, filtros, `rate_limit_rpm`, `timeout_ms`, `retry_count`, parámetros del breaker, `weight`, `health_fail_threshold` y `api_version`.

### POST /gateway/routes

```json
{
  "service_name": "order-service",
  "path_pattern": "/api/v1/orders/{id}",
  "allowed_methods": ["GET"],
  "auth_type": "jwt",
  "auth_scopes": ["read:orders"],
  "timeout_ms": 3000
}
```

- Obligatorios: `service_name` (debe existir) y `path_pattern`. Los demás campos de la ruta (sección 3) son opcionales y toman su valor por defecto; `upstream_urls` por defecto es la `upstream_url` del servicio.
- Valida que `auth_type` sea conocido, `weight` esté entre 0 y 100 y los enteros no sean negativos; si no: **400** con el campo inválido.
- Si ya existe una ruta del mismo servicio con igual `path_pattern` y métodos: **409** `route already exists`.
- La ruta queda marcada como manual: el auto-descubrimiento nunca la modifica ni la borra.
- Éxito: **201** con la ruta creada, incluido su `id`.

### PATCH /gateway/routes/{id}

- Body: cualquier subconjunto de los campos editables de la ruta (todos salvo `id` y `service_id`). Solo cambia los campos enviados.
- Mismas validaciones que la creación.
- Un campo cambiado a mano en una ruta descubierta queda fijado: el próximo auto-descubrimiento no lo pisa.
- Éxito: **200** con la ruta completa actualizada.

### DELETE /gateway/routes/{id}

- Borra la ruta. Si era descubierta, vuelve a crearse en el próximo registro con `auto_discover` salvo que se quite del spec.
- Éxito: **200** `{"status": "deleted"}`.

### DELETE /gateway/services/{name}

- Borra el servicio; sus rutas y API keys se borran en cascada.
- No existe: **404** `service "<name>" not found`.
- Éxito: **200** `{"status": "deregistered"}`.

### POST /gateway/services/{name}/deactivate

- Marca `is_active = false`. Las rutas siguen en la base de datos pero salen de la tabla en memoria.
- Se reactiva re-registrando el servicio.
- No existe: **404**. Éxito: **200** `{"status": "deactivated"}`.

### PATCH /gateway/routes/{id}/weight

- Body: `{"weight": 5}`. Rango 0–100; fuera de rango: **400** `weight must be between 0 and 100`.
- Ruta inexistente: **404** `route not found`.
- Éxito: **200** `{"status": "updated", "weight": 5}`.

### PATCH /gateway/routes/{id}/rate-limit

- Body: `{"rate_limit_rpm": 60}`. Debe ser ≥ 0 (0 desactiva); negativo: **400**.
- Ruta inexistente: **404**.
- Éxito: **200** `{"status": "updated", "rate_limit_rpm": 60}`.

### PUT /gateway/routes/{id}/upstreams

- Body: `{"upstream_urls": ["http://svc-1:3000", "http://svc-2:3000"]}`. Lista vacía: **400** `upstream_urls cannot be empty`.
- Reemplaza la lista completa; `upstream_url` pasa a ser el primer elemento.
- Ruta inexistente: **404**.
- Éxito: **200** `{"status": "updated", "upstream_urls": [...]}`.

### POST /gateway/apikeys

- Body: `{"name": "partner-acme", "service_id": "<uuid>", "scopes": ["read:orders"], "rate_limit_rpm": 1000, "expires_at": "2027-10-17T00:00:00Z"}`.
- `name` obligatorio. `scopes` vacío si se omite. `service_id`, `rate_limit_rpm` y `expires_at` opcionales; `service_id` debe existir y `expires_at` debe ser futuro (si no: **400**).
- Genera la clave (formato en la sección 3) y guarda solo su hash.
- Éxito: **201** con el `id` y la clave en claro, que **no se vuelve a mostrar**:

```json
{ "id": "<uuid>", "key": "gw_3f9a...", "warning": "Store this key now. It will never be shown again." }
```

### GET /gateway/apikeys

**200** con un arreglo ordenado por creación, más nuevas primero. Nunca incluye la clave ni su hash. Sin claves devuelve `[]`.

```json
[{ "id": "...", "name": "partner-acme", "scopes": ["read:orders"], "is_active": true, "created_at": "2026-10-17T14:00:00Z", "last_used_at": null }]
```

### DELETE /gateway/apikeys/{id}

- Marca la clave como revocada (no la borra) y borra su entrada de caché en el acto.
- No existe: **404** `api key not found`.
- Éxito: **200** `{"status": "revoked"}`.

### POST /gateway/apikeys/{id}/rotate

- Body opcional: `{"grace_seconds": 86400}` (por defecto 24 h).
- Crea una clave nueva con el mismo nombre, scopes, servicio, límite y vencimiento, con `rotated_from` = la clave vieja.
- Fija el `expires_at` de la clave vieja en ahora + `grace_seconds` (o lo deja si ya era anterior) e invalida su caché, para que el cliente cambie de clave sin corte.
- Clave revocada o inexistente: **404**.
- Éxito: **201** con el `id` y la clave nueva en claro, mostrada una sola vez.

### GET /gateway/audit

- Filtros por query: `actor`, `action`, `target`, `from`, `to` (fechas ISO 8601).
- Paginado: `limit` (por defecto 100, máximo 1000) y `cursor` (devuelto como `next_cursor`).
- Éxito: **200** `{"items": [...], "next_cursor": "..."}`, más recientes primero, con los campos de la sección 3.

### GET /metrics, GET /healthz y GET /readyz

- `/metrics`: métricas del gateway más las del runtime y del proceso (memoria, CPU, descriptores), en formato de texto Prometheus.
- `/healthz` (liveness): **200** con body vacío mientras el proceso esté vivo. No consulta dependencias. Si falla, el orquestador reinicia el proceso.
- `/readyz` (readiness): **200** si la tabla de rutas está cargada y la base de datos responde en menos de 1 s; si no, **503** con el motivo (`routes not loaded`, `database unavailable`). El almacén clave-valor no se exige, porque el gateway funciona degradado sin él. Si falla, el balanceador deja de mandarle tráfico.

## 9. Registro y auto-descubrimiento

Los servicios se registran solos al arrancar con `POST /gateway/register`. Con `auto_discover: true`, el gateway lee el OpenAPI del servicio y crea sus rutas a partir de campos de extensión `x-gateway-*`.

### 9.1 Descarga del spec

- `GET <upstream_url>/openapi.json`, documento OpenAPI 3.x en JSON.
- Debe responder 200; cualquier otro status, error de red o JSON inválido hace fallar el registro (502) sin cambiar nada.
- Solo se leen `info.version` y `paths`. Las claves de un path que no son métodos HTTP (`parameters`, `summary`, `description`, `servers`) se ignoran.

### 9.2 Generación de rutas

1. Se comparan las rutas `openapi` del servicio con las operaciones del spec (9.4).
2. Por cada path del spec se crea **una ruta por operación** (método), con `allowed_methods` = ese método en mayúsculas.
3. `path_pattern` = `public_prefix` sin `/` final + path del spec. Si el path es `/`, se usa el `public_prefix` solo.
4. `upstream_url` y `upstream_urls` = la `upstream_url` del registro.
5. `strip_prefix` = `true`.
6. Los demás campos salen de las extensiones de la operación:

| Extensión | Tipo | Campo de la ruta | Si falta |
| --- | --- | --- | --- |
| `x-gateway-auth` | `jwt` · `apikey` · `none` | `auth_type` | `jwt` (exige auth por defecto) |
| `x-gateway-scopes` | lista de texto | `auth_scopes` | vacía |
| `x-gateway-rate-limit` | entero (req/min) | `rate_limit_rpm` | 0 (sin límite) |
| `x-gateway-timeout` | entero (ms) | `timeout_ms` | 5000 |
| `x-gateway-filters` | lista de `{name, args}` | `filters` | vacía |

`retry_count` (2) y `weight` (100) toman sus valores por defecto.

### 9.3 Ejemplo

```yaml
paths:
  /orders:
    get:
      x-gateway-auth: jwt
      x-gateway-scopes: [read:orders]
      x-gateway-rate-limit: 60
      x-gateway-timeout: 3000
      x-gateway-filters:
        - name: InjectUserHeaders
  /reports:
    get:
      x-gateway-auth: apikey
      x-gateway-scopes: [read:reports]
  /health:
    get:
      x-gateway-auth: none
```

Registrado con `public_prefix: /api/v1/orders`, genera tres rutas: `GET /api/v1/orders/orders`, `GET /api/v1/orders/reports` y `GET /api/v1/orders/health`.

### 9.4 Efecto sobre la configuración manual

Re-registrar un servicio sincroniza sus rutas con el spec sin perder la configuración hecha a mano.

- Una ruta descubierta se identifica por `path_pattern` + método.
- Operación nueva en el spec: se crea la ruta.
- Operación que ya existía: se actualizan los campos que vienen del spec, salvo los de `pinned_fields`. Se conservan `id`, `weight`, `rate_limit_rpm` y `upstream_urls` cambiados por la API.
- Operación que ya no está en el spec: se borra su ruta.
- Las rutas `manual` no se tocan nunca.
- Todo el registro es una sola transacción: si algo falla, no cambia nada.

### 9.5 Flujo de canary típico

1. Registrar la v2 del servicio con otro `name` (por ejemplo `order-service-v2`) y el mismo `public_prefix`.
2. `PATCH` peso 95 a la ruta v1 y 5 a la ruta v2.
3. Observar las métricas de error de la v2.
4. Subir el peso de la v2 de a poco hasta 100 y bajar el de la v1 a 0.
5. Rollback en cualquier momento: peso 0 a la v2.

## 10. Configuración

Toda la configuración del proceso sale de variables de entorno. Para desarrollo se puede usar un archivo `.env`; las variables reales del entorno siempre tienen prioridad. Si falta una obligatoria, el proceso no arranca.

| Variable | Obligatoria | Por defecto | Descripción |
| --- | --- | --- | --- |
| `POSTGRES_DSN` | Sí | — | Cadena de conexión a la base de datos. |
| `ADMIN_TOKEN` | Sí | — | Token del rol admin. 32 bytes aleatorios en hex. |
| `ADMIN_READONLY_TOKEN` | No | — | Token del rol de solo lectura. |
| `JWT_SECRET` | Una de las dos | — | Secreto HMAC-SHA256. Mínimo 32 bytes aleatorios. |
| `JWT_JWKS_URL` | Una de las dos | — | URL del JWKS del proveedor de identidad. Si está, se usa en vez de `JWT_SECRET`. |
| `JWT_ISSUER` | No | — | Valor exigido en el claim `iss`. |
| `JWT_AUDIENCE` | No | — | Valor que debe contener el claim `aud`. |
| `PORT` | No | `8080` | Puerto del servidor público. |
| `REDIS_ADDR` | No | `localhost:6379` | Host y puerto del almacén clave-valor. |
| `REDIS_PASS` | No | vacío | Contraseña del almacén. |
| `CORS_ORIGINS` | No | vacío = ningún origen | Orígenes permitidos separados por coma; `*` acepta cualquiera (sin credenciales). |
| `MAX_BODY_BYTES` | No | `10485760` (10 MB) | Tamaño máximo del body en ambos servidores. |
| `REQUEST_DEADLINE_MS` | No | `15000` | Tiempo total máximo por request, reintentos incluidos. |
| `TRUSTED_PROXIES` | No | vacío | Rangos CIDR de proxies cuyo `X-Forwarded-For` se cree. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | No | vacío = sin trazas | Destino de las trazas (11.4). |
| `OTEL_TRACES_SAMPLER_ARG` | No | `0.1` | Fracción de requests trazadas. |

Un valor con formato inválido (por ejemplo, un número que no lo es) impide arrancar, con un mensaje que nombra la variable.

Valores fijos:

| Parámetro | Valor |
| --- | --- |
| Puerto de administración | 9090 |
| Intervalo del health poller | 30 s |
| Timeout del health check | 5 s |
| TTL de caché de API keys | 60 s |
| Ventana de rate limiting | 60 s |
| `Access-Control-Max-Age` | 3600 s |
| Tiempo de gracia en el apagado | 15 s |
| Pool de conexiones a upstreams | 200 inactivas en total, 20 por host, cierre a los 90 s |

## 11. Observabilidad

Cada request produce una línea de log JSON, actualiza nueve métricas y, si está activado, genera una traza; sobre las métricas hay diez reglas de alerta.

### 11.1 Logs

- Formato JSON, una línea por evento, a la salida estándar. Nivel mínimo INFO.
- Una línea por request al terminar, con mensaje `request`.
- Nivel según el status: 5xx → ERROR, 4xx → WARN, resto → INFO.
- Se registra el path pero **no** la query string, para no filtrar credenciales como `api_key`.

| Campo | Siempre | Descripción |
| --- | --- | --- |
| `request_id` | Sí | Igual al header `X-Request-ID`. |
| `method` | Sí | Método HTTP. |
| `path` | Sí | Path de la request. |
| `latency_ms` | Sí | Duración total en el gateway. |
| `status` | Sí | Status devuelto al cliente. |
| `service` | Si hubo ruta | Nombre del servicio. |
| `upstream` | Si hubo ruta | URL del upstream. |
| `user_id` | Si se autenticó | `sub` del JWT o `apikey:<name>`. |

```json
{"level":"INFO","msg":"request","request_id":"a1b2c3d4e5f60718","method":"GET","path":"/api/v1/orders/1","latency_ms":17,"status":200,"service":"order-service","user_id":"apikey:partner-acme"}
```

También se registran: registro, baja y desactivación de servicios; cambios de peso, rate limit y upstreams; cada fallo y recuperación del health poller; arranque y apagado.

### 11.2 Métricas

| Métrica | Tipo | Etiquetas | Qué mide |
| --- | --- | --- | --- |
| `gateway_requests_total` | Contador | `service`, `method`, `status` | Requests atendidas. `service = unknown` si no hubo ruta. |
| `gateway_request_duration_ms` | Histograma | `service`, `method` | Latencia. Buckets: 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000 ms. |
| `gateway_upstream_errors_total` | Contador | `service`, `reason` | Fallos hacia el upstream. `reason`: `timeout`, `connection`, `5xx`, `circuit_open`, `deadline`, según la causa real. |
| `gateway_retries_total` | Contador | `service` | Reintentos hechos. |
| `gateway_circuit_breaker_state` | Gauge | `service` | 0 cerrado, 1 abierto, 2 semiabierto. |
| `gateway_upstream_healthy` | Gauge | `service`, `instance` | 1 sana, 0 fuera del balanceo. |
| `gateway_active_routes` | Gauge | — | Rutas en la tabla en memoria. |
| `gateway_config_version` | Gauge | — | Versión de configuración cargada. Si difiere entre instancias, no se sincronizaron. |
| `gateway_ratelimit_store_errors_total` | Contador | — | Fallos del almacén en el rate limiting (falla abierta). |

Se exponen solo en el puerto de administración (`/metrics`), junto con las métricas del runtime y del proceso.

### 11.3 Alertas

| Alerta | Condición | Durante | Severidad |
| --- | --- | --- | --- |
| `GatewayNoActiveRoutes` | `gateway_active_routes == 0` | 1 min | crítica |
| `GatewayDown` | el endpoint de métricas no responde | 30 s | crítica |
| `CircuitBreakerOpen` | breaker abierto | inmediato | advertencia |
| `CircuitBreakerOpenLong` | breaker abierto | 5 min | crítica |
| `HighUpstreamErrorRate` | proporción de errores de upstream > 5 % (5 min) | 2 min | advertencia |
| `CriticalUpstreamErrorRate` | proporción de errores de upstream > 20 % (5 min) | 1 min | crítica |
| `HighLatencyP99` | p99 > 1000 ms (5 min) | 3 min | advertencia |
| `CriticalLatencyP99` | p99 > 5000 ms (5 min) | 1 min | crítica |
| `HighRateLimitRejections` | más de 10 respuestas 429 por segundo (5 min) | 2 min | advertencia |
| `CanaryHighErrorRate` | proporción de errores > 10 % con breaker cerrado | 2 min | advertencia |

Prometheus raspa `/metrics` cada 15 s y evalúa las reglas cada 15 s.

### 11.4 Trazas distribuidas

- Si se configuró `OTEL_EXPORTER_OTLP_ENDPOINT`, el gateway exporta trazas por OTLP.
- Respeta el contexto entrante (`traceparent`, W3C Trace Context); si no hay, abre una traza nueva según la tasa de muestreo.
- Cada request genera un span raíz con un span hijo por etapa costosa (Auth, RateLimit) y uno por cada intento hacia el upstream, con la instancia y el status.
- Propaga `traceparent` al upstream para que la traza siga en los servicios.
- El `trace_id` se agrega a la línea de log de la request.

## 12. Requisitos no funcionales y despliegue

| Requisito | Objetivo |
| --- | --- |
| Resolución de ruta | Sin acceso a base de datos; submilisegundo. |
| Reconfiguración | Cualquier cambio de la API de administración aplica a la request siguiente, sin reiniciar. |
| Escalado horizontal | Varias instancias detrás de un balanceador comparten base de datos y almacén; el rate limit y la caché de API keys son globales. Un cambio de configuración hecho en una instancia llega a todas en segundos (sección 2). |
| Dependencia del almacén clave-valor | Si no responde, el rate limiting falla abierto y las API keys se validan contra la base de datos. |
| Seguridad de credenciales | API keys solo como hash; la clave en claro se muestra una vez. Secretos solo por variables de entorno. |
| Exposición | Solo el puerto público se publica a internet. El puerto de administración queda en la red interna. |
| Imagen de contenedor | Menos de 20 MB: binario estático sobre imagen vacía, con certificados CA para llamar a upstreams HTTPS. |
| Apagado ordenado | Al recibir la señal, `/readyz` pasa a 503 y drena requests en curso hasta 15 s; compatible con rolling updates en Kubernetes. |

### 12.1 Migraciones

- El esquema se versiona con migraciones numeradas, embebidas en el artefacto.
- Al arrancar se aplican las pendientes; si alguna falla, el proceso termina.
- Cada migración tiene subida y bajada.

La primera migración crea las cuatro tablas de la sección 3. Cada cambio posterior es una migración nueva; una migración ya aplicada nunca se edita. Con varias instancias arrancando a la vez, solo una aplica migraciones (lock en la base) y las demás esperan.

### 12.2 Entorno local

Un compose levanta base de datos, almacén clave-valor, Prometheus (UI en el puerto 9091) y el gateway (8080 y 9090). Cuando el gateway corre en contenedor y el servicio en la máquina, la `upstream_url` debe usar `host.docker.internal` en vez de `localhost`.

## 13. Requisitos deseables

Las secciones 2 a 12 son obligatorias. Estas ocho capacidades son deseables: no bloquean la puesta en producción y se incorporan según lo pidan los servicios.

| Requisito | Comportamiento esperado |
| --- | --- |
| Canary por header o cookie | Una ruta puede declarar un header o cookie (por ejemplo `X-Canary: true`) que fuerza la versión canary sin importar los pesos, para que testers internos la prueben antes de repartir por porcentaje. |
| Enrutamiento por host | Una ruta puede declarar un `host`. Si lo declara, solo coincide con requests a ese host; así `api.empresa.com` y `partners.empresa.com` van a destinos distintos con el mismo path. |
| Caché de respuestas | Las respuestas GET con `Cache-Control` que lo permita se guardan en el almacén compartido y se sirven sin llamar al upstream mientras sigan vigentes. La clave incluye path, query y los headers de `Vary`. |
| Compresión | Si el cliente envía `Accept-Encoding` con `gzip` o `br` y la respuesta no viene comprimida, el gateway la comprime. |
| TLS y mTLS hacia upstreams | Por servicio se pueden configurar certificado de CA para verificar al upstream y certificado de cliente para autenticarse ante él. |
| Listas de IPs por ruta | Una ruta puede declarar rangos CIDR permitidos o bloqueados. Una IP fuera de lo permitido recibe **403** antes de la autenticación. |
| Validación contra OpenAPI | Si la ruta viene de un spec, el gateway valida parámetros y body contra el esquema y responde **400** con el detalle del error antes de llegar al upstream. |
| gRPC y HTTP/2 | El gateway acepta HTTP/2 de los clientes y puede hablar HTTP/2 y gRPC con los upstreams, incluido el streaming. |
