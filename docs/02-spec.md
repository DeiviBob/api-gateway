# Especificación — API Gateway

> Estado: APROBADO | Versión: 2.3 | Fecha: 2026-10-20
> Basada en: 01-relevamiento.md v1.0 · Fuente: `docs/fuente/especificacion-api-gateway.md` (cita como "fuente §n")

## 1. Resumen

El API Gateway es el único punto de entrada de los clientes hacia los microservicios. Enruta cada request y aplica políticas comunes (CORS, tamaño, autenticación, límites, headers, resiliencia). Los servicios se registran y reconfiguran en caliente, en todas las instancias del gateway, sin reiniciar.

## 2. Objetivos

| # | Objetivo | Cómo se mide |
|---|---|---|
| O1 | Un solo punto de entrada con reconfiguración dinámica | Un cambio de administración llega a todas las instancias en < 5 s (RNF-02) |
| O2 | Políticas comunes fuera de los servicios | Auth, CORS, límites y resiliencia se configuran por ruta, no en cada servicio |
| O3 | Rutear sin tocar la base de datos | Resolución de ruta < 1 ms (RNF-01) |
| O4 | Despliegues seguros (canary, balanceo, breaker) | Reparto por peso, rollback con peso 0, instancias no sanas fuera de rotación |
| O5 | Operable | Logs JSON, 9 métricas, 10 alertas, trazas OTLP, auditoría de toda escritura |

## 3. Roles

| Rol | Descripción | Permisos principales |
|---|---|---|
| Cliente final | Usuario de la plataforma | Llama a la API pública con JWT |
| Socio / M2M | Integración o script | Llama a la API pública con API key |
| Servicio | Microservicio | Se registra con `POST /gateway/register` usando `REGISTER_TOKEN` (o `ADMIN_TOKEN`) y publica su OpenAPI |
| Operador admin | Rol `admin` (`ADMIN_TOKEN`) | Todas las operaciones de administración |
| Operador lectura | Rol `readonly` (`ADMIN_READONLY_TOKEN`, opcional) | Solo GET en administración |
| Registro | Rol `register` (`REGISTER_TOKEN`, opcional) | Solo `POST /gateway/register` |
| Health poller | Actor interno (`health-poller`) | Activa/desactiva servicios según salud |
| Prometheus / orquestador | Sistemas externos | `/metrics` (con token de lectura), `/healthz`, `/readyz` |

## 4. Alcance

**Incluido en esta versión:** HU-01 a HU-33 (núcleo, prioridad Debe) y HU-34 a HU-41 (deseables, prioridad Debería). Los deseables se construyen después del núcleo, cada uno independiente.

**Fuera de alcance:**
- Terminación TLS de clientes (la hace un balanceador delante).
- mTLS en la API de administración.
- Proveedores de auth por introspección OAuth2 o mTLS de clientes (solo queda la interfaz de proveedores, HU-10).
- Balanceo dentro de una conexión WebSocket.
- Interfaz gráfica de administración.
- Transformación del body de requests o respuestas (solo headers; la compresión de HU-37 no cambia el contenido).
- `$ref` externos en el OpenAPI (HU-40).
- Comodines en `host` (HU-35).

**Pipeline de una request** (orden fijo; cada etapa puede cortar con su respuesta):

| # | Etapa | Corta con |
|---|---|---|
| 1 | Logging (envuelve todo) | — |
| 2 | CORS | 403 · 204 |
| 3 | SizeLimit | 413 |
| 4 | RouteMatch (normaliza el path, filtra por host HU-35) | 400 · 404 |
| 4b | IPFilter (HU-39) | 403 |
| 5 | Auth | 401 · 403 |
| 6 | RateLimit | 429 |
| 6b | Validación OpenAPI (HU-40) | 400 |
| 7 | Filters | — |
| 8 | Proxy (caché HU-36 → balanceo → reintentos → compresión HU-37) | 503 · 502 · 504 |

Las etapas 4b y 6b solo existen con los deseables. En requests gRPC, cualquier corte se responde en formato gRPC (HU-41, RN-22).

## 5. Historias de usuario

Origen: los bloques del relevamiento (§3) y su sección en la fuente. Prioridad **Debe** = núcleo; **Debería** = deseable (fuente §13). Los tiempos fijos (intervalos, TTL, ventanas, timeouts) se prueban con reloj inyectable (S-01).

### Enrutamiento

### HU-01 — Resolver la ruta por prefijo más largo y patrón más específico
Como **cliente final**, quiero que mi request llegue al servicio correcto según el path y el método, para no conocer la topología interna.
Origen: Enrutamiento (fuente §6.1) · Prioridad: Debe

- **CA-01.1** — Dado rutas `/api/v1/users` y `/api/v1/users/admin`, cuando pido `/api/v1/users/admin/settings`, entonces va a la segunda.
- **CA-01.2** — Dado una ruta `/api/v1/users`, cuando pido `/api/v1/usersettings`, entonces 404 `route not found` (el prefijo termina en límite de segmento).
- **CA-01.3** — Dado una ruta con `allowed_methods: [GET]`, cuando llega un POST al mismo path, entonces esa ruta se descarta; si ninguna ruta con el mismo patrón acepta POST, 404 `route not found`, aunque una ruta menos específica lo acepte (C-05). La comparación de método no distingue mayúsculas.
- **CA-01.4** — Dado `allowed_methods` vacía, cuando llega cualquier método, entonces la ruta es candidata.
- **CA-01.5** — Dado `path_pattern` `/api/v1/users/{id}/orders`, cuando se calcula el prefijo estático, entonces es `/api/v1/users/`; cada `{...}` vale por un segmento no vacío (CA-01.10) y no se valida ni se extrae.
- **CA-01.6** — Dado un servicio inactivo, cuando llega una request a sus paths, entonces 404 (sus rutas no están en la tabla).
- **CA-01.7** — *Seguridad.* Dado un path con segmentos `.`, `..` o barras repetidas, cuando llega, entonces se normaliza antes de buscar la ruta y el upstream recibe el path normalizado: `/api/v1/public/../admin` → `/api/v1/admin`; `/api//v1/./users` → `/api/v1/users`; `/../x` → `/x` (nunca se sale de la raíz).
- **CA-01.8** — *Seguridad.* Dado `%2F`, `%2f`, `%2E` o `%2e` en el path, o `;` o `\` sin codificar, `%5C`/`%5c` o `%00` (C-03: `/a/..;/b`, `/admin;x`, `/a%5c..`, `/a%00`), cuando llega, entonces 400 `invalid path` y no se busca ruta ni se llama al upstream. `%3B` codificado no se rechaza y llega igual al upstream (`/files/a%3Bb`).
- **CA-01.9** — *Seguridad.* Dado `/x/{id}` con `auth_type: none` y `/x/{id}/orders` con `jwt`, las dos con peso 100, cuando llegan 1 000 `GET /x/1/orders` sin token, entonces las 1 000 dan 401; `GET /x/1` llega al upstream por `/x/{id}` y `GET /x/1/orders/9` usa `/x/{id}/orders` (H-50, C-05).
- **CA-01.10** — Dado un `path_pattern`, entonces coincide con un path si el path empieza con su prefijo estático y, desde ahí, cada segmento del patrón coincide con el del path: un literal, idéntico; un segmento con `{…}`, cualquier segmento que empiece con el texto anterior a la primera `{`, termine con el texto posterior a la última `}` y tenga al menos un carácter entre los dos (lo de en medio vale por cualquier texto). El path puede tener más segmentos que el patrón. La `/` final del patrón no cuenta (CA-01.13). Entre las que coinciden gana el prefijo estático más largo, después el patrón con más segmentos y, si empatan, comparando de izquierda a derecha: un literal sobre un `{…}` y, entre dos `{…}`, el de más caracteres literales antes de la primera `{` y después de la última `}` (el texto entre `{…}` no cuenta, porque acepta cualquier cosa); si todavía empatan formas distintas, un orden fijo por la forma (S-37) (C-05, C-07, S-36). Esa prioridad solo decide sola cuando un patrón está contenido en el otro o las dos rutas tienen la misma auth: dos rutas ambiguas con distinta auth no pueden guardarse (RN-29, C-08).
- **CA-01.11** — *Seguridad.* Dado `/x/{id}` (GET y POST, `none`) y `/x/{id}/orders` (solo GET, `jwt`), cuando llega `POST /x/1/orders`, entonces 404 `route not found` y no se llama al upstream (C-05).
- **CA-01.12** — *Seguridad.* Dado `/r/{id}` con `auth_type: jwt` y `/r/{id}.pdf` con `none`, las dos con peso 100, cuando llegan 1 000 `GET /r/42` sin token, entonces las 1 000 dan 401; `GET /r/42.pdf` usa `/r/{id}.pdf` (H-57, C-07).
- **CA-01.13** — *Seguridad.* Dado `/x/{id}` con `auth_type: none` y `/x/{id}/orders/` con `jwt`, cuando llega `GET /x/1/orders` o `GET /x/1/orders/` sin token, entonces 401 en los dos: la `/` final del `path_pattern` (salvo el patrón `/`) no cuenta para coincidir, para el prefijo estático, para la forma ni para RN-27. El path que recibe el upstream no cambia (H-61, C-07).

### HU-02 — Reparto canary por peso
Como **operador admin**, quiero repartir el tráfico entre dos rutas con el mismo patrón según su peso, para liberar versiones de forma gradual.
Origen: Enrutamiento (fuente §6.2, §9.5) · Prioridad: Debe

- **CA-02.1** — Dado dos rutas con el mismo `path_pattern` (los nombres de los `{…}` no cuentan: `/x/{id}` = `/x/{userId}`; C-05; la `/` final tampoco, y el texto antes y después de los `{…}` sí: `/r/{id}` ≠ `/r/{id}.pdf`; C-07) (del mismo servicio o de dos servicios, como la v2 de fuente §9.5; RN-27) y pesos 95 y 5, cuando llegan 10 000 requests, entonces la proporción de cada una queda a ±2 puntos de 95 % y 5 % (S-14). Solo comparten grupo rutas con la misma auth: con distinto `auth_type` o `auth_scopes` y algún método en común no pueden guardarse (RN-29, C-08).
- **CA-02.2** — Dado una ruta con peso 0, cuando llegan requests, entonces no recibe ninguna.
- **CA-02.3** — Dado que la suma de pesos es 0, cuando llega una request, entonces se usa la candidata con `created_at` más antiguo (desempate por `id`).
- **CA-02.4** — Dado que v1 solo acepta GET y v2 acepta GET y POST, cuando llega un POST, entonces el reparto se hace solo entre las candidatas que pasan el filtro de método (v2).
- **CA-02.5** — Dado un cambio de peso por administración, cuando llega la request siguiente, entonces ya usa el peso nuevo.

### HU-03 — Balancear entre instancias sanas del upstream
Como **operador admin**, quiero que cada intento vaya a una instancia sana en round-robin, para tolerar la caída de instancias.
Origen: Enrutamiento (fuente §6.3) · Prioridad: Debe

- **CA-03.1** — Dado una ruta con 3 instancias sanas, cuando llegan 6 requests secuenciales sin errores, entonces cada instancia recibe 2.
- **CA-03.2** — Dado una instancia con 5 errores consecutivos (red, timeout o 5xx), cuando ocurre el 5.º, entonces sale del balanceo; a los 30 s exactos (reloj inyectable) vuelve a recibir tráfico.
- **CA-03.3** — Dado que todas las instancias están fuera de rotación, cuando llegan N requests, entonces se reparten en round-robin entre todas.
- **CA-03.4** — Dado un reintento con al menos otra instancia disponible, entonces va a una distinta de la que falló.
- **CA-03.5** — Dado `upstream_urls` vacía, cuando se enruta, entonces se usa `upstream_url`.
- **CA-03.6** — Dado una instancia que llegó al umbral del health poller (HU-15), cuando cualquier instancia del gateway balancea, entonces la excluye (estado en Redis).
- **CA-03.7** — Dado una instancia con un solo health check fallido (por debajo del umbral), entonces sigue en el balanceo (S-20).

### HU-04 — Reescritura de path y headers de reenvío
Como **servicio**, quiero recibir el path sin el prefijo público y los headers de reenvío estándar, para no depender de cómo se publica.
Origen: Pipeline Proxy (fuente §4.8, §6.4) · Prioridad: Debe

- **CA-04.1** — Dado un servicio con `public_prefix` `/api/v1/orders` y una ruta con `strip_prefix = true`, cuando llega `/api/v1/orders/orders/42?x=1`, entonces el upstream recibe `/orders/42?x=1`.
- **CA-04.2** — Dado que el path resultante queda vacío, cuando se reenvía, entonces se envía `/`.
- **CA-04.3** — Dado `strip_prefix = false`, cuando se reenvía, entonces el path va completo.
- **CA-04.4** — Dado un servicio sin `public_prefix`, o un path que no empieza con él, cuando se reenvía con `strip_prefix = true`, entonces el path va sin cambios.
- **CA-04.5** — Dado cualquier request, cuando se reenvía, entonces lleva `X-Forwarded-Host` (= `Host` recibido), `X-Forwarded-Proto` (CA-04.6) y estos, que fija el gateway (C-13), y no lleva headers hop-by-hop en ninguna dirección (salvo la excepción gRPC, CA-41.3):
  - `X-Forwarded-For`: desde una IP de `TRUSTED_PROXIES`, la cadena recibida con el peer agregado; desde cualquier otra, solo el peer.
  - `X-Real-IP`: la IP del cliente, resuelta como en el rate limit (CA-12.7), con o sin proxy confiable.
  - `X-Forwarded-Prefix`: el `public_prefix` del servicio si la ruta tiene `strip_prefix` y el path empezaba con él; si no, no se manda. Con o sin proxy confiable.
- **CA-04.8** — *Seguridad.* Dado un request con `X-Real-IP`, `X-Forwarded-Prefix`, `X-Forwarded-For`, `X-Forwarded-Port`, `X-Forwarded-Ssl`, `X-Forwarded-Scheme`, `X-Forwarded-Server` o `True-Client-IP`, en cualquier grafía (mayúsculas, minúsculas o con `_`), entonces el upstream no recibe el valor del cliente, salvo la cadena de `X-Forwarded-For` y los `X-Forwarded-Port`, `-Ssl`, `-Scheme`, `-Server` y `True-Client-IP` que vienen de una IP de `TRUSTED_PROXIES`, que se conservan (C-13, H-129, H-130). Ejemplo: desde un peer no confiable, `X-Forwarded-For: 6.6.6.6`, `X-Real-IP: 6.6.6.6` y `X-Forwarded-Prefix: //evil.example` llegan como `<peer>`, `<peer>` y sin prefijo.
- **CA-04.6** — Dado `X-Forwarded-Proto` entrante con valor `http` o `https` desde una IP de `TRUSTED_PROXIES`, entonces se conserva; en cualquier otro caso se envía `http`.
- **CA-04.7** — Dado una respuesta del upstream, cuando vuelve al cliente, entonces conserva status, headers (menos hop-by-hop y `Access-Control-*`) y body sin modificar.

### HU-05 — Proxy de WebSocket
Como **cliente final**, quiero abrir conexiones WebSocket a través del gateway, para usar servicios en tiempo real.
Origen: Enrutamiento (fuente §6.5) · Prioridad: Debe

- **CA-05.1** — Dado `Upgrade: websocket` y `Connection` con `upgrade` (sin distinguir mayúsculas), cuando el upstream responde 101, entonces el cliente recibe 101 y los bytes se copian en ambas direcciones hasta que un lado cierre.
- **CA-05.2** — Dado el handshake, cuando se reenvía, entonces lleva `Sec-WebSocket-Key`, `-Version`, `-Extensions` y `-Protocol`.
- **CA-05.3** — Dado un upgrade, cuando pasa por el pipeline, entonces aplica CORS, auth, rate limit y circuit breaker como cualquier request.
- **CA-05.4** — Dado un handshake fallido con el upstream, entonces 502 `websocket proxy failed` y suma un fallo al circuit breaker.
- **CA-05.5** — Dado un upstream `https`, cuando se conecta, entonces usa TLS (`wss`).
- **CA-05.6** — Dado una conexión abierta, cuando supera el timeout de escritura del servidor público (en el test, reducido a 1 s), entonces sigue abierta.

### Pipeline de borde

### HU-06 — CORS centralizado
Como **cliente final (navegador)**, quiero que el gateway responda CORS, para llamar a la API desde orígenes autorizados.
Origen: Pipeline (fuente §4.2) · Prioridad: Debe

- **CA-06.1** — Dado un request sin `Origin`, cuando pasa, entonces no se agrega ningún header CORS.
- **CA-06.2** — Dado un `Origin` fuera de `CORS_ORIGINS`, cuando llega, entonces 403 `origin not allowed`.
- **CA-06.3** — Dado un `Origin` permitido, cuando se responde, entonces lleva exactamente:
  - `Access-Control-Allow-Origin: <origen recibido>`
  - `Access-Control-Allow-Headers: Authorization, Content-Type, X-API-Key, X-Request-Id, Accept, Origin` seguido de los de `CORS_ALLOW_HEADERS`
  - `Access-Control-Allow-Methods: GET, POST, PUT, PATCH, DELETE, OPTIONS`
  - `Vary: Origin`
- **CA-06.4** — Dado un origen listado explícitamente, entonces además lleva `Access-Control-Allow-Credentials: true`; si entró por `*`, no lo lleva.
- **CA-06.5** — Dado un `OPTIONS` con origen permitido, cuando llega, entonces 204 con `Access-Control-Max-Age: 3600`, sin llegar al upstream ni recibir 404/401.
- **CA-06.6** — Dado que el upstream envía `Access-Control-*`, cuando la respuesta vuelve, entonces esos headers se descartan.

### HU-07 — Límite de tamaño del body
Como **operador admin**, quiero limitar el body de las requests, para proteger a los servicios.
Origen: Pipeline (fuente §4.3) · Prioridad: Debe

- **CA-07.1** — Dado `Content-Length` > `MAX_BODY_BYTES`, cuando llega, entonces 413 `request body too large`.
- **CA-07.2** — Dado un body chunked que supera el límite, cuando se lee, entonces la lectura falla y el upstream no recibe la request completa.
- **CA-07.3** — Dado un body exactamente igual al límite, cuando llega, entonces pasa.
- **CA-07.4** — *Seguridad.* Dado un path (sin la query, tal como llega, antes de normalizar) de más de 8 192 bytes, cuando llega al puerto público, entonces 414 `uri too long`, sin buscar ruta ni llamar al upstream; con 8 192 bytes pasa (H-71, S-38, C-08).
- **CA-07.5** — Dado headers de request (línea de request incluida) de más de 64 KiB en el puerto público, entonces 431 y no se llama al upstream (lo responde `net/http`, que lee hasta unos 8 KiB más antes de cortar; S-38, C-08).
- **CA-07.6** — *Seguridad.* Dado una request al puerto público con un header `X-HTTP-Method-Override`, `X-HTTP-Method` o `X-Method-Override` (el nombre se compara en minúsculas y con `_` cambiado por `-`, así que `X_HTTP_Method_Override` también cuenta), con cualquier valor, o un `POST` con un parámetro `_method` en la query (nombre decodificado, exacto), cuando llega, entonces 400 `method override not allowed`, sin buscar ruta ni llamar al upstream. Un `GET` con `_method` en la query pasa. El `_method` en el body no se inspecciona (S-39) (H-81, C-09).
- **CA-07.7** — *Seguridad.* Dado una request al puerto público con un header `X-Original-URL` o `X-Rewrite-URL` (el nombre se compara como en CA-07.6: sin distinguir mayúsculas y con `_` como `-`, así que `x_original_url` también cuenta), con cualquier valor, incluso vacío, cuando llega, entonces 400 `url override not allowed`, en el mismo chequeo que CA-07.6: antes de normalizar el path, sin buscar ruta ni llamar al upstream (H-94 c, C-11).

### Autenticación y autorización

Todo 401 del puerto público tiene body `unauthorized: <motivo>` (RN-23).

### HU-08 — Autenticación JWT
Como **cliente final**, quiero autenticarme con un JWT, para acceder a rutas protegidas.
Origen: Auth (fuente §5.3) · Prioridad: Debe

- **CA-08.1** — Dado un JWT válido firmado con `JWT_SECRET` (HMAC-SHA256), cuando llama a una ruta `jwt`, entonces pasa con `user_id` = `sub` y scopes de `scopes` (lista) o `scope` (texto con espacios).
- **CA-08.2** — Dado `JWT_JWKS_URL`, cuando llega un RS256/ES256 válido, entonces se verifica con la clave elegida por `kid`.
- **CA-08.3** — Dado el JWKS descargado, cuando pasan 10 min (reloj inyectable), entonces se vuelve a descargar; ante un `kid` desconocido se descarga de inmediato, pero no más de una vez por minuto.
- **CA-08.4** — Dado `Authorization` ausente, entonces 401 `unauthorized: missing Authorization header`; sin forma `Bearer <token>` (sin distinguir mayúsculas en `Bearer`), 401 `unauthorized: expected 'Bearer <token>'`.
- **CA-08.5** — Dado un token con algoritmo distinto del configurado (incluido `none`), firma mala, sin `exp`, `exp` vencido hace 61 s, `nbf` 61 s en el futuro, o `iss`/`aud` distintos de los configurados o ausentes cuando se exigen, entonces 401 `unauthorized: invalid token`; con `exp` vencido hace 59 s, pasa. Con JWKS, `iss` y `aud` se exigen siempre (CA-27.9).
- **CA-08.6** — Dado `JWT_SECRET` (HMAC) y `JWT_ISSUER`/`JWT_AUDIENCE` no configurados, entonces no se exigen esos claims.
- **CA-08.7** — Dado un JWKS que no responde (timeout 5 s), cuando hay que refrescar, entonces se siguen usando las claves anteriores y se registra ERROR; si nunca se pudo descargar, las rutas `jwt` responden 401 `unauthorized: invalid token`. El arranque y `/readyz` no dependen del JWKS (S-07).

### HU-09 — Autenticación por API key
Como **socio / integración M2M**, quiero llamar con una API key, para integrar sin usuario final.
Origen: Auth (fuente §5.4) · Prioridad: Debe

- **CA-09.1** — Dado una clave activa en `X-API-Key` o `?api_key=`, cuando llama a una ruta `apikey`, entonces pasa con `user_id` = `apikey:<name>` y los scopes de la clave.
- **CA-09.2** — Dado que no hay clave → 401 `unauthorized: missing API key`; inexistente → `unauthorized: invalid API key`; revocada → `unauthorized: API key is revoked`; vencida → `unauthorized: API key is expired`.
- **CA-09.3** — Dado una clave consultada, cuando se valida, entonces se busca por SHA-256 en caché `apikey:<hash>`; si no está, en la base; el resultado (incluso inexistente) se cachea; a los 60 s (reloj inyectable) la siguiente consulta vuelve a la base.
- **CA-09.4** — Dado Redis detenido, cuando llega una clave, entonces se valida contra la base de datos.
- **CA-09.5** — Dado un uso exitoso, cuando termina, entonces `last_used_at` se actualiza en segundo plano (timeout 2 s) y la respuesta no espera esa escritura.
- **CA-09.6** — Dado `?api_key=`, cuando se reenvía, entonces el parámetro se quita de la query.
- **CA-09.7** — Dado una clave revocada por administración, cuando se llama de nuevo, entonces falla de inmediato (caché borrada).
- **CA-09.8** — Dado una clave activa con `service_id` y los scopes requeridos, cuando llama a una ruta de otro servicio, entonces 403 `unauthorized: API key not allowed for this service`; en una ruta de su servicio, pasa (S-12).
- **CA-09.9** — Dado una clave activa sin `service_id`, cuando llama a rutas `apikey` de cualquier servicio, entonces se evalúa solo por scopes.

### HU-10 — Auth por ruta, scopes y proveedores extensibles
Como **operador admin**, quiero que cada ruta declare su tipo de auth y scopes, para proteger lo que corresponde.
Origen: Auth (fuente §5, §5.1, §5.2) · Prioridad: Debe

- **CA-10.1** — Dado `auth_type: none`, cuando llega cualquier request, entonces la etapa no hace nada.
- **CA-10.2** — Dado un `auth_type` desconocido, cuando llega una request, entonces 401 `unauthorized: unsupported auth type`.
- **CA-10.3** — Dado una ruta con scopes, cuando la identidad no tiene **todos**, entonces 403 `unauthorized: insufficient scopes`; sin scopes declarados, cualquier identidad válida pasa.
- **CA-10.4** — Dado un proveedor de prueba que implementa el contrato (request + ruta → identidad o error) y se registra con un tipo nuevo, cuando una ruta usa ese tipo, entonces se autentica con él sin cambiar el pipeline.
- **CA-10.5** — Dado una autenticación exitosa, entonces `user_id` y scopes quedan disponibles para RateLimit, Filters y logs.

### HU-11 — Filtros de headers y anti-suplantación
Como **servicio**, quiero recibir la identidad del llamador en headers confiables, para no re-autenticar.
Origen: Pipeline Filters (fuente §4.7) · Prioridad: Debe

- **CA-11.1** — Dado un cliente que envía `X-User-ID` o `X-User-Scopes`, cuando la request se reenvía, entonces esos headers se eliminan antes de aplicar filtros.
- **CA-11.2** — Dado el filtro `InjectUserHeaders` y usuario autenticado, cuando se reenvía, entonces lleva `X-User-ID` y `X-User-Scopes`; sin usuario autenticado no los lleva. Si la identidad tiene caracteres que no pueden ir en un header (de control, salvo el tab), 401 `invalid token` sin llamar al upstream (B-42).
- **CA-11.3** — Dado `AddRequestHeader` / `RemoveRequestHeader`, cuando se reenvía, entonces fija/quita el header indicado, en el orden declarado.
- **CA-11.4** — Dado un filtro de nombre desconocido, cuando se aplica, entonces se ignora sin error.

### Resiliencia

### HU-12 — Rate limiting distribuido
Como **operador admin**, quiero limitar requests por cliente y por consumidor en todas las instancias, para evitar abusos.
Origen: Resiliencia (fuente §7.1) · Prioridad: Debe

- **CA-12.1** — Dado `rate_limit_rpm = 60` y ventana deslizante exacta (S-15), cuando un cliente hace 60 requests entre t = 0 s y t = 59 s y una más en t = 59,9 s, entonces esa recibe 429 `rate limit exceeded`; una request en t = 60,1 s pasa.
- **CA-12.2** — Dado el 429, entonces `Retry-After` = segundos (redondeo hacia arriba) hasta que la request más vieja de la ventana salga.
- **CA-12.3** — Dado 2 instancias del gateway, cuando un cliente reparte 61 requests entre ambas en menos de 1 minuto, entonces la 61.ª recibe 429.
- **CA-12.4** — Dado una API key con `rate_limit_rpm`, cuando suma requests en distintas rutas, entonces el límite del consumidor se aplica al total; superar cualquiera de los dos límites da 429.
- **CA-12.5** — Dado `rate_limit_rpm = 0`, entonces ese límite no se aplica; si ruta y consumidor no tienen límite, la etapa no hace nada ni agrega headers.
- **CA-12.6** — Dado una ruta o consumidor con límite, cuando responde (incluido éxito y 429), entonces lleva `X-RateLimit-Limit`, `-Remaining` y `-Reset` del límite con menos cupo restante.
- **CA-12.7** — Dado un cliente sin autenticar, entonces se identifica por IP: de `X-Forwarded-For` solo si la conexión viene de un CIDR de `TRUSTED_PROXIES`; si no, la IP de la conexión sin puerto.
- **CA-12.8** — Dado Redis detenido, cuando llega una request, entonces pasa, se registra el error y `gateway_ratelimit_store_errors_total` sube en 1.

### HU-13 — Timeout, reintentos y plazo total
Como **cliente final**, quiero que fallos transitorios se reintenten sin colgarme, para tener respuestas fiables.
Origen: Resiliencia (fuente §7.2) · Prioridad: Debe

- **CA-13.1** — Dado un upstream que falla con error de red/timeout o responde 502/503/504, y una request sin body o con `Content-Length` ≤ 1 MB, cuando la ruta tiene `retry_count = 2`, entonces hay 3 intentos con esperas de 50 y 100 ms entre ellos (reloj inyectable).
- **CA-13.2** — Dado una respuesta 2xx/3xx/4xx u otro 5xx (500, 501, 505…), entonces se devuelve tal cual sin reintentar.
- **CA-13.3** — Dado un body que se puede reintentar (o sin body): un POST que falló después de enviarse no se reintenta; si el error fue antes de enviar, sí. GET/HEAD/OPTIONS/PUT/DELETE se reintentan siempre. Una request con body que no se puede reintentar (CA-13.9, CA-13.10) tiene un solo intento, sea cual sea el método o el momento del error.
- **CA-13.4** — Dado un body ≤ 1 MB, cuando hay reintentos, entonces cada intento recibe el body completo e idéntico; un body de exactamente 1 048 576 bytes se reintenta.
- **CA-13.5** — Dado que se agotan los intentos, entonces 502 `upstream unavailable`.
- **CA-13.6** — Dado `REQUEST_DEADLINE_MS`, entonces corre desde que el gateway recibe la request (headers leídos) e incluye la lectura del body. Al agotarse con un intento en curso, se cancela y responde 504 `gateway timeout`, salvo que todavía esperaba el body del cliente: entonces 408 `request timeout` (C-10). Si el tiempo restante es 0, no empieza ningún intento, tampoco el primero: 504 sin llamar al upstream. El resultado para el breaker sigue HU-14: el plazo vencido solo es falla si un intento anterior de la misma request ya falló por el upstream (C-12).
- **CA-13.7** — Dado `timeout_ms`, entonces es el tiempo que tiene el upstream en cada intento para aceptar la conexión (conexión y handshake TLS) y para mandar los headers de respuesta, contado desde que el gateway terminó de enviarle el body (sin body, desde que empieza el intento), como `ResponseHeaderTimeout`. Un timeout de conexión es un error de conexión: se reintenta (CA-13.1), es falla del breaker (RN-11) y error de la instancia (CA-03.2) (B-40). No cubre el envío del body ni la lectura de la respuesta, que acotan `REQUEST_DEADLINE_MS` y los timeouts del servidor (C-12). Con `timeout_ms` ≤ 0, son 5 s.
- **CA-13.8** — Dado un servicio con 100 requests y 20 reintentos en los últimos 10 s (en esa instancia del gateway), cuando falla un intento, entonces no se reintenta y se devuelve el resultado de ese primer intento.
- **CA-13.9** — Dado `Content-Length` = 1 048 577 bytes (1 MB + 1 byte), un upstream que responde 503 y `retry_count = 2`, entonces hay un solo intento, el upstream recibe el body completo, el cliente recibe 502 `upstream unavailable`, el breaker suma un fallo y `gateway_retries_total` no sube (C-01).
- **CA-13.10** — Dado un body chunked (sin `Content-Length`) de cualquier tamaño, un error de red y `retry_count = 2`, entonces hay un solo intento y la respuesta es 502 `upstream unavailable`; el body se reenvía en streaming, sin esperar a leerlo entero (C-01).

### HU-14 — Circuit breaker por servicio
Como **operador admin**, quiero cortar el tráfico a un servicio caído, para que no se degrade todo.
Origen: Resiliencia (fuente §7.3) · Prioridad: Debe

**Estados y transiciones del breaker (C-10).** Cada servicio tiene un breaker por instancia del gateway (RN-04). El breaker decide cuando llega la request, antes de leer su body. N = 1 es la cantidad máxima de probes en vuelo en semiabierto (constante); un *lugar* es uno de esos N.

| # | Estado | Evento | Condición | Acción | Pasa a |
|---|---|---|---|---|---|
| T1 | Cerrado | Llega una request | — | Pasa, con reintentos según HU-13 | Cerrado |
| T2 | Cerrado | Resultado < 500 | — | Contador de fallos = 0 | Cerrado |
| T3 | Cerrado | Falla | contador + 1 < `cb_max_failures`, o `cb_max_failures` = 0 | Contador + 1; guarda la hora del último fallo | Cerrado |
| T4 | Cerrado | Falla | contador + 1 ≥ `cb_max_failures` > 0 | Guarda la hora del último fallo | Abierto |
| T5 | Cerrado | Sin resultado | — | Nada | Cerrado |
| T6 | Abierto | Llega una request | No pasaron `cb_cooldown_seconds` desde el último fallo (reloj inyectable) | 503 `service unavailable` inmediato, sin leer el body ni llamar al upstream | Abierto |
| T7 | Abierto | Llega una request | Pasaron `cb_cooldown_seconds` desde el último fallo | La request ocupa un lugar y es probe | Semiabierto |
| T8 | Semiabierto | Llega una request | Probes en vuelo < N | La request ocupa un lugar y es probe | Semiabierto |
| T9 | Semiabierto | Llega una request | Probes en vuelo = N | 503 `service unavailable` inmediato, sin leer el body ni llamar al upstream | Semiabierto |
| T10 | Semiabierto | Resultado < 500 de un probe | — | Contador de fallos = 0 | Cerrado |
| T11 | Semiabierto | Falla de un probe | — | El último fallo es ahora (el cooldown vuelve a empezar) | Abierto |
| T12 | Semiabierto | Probe sin resultado | — | Libera su lugar | Semiabierto |
| T13 | Cualquiera | Resultado de una request admitida antes del último cambio de estado | — | Se ignora (no libera ni cuenta) | El mismo |

- **Resultado** es la respuesta del upstream: < 500 es sano. Solo es **falla** lo atribuible al upstream (C-12): una respuesta 5xx final, un error de conexión con el upstream, que no lleguen los headers dentro de `timeout_ms` contado desde que terminó de enviarse el body (CA-13.7), o un handshake WebSocket fallido; con reintentos, cuenta el último intento. Si `REQUEST_DEADLINE_MS` vence esperando los headers, con el body ya enviado entero, es falla solo si un intento anterior de la misma request ya falló por alguna de esas causas. **Sin resultado:** el cliente se fue, su body falló (400), el plazo venció mientras el cliente mandaba el body (408) o antes de llamar al upstream, o venció esperando los headers sin una falla anterior del upstream en esa request.
- **Probe:** cualquier request admitida en T7 u T8, con o sin body, chunked o de más de 1 MB. Tiene un solo intento, sin reintentos, y su body va en streaming, sin guardarse en memoria (D-23). Su lugar se libera al llegar su resultado o al quedar sin resultado; el plazo (CA-13.6) acota cuánto lo ocupa (S-40).
- Los tests salen de la tabla: uno por fila.

- **CA-14.1** — Dado `cb_max_failures = 5`, cuando hay 5 fallos consecutivos, entonces el circuito abre (T4) y responde 503 `service unavailable` sin leer el body ni llamar al upstream (T6).
- **CA-14.2** — Dado un circuito abierto, cuando pasan `cb_cooldown_seconds` desde el último fallo (reloj inyectable), entonces pasa a semiabierto y deja pasar hasta N = 1 probes a la vez, sea cual sea su body (T7, T8); las demás reciben 503 inmediato hasta que un probe libere su lugar (T9, T12) (C-10).
- **CA-14.3** — Dado semiabierto, cuando un probe tiene éxito, entonces cierra y el contador vuelve a 0 (T10); si falla, abre otra vez y el cooldown vuelve a empezar (T11); si queda sin resultado, solo libera su lugar (T12).
- **CA-14.4** — Dado estado cerrado, cuando hay un éxito (respuesta < 500), entonces el contador de fallos se reinicia (T2).
- **CA-14.5** — Dado fallo = lo atribuible al upstream: 5xx final, error de conexión, headers que no llegan dentro de `timeout_ms` desde el fin del body, o handshake WebSocket fallido; cualquier respuesta < 500 es éxito. Un cliente que se fue o cuyo body falló o no llegó a tiempo no cuenta, ni el plazo vencido antes de llamar al upstream; el plazo vencido esperando los headers cuenta solo si un intento anterior de esa request ya falló por el upstream (sin resultado en los demás casos, C-10, C-12). Ejemplo: con el upstream sano, un body que termina justo antes de que venza `timeout_ms` o el plazo no suma un fallo (H-100).
- **CA-14.6** — Dado un cambio de `cb_max_failures`/`cb_cooldown_seconds` del servicio, cuando se aplica la nueva tabla, entonces rige sin reiniciar.
- **CA-14.7** — Dado un servicio con 2 rutas, cuando 3 fallos ocurren en una y 2 en la otra, entonces el circuito abre (breaker compartido).

### HU-15 — Health poller
Como **operador admin**, quiero que el gateway detecte instancias y servicios caídos y los recupere solo, para no intervenir a mano.
Origen: Resiliencia (fuente §7.4) · Prioridad: Debe

- **CA-15.1** — Dado un servicio, cuando corre el poller (cada 30 s, reloj inyectable), entonces chequea la unión sin repetir de los `upstream_urls` de sus rutas (o el `upstream_url` del servicio para rutas sin lista), con `GET <instancia><health_path>`, en paralelo, timeout 5 s; sano = respuesta < 500. `health_path` se guarda limpio (sin `.`, `..` ni `//`) y bien escapado, así que la URL del GET es exactamente esa (T-87).
- **CA-15.2** — Dado una instancia con `health_fail_threshold` fallos consecutivos, entonces sale del balanceo hasta pasar un chequeo; un chequeo sano reinicia su conteo y registra la recuperación.
- **CA-15.3** — Dado que todas las instancias de un servicio llegan al umbral, entonces el servicio se marca inactivo (`deactivated_by = health`) y sus rutas salen de la tabla (404).
- **CA-15.4** — Dado un servicio inactivo por salud, cuando una instancia pasa un chequeo, entonces se reactiva solo; uno desactivado a mano (`deactivated_by = manual`) se sigue sin reactivar.
- **CA-15.5** — Dado 2 instancias del gateway, cuando corre el ciclo, entonces solo una ejecuta chequeos (lock con vencimiento en Redis); si esa se detiene, la otra toma el lock al vencer.
- **CA-15.6** — Dado cada fallo, entonces log WARN con status (o `unreachable`), conteo y umbral; la activación/desactivación de un servicio queda en auditoría con `actor = health-poller`.
- **CA-15.7** — Dado el apagado del proceso, entonces el poller se detiene sin chequeos a medio hacer.
- **CA-15.8** — Dado Redis no disponible, entonces el poller no corre (no hay lock) y el balanceo usa el último estado leído (S-09).

### Registro y administración

### HU-16 — Registrar o actualizar un servicio
Como **servicio**, quiero registrarme al arrancar, para empezar a recibir tráfico sin intervención.
Origen: Registro (fuente §8 register) · Prioridad: Debe

- **CA-16.1** — Dado `name` y `upstream_url`, cuando llamo `POST /gateway/register`, entonces 201 `{"status":"registered","routes":N}` con N = rutas del servicio.
- **CA-16.2** — Dado que falta `name` o `upstream_url`, entonces 400 `name and upstream_url are required`.
- **CA-16.3** — Dado los opcionales `public_prefix`, `health_path` (default `/health`), `api_version` (default `v1`), `cb_max_failures` (5), `cb_cooldown_seconds` (30), `health_fail_threshold` (3), `initial_weight` (100) y los deseables `validate_requests` (false) y `tls_profile`, cuando se registra, entonces se guardan en el servicio (`initial_weight` solo se usa al crear rutas, CA-17.8).
- **CA-16.4** — Dado `public_prefix` que no empieza con `/`, que tiene segmentos vacíos (`//`), `.`, `..` o llaves (C-08), `initial_weight` fuera de 0–100, enteros negativos o `cb_cooldown_seconds` mayor que 3600, entonces 400 con el campo inválido (el tope, C-07). Un `/` final del prefijo se quita al guardar.
- **CA-16.5** — Dado un `name` existente, cuando se registra de nuevo, entonces se actualizan todos los campos enviados, queda activo y se renueva `registered_at`. Con el token `register` valen además los límites de RN-28 (CA-16.10 a CA-16.12); con `ADMIN_TOKEN` se reactiva aunque la desactivación sea `manual` (C-06).
- **CA-16.6** — Dado `auto_discover: false`, entonces solo se actualiza el servicio; sus rutas se gestionan con HU-18.
- **CA-16.7** — Dado `version` en el body e `info.version` en el OpenAPI, cuando difieren, entonces gana el del body; si falta, el del spec.
- **CA-16.8** — Dado un registro exitoso, entonces la tabla se reconstruye antes de responder y queda en auditoría.
- **CA-16.9** — Dado un `register` cuyo `public_prefix` o rutas descubiertas quedan anidados con rutas de otro servicio (RN-27: `/api/v1/orders/admin` bajo `/api/v1/orders`, `/api/v1/orders` bajo `/api/v{n}/orders`, o `/` con cualquiera), entonces 409 `route conflicts with service "<nombre>"` y no cambia nada (RN-16). Un prefijo idéntico se acepta (canary, fuente §9.5) (C-04); con el token `register`, solo si esa superposición ya existía (CA-16.12).
- **CA-16.10** — *Seguridad.* Dado el token `register` y un `name` existente, cuando el `upstream_url` enviado difiere del guardado, entonces 403 `forbidden: upstream_url change needs admin` y no cambia nada; con `ADMIN_TOKEN`, se acepta (H-29, C-06).
- **CA-16.11** — *Seguridad.* Dado el token `register` y un servicio desactivado con `deactivated_by = manual`, cuando se re-registra, entonces 403 `forbidden: service deactivated by an admin` y no cambia nada; uno desactivado por `health` se reactiva (RN-07, C-06).
- **CA-16.12** — *Seguridad.* Dado el token `register`, cuando el registro deja alguna ruta del servicio superpuesta con una de otro servicio (las que RN-27 acepta: prefijo estático idéntico, o el anidado exceptuado) y ese par (servicio, prefijo estático de la ruta del otro servicio) no estaba superpuesto antes, entonces 403 `forbidden: canary with service "<nombre>" needs admin` y no cambia nada. Con `ADMIN_TOKEN` se acepta; desde ahí, los re-registros de la v2 con `register` pasan porque la superposición ya existía; sumarse a otro prefijo del mismo servicio es un par nuevo y vuelve a necesitar admin (fuente §9.5, H-29, C-06, C-07).
- **CA-16.13** — *Seguridad.* Dado el token `register` y un `name` existente, cuando se envía `public_prefix`, `health_path`, `health_fail_threshold`, `cb_max_failures` o `cb_cooldown_seconds` con un valor distinto del guardado, entonces 403 `forbidden: <campo> change needs admin` y no cambia nada; omitirlo conserva el guardado (CA-16.5) y con `ADMIN_TOKEN` se acepta (H-60, C-07).
- **CA-16.14** — *Seguridad.* Dado un `register` cuyas rutas descubiertas, junto con las manuales del servicio y las de otros servicios, dejan dos rutas ambiguas con distinta auth (RN-29), entonces 409 `route is ambiguous with "<patrón>" of service "<nombre>"` y no cambia nada, con cualquier token. Una operación `head` cuenta como `get` (RN-29, C-09) (H-68, H-70, C-08).

### HU-17 — Auto-descubrimiento desde OpenAPI
Como **servicio**, quiero que mis rutas se creen desde mi OpenAPI con `x-gateway-*`, para declararlas junto al código.
Origen: Registro (fuente §9) · Prioridad: Debe

- **CA-17.1** — Dado `auto_discover: true`, cuando se registra, entonces se descarga `<upstream_url>/openapi.json` (timeout 10 s) y se crea una ruta por operación, con `path_pattern` = `public_prefix` + path del spec (path `/` → solo el prefijo; sin prefijo → el path del spec), `allowed_methods` = ese método en mayúsculas, `strip_prefix = true`, `source = openapi`.
- **CA-17.2** — Dado el ejemplo de fuente §9.3 registrado con `public_prefix: /api/v1/orders`, entonces se crean exactamente 3 rutas: `GET /api/v1/orders/orders` (jwt, `read:orders`, 60 rpm, 3000 ms, `InjectUserHeaders`), `GET /api/v1/orders/reports` (apikey, `read:reports`) y `GET /api/v1/orders/health` (none).
- **CA-17.3** — Dado las extensiones de la tabla RN-24, cuando existen, entonces llenan los campos de la ruta; si faltan, valen sus defaults; `retry_count` 2.
- **CA-17.4** — Dado claves de path no-método (`parameters`, `summary`, `description`, `servers`), entonces se ignoran.
- **CA-17.5** — Dado una descarga con status ≠ 200, error de red, timeout, JSON inválido o un path con una `{` sin cerrar (o una `}` sin abrir), con segmentos vacíos (`//`), `.` o `..`, o dos operaciones con el mismo patrón (CA-02.1) y algún método en común, entonces 502 `registration failed: <motivo>` y no cambia nada (las llaves, C-07; lo demás, C-08).
- **CA-17.6** — Dado una extensión con valor inválido (auth desconocida, entero negativo, CIDR o host inválido), entonces 502 `registration failed: invalid <extensión> in <MÉTODO> <path>` y no cambia nada.
- **CA-17.7** — Dado un re-registro: operación nueva → se crea; existente (se identifica por el patrón de CA-02.1 y los métodos: renombrar un `{…}` no la recrea, C-08) → se actualizan los campos del spec salvo `pinned_fields` (se conservan `id`, `weight`, `rate_limit_rpm` y `upstream_urls` cambiados por la API); ya no está en el spec → se borra su ruta.
- **CA-17.8** — Dado una ruta descubierta nueva, entonces nace con `weight = initial_weight` del servicio; las existentes conservan su peso.
- **CA-17.9** — Dado rutas `manual`, cuando se re-registra, entonces nunca se modifican ni se borran; si una operación del spec coincide con una ruta manual del mismo servicio (mismo patrón según CA-02.1, sin contar nombres de `{…}` ni la `/` final, y algún método en común; C-08), la descubierta no se crea y se registra WARN.
- **CA-17.10** — Dado un cambio de `public_prefix` en un re-registro, entonces las rutas descubiertas con el prefijo viejo se borran y se crean con el nuevo (ids nuevos).
- **CA-17.11** — Dado un fallo a mitad de la sincronización, entonces la transacción revierte y no cambia nada.

### HU-18 — Gestionar rutas a mano
Como **operador admin**, quiero crear, listar, editar y borrar rutas, para cubrir lo que el spec no declara.
Origen: API de administración (fuente §8) · Prioridad: Debe

- **CA-18.1** — Dado `service_name` existente y `path_pattern`, cuando hago `POST /gateway/routes`, entonces 201 con la ruta creada (con `id` y `created_at`), `source = manual`, defaults aplicados y `upstream_urls` = `upstream_url` del servicio. Acepta también `host`, `canary_match`, `ip_allow`, `ip_deny` y `cache_enabled`.
- **CA-18.2** — Dado en POST o PATCH un `path_pattern` con llaves sin cerrar o sin abrir (C-07), con segmentos vacíos (`//`), `.` o `..` (C-08), un `auth_type` desconocido, `weight` fuera de 0–100, enteros negativos, o `host`/CIDR/`canary_match` inválidos, entonces 400 con el campo inválido.
- **CA-18.3** — Dado otra ruta del mismo servicio con igual `path_pattern` (sin contar la `/` final ni los nombres de los `{…}`, C-07) y el mismo conjunto de métodos (sin importar orden ni mayúsculas), cuando se crea o se edita para quedar igual, entonces 409 `route already exists`.
- **CA-18.4** — Dado `PATCH /gateway/routes/{id}` con un subconjunto de campos, entonces cambia solo esos y responde 200 con la ruta completa; en una ruta descubierta, los campos cambiados se agregan a `pinned_fields`.
- **CA-18.5** — Dado un PATCH que incluye `id`, `service_id`, `source`, `pinned_fields` o `created_at`, entonces 400 `field "<campo>" is not editable` y no cambia nada.
- **CA-18.6** — Dado `DELETE /gateway/routes/{id}`, entonces 200 `{"status":"deleted"}`; si era descubierta, se recrea en el próximo registro salvo que se quite del spec.
- **CA-18.7** — Dado `GET /gateway/routes`, entonces 200 con las rutas en memoria (solo servicios activos) y los campos de fuente §8 más los deseables; sin rutas, `[]`.
- **CA-18.8** — Dado un `id` inexistente o con formato inválido, entonces 404 `route not found`; JSON ilegible o campo obligatorio ausente, 400 `invalid request body`.
- **CA-18.10** — Dado `POST`, `PATCH` o `DELETE /gateway/routes` que deja una ruta anidada con una de otro servicio (RN-27, incluido el `{` a mitad de segmento), entonces 409 `route conflicts with service "<nombre>"` y no cambia nada (C-04).
- **CA-18.11** — *Seguridad.* Dado `POST` o `PATCH /gateway/routes` que deja dos rutas ambiguas con distinta auth (RN-29), de este servicio o de otro, entonces 409 `route is ambiguous with "<patrón>" of service "<nombre>"` y no cambia nada. Ejemplo: con `/r/{id}` (`jwt`, GET), crear `/r/{a}.{b}` (`none`, GET) da 409; `/r/{id}.pdf` (`none`) se acepta porque está contenido; con `/r/{id}` (`jwt`, GET), crear `/r/{id}` (`none`, HEAD) también da 409 (H-68, C-08, H-81, C-09).
- **CA-18.9** — Dado cualquier escritura de HU-16 a HU-22, cuando falla la base de datos, entonces 500 `internal error` y no cambia nada; cuando la base guardó el cambio pero falla la reconstrucción de la tabla, entonces 500 `table rebuild failed`, el cambio queda guardado, se publica el aviso igual, la instancia reintenta en la recarga de respaldo y la auditoría registra `result = error` (S-04).

### HU-19 — Cambiar peso, rate limit y upstreams en caliente
Como **operador admin**, quiero ajustar peso, límite y upstreams de una ruta, para operar canary y escalado sin reiniciar.
Origen: API de administración (fuente §8) · Prioridad: Debe

- **CA-19.1** — Dado `PATCH …/weight {"weight":5}`, entonces 200 `{"status":"updated","weight":5}`; fuera de 0–100, 400 `weight must be between 0 and 100`.
- **CA-19.2** — Dado `PATCH …/rate-limit {"rate_limit_rpm":60}`, entonces 200 `{"status":"updated","rate_limit_rpm":60}`; negativo, 400; 0 desactiva el límite.
- **CA-19.3** — Dado `PUT …/upstreams {"upstream_urls":[…]}`, entonces reemplaza la lista, `upstream_url` pasa a ser el primer elemento y responde 200 `{"status":"updated","upstream_urls":[…]}`; lista vacía, 400 `upstream_urls cannot be empty`; una URL sin esquema `http`/`https`, 400.
- **CA-19.4** — Dado una ruta inexistente, entonces 404 `route not found`.
- **CA-19.5** — Dado cualquiera de los tres cambios, entonces aplica a la request siguiente en la instancia que lo recibe y en la otra instancia en < 5 s.

### HU-20 — Dar de baja o desactivar un servicio
Como **operador admin**, quiero borrar o desactivar un servicio, para retirarlo del tráfico.
Origen: API de administración (fuente §8) · Prioridad: Debe

- **CA-20.1** — Dado `DELETE /gateway/services/{name}`, entonces 200 `{"status":"deregistered"}` y se borran en cascada sus rutas y API keys.
- **CA-20.2** — Dado `POST …/deactivate`, entonces 200 `{"status":"deactivated"}`, `is_active = false`, `deactivated_by = manual`; las rutas siguen en la base pero salen de la tabla.
- **CA-20.3** — Dado un servicio desactivado a mano, cuando se re-registra, entonces se reactiva.
- **CA-20.4** — Dado un servicio inexistente, entonces 404 `service "<name>" not found`.

### HU-21 — Crear, listar y revocar API keys
Como **operador admin**, quiero emitir y revocar claves para socios, para controlar su acceso.
Origen: API de administración (fuente §3, §8) · Prioridad: Debe

- **CA-21.1** — Dado `name`, cuando hago `POST /gateway/apikeys`, entonces 201 con `id`, `key` (`gw_` + 64 hex de 32 bytes criptográficos) y `warning: "Store this key now. It will never be shown again."`; en la base solo queda el SHA-256.
- **CA-21.2** — Dado que falta `name`, `service_id` no existe, `expires_at` no es futuro o `rate_limit_rpm` es negativo, entonces 400.
- **CA-21.3** — Dado `GET /gateway/apikeys`, entonces 200 ordenado por `created_at` descendente con `id`, `name`, `service_id`, `scopes`, `rate_limit_rpm`, `is_active`, `expires_at`, `rotated_from`, `created_at`, `last_used_at`; nunca la clave ni el hash; sin claves, `[]`.
- **CA-21.4** — Dado `DELETE /gateway/apikeys/{id}`, entonces 200 `{"status":"revoked"}`, `is_active = false` (no se borra) y se borra su caché; inexistente, 404 `api key not found`.

### HU-22 — Rotar una API key sin corte
Como **operador admin**, quiero rotar una clave con período de gracia, para que el socio cambie sin interrupción.
Origen: API de administración (fuente §8) · Prioridad: Debe

- **CA-22.1** — Dado `POST …/rotate` (body opcional `grace_seconds`, default 86400), entonces 201 con `id` y clave nueva en claro (una sola vez), mismo nombre/scopes/servicio/límite/vencimiento y `rotated_from` = la vieja.
- **CA-22.2** — Dado la clave vieja, cuando se rota, entonces su `expires_at` = ahora + `grace_seconds` (o se deja si ya era anterior) y su caché se invalida.
- **CA-22.3** — Dado una clave revocada o inexistente, entonces 404 `api key not found`.
- **CA-22.4** — Dado `grace_seconds = 60` (reloj inyectable), cuando se usan ambas claves a los 59 s, entonces las dos pasan; a los 61 s la vieja da 401 `unauthorized: API key is expired`.

### HU-23 — Auditoría de escrituras
Como **operador de lectura o admin**, quiero consultar quién cambió qué, para investigar y auditar.
Origen: API de administración (fuente §3, §8) · Prioridad: Debe

- **CA-23.1** — Dado cualquier escritura de administración, entonces queda una fila con `actor`, `action`, `target`, `before`, `after` (sin secretos), `result` (`ok`, `denied` o `error`) y `request_id`.
- **CA-23.2** — Dado una escritura rechazada por 401 (sin token o token inválido), entonces se audita con `actor = anonymous` y `result = denied`; por 403, con el rol del token.
- **CA-23.3** — Dado `GET /gateway/audit` con filtros `actor`, `action`, `target`, `from`, `to` (ISO 8601), entonces 200 `{"items":[…],"next_cursor":"…"}` con más recientes primero; en la última página `next_cursor` es `null`.
- **CA-23.4** — Dado `limit` ausente → 100; mayor a 1000 → 1000 (S-17); `from`/`to` mal formados o `limit` no numérico → 400.
- **CA-23.5** — Dado el borrado de un servicio, entonces sus filas de auditoría se conservan.

### HU-24 — Autenticación y roles de la API de administración
Como **operador**, quiero que el puerto 9090 exija token y respete el rol, para que cada credencial solo haga lo suyo.
Origen: API de administración (fuente §5.5); `REGISTER_TOKEN` por decisión del usuario · Prioridad: Debe

- **CA-24.1** — Dado un endpoint distinto de `/healthz` y `/readyz`: sin header → 401 `unauthorized: missing Authorization header`; formato incorrecto → 401 `unauthorized: expected 'Bearer <token>'`; token desconocido → 401 `unauthorized: invalid token`.
- **CA-24.2** — Dado el token `readonly`, cuando hace un GET, entonces pasa; cuando intenta escribir, 403 `forbidden: read-only token`.
- **CA-24.3** — Dado el token `register`, cuando llama a `POST /gateway/register`, entonces pasa; cualquier otro endpoint (incluidos GET) da 403 `forbidden: register-only token`.
- **CA-24.4** — Dado el token `admin`, entonces puede llamar a todos los endpoints.
- **CA-24.5** — Dado `ADMIN_READONLY_TOKEN` o `REGISTER_TOKEN` no configurados, entonces ese rol no existe (su valor nunca se acepta).
- **CA-24.6** — Dado la comparación de tokens, entonces es de tiempo constante (verificado por revisión de código y test de la función usada).
- **CA-24.7** — Dado un body mayor que `MAX_BODY_BYTES` en administración, entonces 413 `request body too large` (S-16).

### Configuración y ciclo de vida

### HU-25 — Tabla de rutas en memoria sincronizada entre instancias
Como **operador admin**, quiero que todas las instancias tengan la misma configuración, para que el tráfico sea consistente.
Origen: Arquitectura funcional (fuente §2) · Prioridad: Debe

- **CA-25.1** — Dado el arranque, cuando la tabla no está cargada, entonces `/readyz` da 503 y el puerto público no está abierto.
- **CA-25.2** — Dado una escritura (rutas, servicios, pesos, límites, upstreams, cambios del poller), entonces la tabla se reconstruye entera **antes de responder** y se reemplaza de forma atómica.
- **CA-25.3** — Dado 100 lectores concurrentes y una recarga cada 1 ms durante 1 s, cuando corre con el detector de carreras, entonces no hay carreras, cada lectura ve una versión completa (todas sus rutas tienen el mismo `config_version`) y el p99 de una lectura es < 1 ms.
- **CA-25.4** — Dado una escritura en la instancia A, entonces la instancia B sirve la nueva configuración en < 5 s.
- **CA-25.5** — Dado que B no recibe el aviso, cuando pasan 30 s (reloj inyectable), entonces B recarga igual.
- **CA-25.6** — Dado la tabla, entonces contiene solo rutas de servicios activos y `gateway_config_version` expone la versión global de configuración cargada, que sube en 1 por cada escritura (arquitectura D-06).

### HU-26 — Arranque, migraciones y apagado ordenado
Como **operador**, quiero arranques seguros y apagados sin cortar requests, para hacer rolling updates.
Origen: Despliegue (fuente §2, §12, §12.1) · Prioridad: Debe

- **CA-26.1** — Dado el arranque, entonces el orden es: config → base → migraciones → Redis → poller → tabla → servidores; si falla la base, las migraciones o la carga de la tabla, el proceso termina con código ≠ 0 y un log ERROR con el motivo.
- **CA-26.2** — Dado Redis inalcanzable al arrancar, entonces el proceso arranca igual, registra ERROR y reintenta conectar en segundo plano; `/readyz` da 200 (S-08).
- **CA-26.3** — Dado una migración pendiente, cuando arranca, entonces se aplica desde el binario (migraciones embebidas, sin archivos externos); cada migración tiene subida y bajada, y bajar y volver a subir todas deja el mismo esquema.
- **CA-26.4** — Dado 2 instancias arrancando a la vez con migraciones pendientes, entonces solo una las aplica (lock en la base) y la otra espera y arranca después.
- **CA-26.5** — Dado SIGTERM/SIGINT con una request de 10 s en curso, entonces `/readyz` pasa a 503, el puerto público rechaza conexiones nuevas, la request en curso termina con su respuesta normal, el puerto de administración sigue respondiendo durante el drenaje y se cierra al final.
- **CA-26.6** — Dado una request que sigue en curso a los 15 s del apagado (reloj inyectable), entonces se corta y el proceso termina.
- **CA-26.7** — Dado timeouts de servidor, entonces público: lectura 10 s, escritura 60 s, inactividad 120 s; administración: lectura 5 s.

### HU-27 — Configuración por variables de entorno
Como **operador**, quiero configurar el proceso solo con variables de entorno, para no tener secretos en código.
Origen: Configuración (fuente §10) · Prioridad: Debe

- **CA-27.1** — Dado que falta `POSTGRES_DSN`, `ADMIN_TOKEN` o ambas `JWT_SECRET` y `JWT_JWKS_URL`, entonces el proceso no arranca y el mensaje nombra la variable.
- **CA-27.2** — Dado un valor con formato inválido (número, CIDR, URL), entonces no arranca y nombra la variable.
- **CA-27.3** — Dado `JWT_SECRET` de menos de 32 bytes, o `ADMIN_TOKEN`, `ADMIN_READONLY_TOKEN` o `REGISTER_TOKEN` de menos de 32 caracteres, o dos tokens iguales, entonces no arranca y nombra la variable (S-10).
- **CA-27.4** — Dado `JWT_JWKS_URL` y `JWT_SECRET` juntos, entonces se usa JWKS.
- **CA-27.5** — Dado `.env` y variables reales, entonces las reales ganan. Una variable real vacía cuenta como no definida: rige el valor de `.env` y, si no está, el default (para apagar un valor de `.env` se borra su línea).
- **CA-27.6** — Dado las opcionales sin valor, entonces rigen los defaults de fuente §10 más: `REGISTER_TOKEN` (sin valor = rol inexistente) y `CORS_ALLOW_HEADERS` (vacío = solo los headers fijos de CA-06.3).
- **CA-27.7** — Dado `.env.example`, entonces lista todas las variables sin valores reales.
- **CA-27.8** — Dado `JWT_JWKS_URL` con un esquema distinto de `https` (incluido `http://`), entonces no arranca y nombra la variable.
- **CA-27.9** — Dado `JWT_JWKS_URL` sin `JWT_ISSUER` o sin `JWT_AUDIENCE`, entonces no arranca y nombra cada variable que falta.

### Observabilidad

### HU-28 — Logs estructurados y request id
Como **operador**, quiero logs JSON por request con id de correlación, para diagnosticar.
Origen: Observabilidad (fuente §4.1, §11.1) · Prioridad: Debe

- **CA-28.1** — Dado una request, cuando termina, entonces emite exactamente una línea JSON con `msg = request`, `request_id`, `method`, `path`, `latency_ms`, `status`, y `service`, `upstream` (si hubo ruta), `user_id` (si se autenticó) y `trace_id` (si hay traza).
- **CA-28.2** — Dado una query con `api_key`, entonces el log registra el path sin query string.
- **CA-28.3** — Dado el status, entonces 5xx = ERROR, 4xx = WARN, resto INFO; no se emiten líneas DEBUG.
- **CA-28.4** — Dado `X-Request-ID` entrante, entonces se reutiliza; si no, se genera uno aleatorio de ≥ 64 bits en hex; va en la respuesta (incluidos errores de cualquier etapa) y en el request al upstream.
- **CA-28.5** — Dado una conexión WebSocket o una respuesta en streaming, entonces el envoltorio del logging permite hijack y flush y el log registra el status real (101 o el del stream).
- **CA-28.6** — Dado registro/baja/desactivación de servicios, cambios de peso/límite/upstreams, fallos y recuperaciones del poller, arranque y apagado, entonces cada uno genera su línea de log.

### HU-29 — Métricas Prometheus
Como **Prometheus**, quiero raspar métricas del gateway, para monitorear su salud y la de los servicios.
Origen: Observabilidad (fuente §11.2) · Prioridad: Debe

- **CA-29.1** — Dado `GET /metrics` con token, entonces expone las 9 métricas de fuente §11.2 con sus etiquetas, más las del runtime y del proceso; `GET /metrics` en el puerto público da 404.
- **CA-29.2** — Dado una request sin ruta, entonces `gateway_requests_total` usa `service = unknown`.
- **CA-29.3** — Dado el histograma, entonces sus buckets son 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000 ms.
- **CA-29.4** — Dado fallos de upstream, entonces `reason` es `timeout`, `connection`, `5xx`, `circuit_open` o `deadline` según la causa (un test por cada valor). Un timeout de conexión (dial o handshake TLS) es `connection`; `timeout` son los headers que no llegan dentro de `timeout_ms` (B-43).
- **CA-29.5** — Dado el breaker, entonces el gauge vale 0, 1 o 2 según su estado; `gateway_upstream_healthy` es 1/0 por instancia.
- **CA-29.6** — Dado una escritura que llega a una sola instancia antes de su recarga, entonces su `gateway_config_version` difiere del de la otra; tras la recarga, coinciden.

### HU-30 — Reglas de alerta
Como **operador**, quiero alertas sobre las condiciones críticas, para enterarme antes que los usuarios.
Origen: Observabilidad (fuente §11.3) · Prioridad: Debe

- **CA-30.1** — Dado el compose local, entonces trae un archivo de reglas de Prometheus con las 10 alertas de fuente §11.3 (nombre, condición, duración, severidad).
- **CA-30.2** — Dado el archivo, entonces pasa `promtool check rules`.
- **CA-30.3** — Dado `promtool test rules` con series de prueba, entonces cada una de las 10 alertas se dispara cuando se cumple su condición durante su duración y no se dispara un intervalo antes.
- **CA-30.4** — Dado Prometheus en el compose, entonces raspa `/metrics` con el token de lectura cada 15 s, evalúa reglas cada 15 s y su UI está en el puerto 9091.

### HU-31 — Trazas distribuidas
Como **operador**, quiero trazas OTLP que sigan la request hasta los servicios, para ver dónde se pierde el tiempo.
Origen: Observabilidad (fuente §11.4) · Prioridad: Debe

- **CA-31.1** — Dado `OTEL_EXPORTER_OTLP_ENDPOINT` vacío, entonces no se generan ni exportan trazas.
- **CA-31.2** — Dado un endpoint y una request con `traceparent`, entonces se respeta ese contexto (incluida su decisión de muestreo); sin él, se abre una traza nueva con la tasa `OTEL_TRACES_SAMPLER_ARG` (con tasa 1, todas; con 0, ninguna).
- **CA-31.3** — Dado una request muestreada, entonces hay un span raíz, un span por Auth y por RateLimit, y uno por intento al upstream con instancia y status.
- **CA-31.4** — Dado el envío al upstream, entonces lleva `traceparent`; el `trace_id` aparece en el log.

### HU-32 — Liveness y readiness
Como **orquestador**, quiero `/healthz` y `/readyz`, para reiniciar o sacar de rotación una instancia.
Origen: API de administración (fuente §8) · Prioridad: Debe

- **CA-32.1** — Dado el proceso vivo, cuando `GET /healthz` (sin token), entonces 200 con body vacío sin consultar dependencias.
- **CA-32.2** — Dado la tabla cargada y la base respondiendo en < 1 s, `GET /readyz` (sin token) da 200.
- **CA-32.3** — Dado la tabla sin cargar → 503 `routes not loaded`; base que tarda ≥ 1 s o no responde → 503 `database unavailable`; durante el apagado → 503 `shutting down`.
- **CA-32.4** — Dado Redis detenido, `/readyz` da 200.

### Despliegue

### HU-33 — Imagen mínima y entorno local
Como **operador**, quiero una imagen pequeña y un entorno local completo, para desarrollar y desplegar fácil.
Origen: Despliegue (fuente §12, §12.2) · Prioridad: Debe

- **CA-33.1** — Dado el build, entonces produce un binario estático en una imagen < 20 MB con certificados CA, capaz de llamar a un upstream HTTPS público.
- **CA-33.2** — Dado `docker compose up`, entonces levanta PostgreSQL, Redis, Prometheus (9091, con token de lectura) y el gateway (8080, 9090), y una request de punta a punta contra un servicio de ejemplo responde 200.
- **CA-33.3** — Dado el README, entonces explica usar `host.docker.internal` en `upstream_url` cuando el servicio corre en la máquina.
- **CA-33.4** — Dado el compose, entonces permite levantar 2 instancias del gateway para las pruebas multi-instancia (CA-03.6, 12.3, 15.5, 25.4).

### Deseables (fuente §13)

### HU-34 — Canary por header o cookie
Como **operador admin**, quiero que testers internos fuercen la versión canary con un header o cookie, para probarla antes del reparto por porcentaje.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-34.1** — Dado una ruta con `canary_match {type: header|cookie, name, value}` y una request que lo cumple (valor exacto), cuando hay candidatas del mismo patrón (RN-01), entonces gana esa ruta ignorando los pesos.
- **CA-34.2** — Dado una request que no lo cumple, entonces la ruta se trata como cualquier otra por peso.
- **CA-34.3** — Dado varias rutas que cumplen la condición, entonces se reparte entre ellas por peso.
- **CA-34.4** — Dado un `canary_match` con `type` inválido o `name` vacío, entonces 400 (API) o 502 (registro, CA-17.6).
- **CA-34.5** — Dado un método no permitido por la ruta canary, entonces se descarta igual (HU-01).

### HU-35 — Enrutamiento por host
Como **operador admin**, quiero que una ruta se limite a un host, para servir `api.` y `partners.` con el mismo path hacia destinos distintos.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-35.1** — Dado una ruta con `host: api.empresa.com`, cuando llega una request con `Host` `API.empresa.com:8080`, entonces es candidata (sin mayúsculas, sin puerto); con otro host, no.
- **CA-35.2** — Dado una ruta sin `host`, entonces es candidata para cualquier host.
- **CA-35.3** — Dado el mismo prefijo, cuando coinciden una ruta con host y otra sin host, entonces gana la de host; el peso solo desempata entre iguales.
- **CA-35.4** — Dado un `host` con formato inválido o con `*`, entonces 400 (API) o 502 (registro).

### HU-36 — Caché de respuestas
Como **cliente final**, quiero respuestas rápidas de contenido cacheable, para reducir la carga de los servicios.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-36.1** — Dado una ruta con `cache_enabled`, cuando un GET recibe 200 con `Cache-Control: max-age=N` (o `s-maxage`, que gana) y sin `private`/`no-store`/`no-cache`, entonces se guarda en Redis N s; el GET siguiente se sirve sin llamar al upstream con `X-Cache: HIT`; el primero lleva `X-Cache: MISS` (S-18).
- **CA-36.2** — Dado la clave, entonces incluye id de ruta, path, query y los headers de `Vary`; `Vary: *` no se cachea.
- **CA-36.3** — Dado una request con `Authorization` o API key y una respuesta sin `Cache-Control: public`, entonces no se cachea.
- **CA-36.4** — Dado una respuesta > 1 MB, con `Set-Cookie`, status ≠ 200 o método ≠ GET, entonces no se cachea.
- **CA-36.5** — Dado Redis detenido, entonces se llama al upstream sin error para el cliente.
- **CA-36.6** — Dado un HIT, entonces igual pasa por CORS, auth y rate limit.
- **CA-36.7** — Dado N s después (reloj inyectable), entonces la entrada vence y la siguiente request es MISS.

### HU-37 — Compresión de respuestas
Como **cliente final**, quiero respuestas comprimidas, para gastar menos ancho de banda.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-37.1** — Dado `Accept-Encoding` con `gzip` o `br` y una respuesta sin `Content-Encoding`, de tipo `text/*`, `application/json`, `application/xml` o `application/javascript` y ≥ 1024 bytes, entonces se comprime con `Content-Encoding` y `Vary: Accept-Encoding`; si acepta ambos, `br`.
- **CA-37.2** — Dado una respuesta ya comprimida, de otro tipo, < 1024 bytes, `text/event-stream`, gRPC o WebSocket, entonces no se comprime.
- **CA-37.3** — Dado la respuesta comprimida, cuando se descomprime, entonces es idéntica byte a byte al original.
- **CA-37.4** — Dado un `Accept-Encoding` sin `gzip` ni `br`, entonces la respuesta sale sin cambios.

### HU-38 — TLS y mTLS hacia los upstreams
Como **operador admin**, quiero configurar una CA y un certificado de cliente por servicio, para hablar de forma segura con upstreams internos.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-38.1** — Dado un servicio registrado con `tls_profile` que tiene CA propia, cuando el upstream es `https`, entonces el gateway verifica su certificado contra esa CA.
- **CA-38.2** — Dado un perfil con certificado de cliente, entonces el gateway lo presenta al upstream (mTLS).
- **CA-38.3** — Dado un certificado de upstream que no verifica, entonces el intento falla como error de conexión (cuenta para reintentos y breaker); no hay opción para saltar la verificación.
- **CA-38.4** — Dado un perfil inexistente o ilegible, entonces el registro responde 400 y no cambia nada.
- **CA-38.5** — Dado la clave privada del cliente, entonces no aparece en la base, logs ni auditoría.

### HU-39 — Listas de IPs por ruta
Como **operador admin**, quiero permitir o bloquear rangos CIDR por ruta, para restringir accesos sensibles.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-39.1** — Dado `ip_deny` y una IP que coincide, entonces 403 `ip not allowed` antes de la autenticación.
- **CA-39.2** — Dado `ip_allow` no vacía y una IP fuera de ella, entonces 403 `ip not allowed`.
- **CA-39.3** — Dado una IP en ambas listas, entonces 403.
- **CA-39.4** — Dado ambas listas vacías, entonces no se filtra.
- **CA-39.5** — Dado la IP, entonces se resuelve igual que en rate limit (`TRUSTED_PROXIES`); un CIDR inválido da 400 (API) o 502 (registro).

### HU-40 — Validación contra OpenAPI
Como **servicio**, quiero que el gateway rechace requests inválidas según mi spec, para no recibir basura.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-40.1** — Dado un servicio con `validate_requests: true`, cuando se descubre, entonces cada ruta guarda el schema de su operación, con los `$ref` internos (`#/components/...`) resueltos.
- **CA-40.2** — Dado un `$ref` externo, entonces se registra WARN con la ruta y el `$ref`, y esa parte no se valida; un `$ref` interno que no existe hace fallar el registro (502).
- **CA-40.3** — Dado un parámetro de path/query/header requerido ausente o de tipo incorrecto, entonces 400 `invalid request: <detalle>` sin llegar al upstream.
- **CA-40.4** — Dado un body `application/json` que no cumple el schema, entonces 400 `invalid request: <detalle>`; otros content-types no se validan.
- **CA-40.5** — Dado `validate_requests: false` (default) o una ruta `manual`, entonces no se valida.
- **CA-40.6** — Dado una request válida, entonces el upstream recibe el body idéntico.
- **CA-40.7** — Dado una request inválida y sin credencial en una ruta `jwt`, entonces 401 (la validación corre después de Auth y RateLimit).

### HU-41 — HTTP/2 y gRPC
Como **cliente final**, quiero hablar HTTP/2 y gRPC a través del gateway, para usar servicios gRPC, incluido streaming.
Origen: Deseables (fuente §13) · Prioridad: Debería

- **CA-41.1** — Dado un cliente HTTP/2 sin TLS (h2c), cuando llama al puerto público, entonces el gateway lo acepta y aplica el pipeline.
- **CA-41.2** — Dado un upstream `https` que negocia h2 por ALPN, o un servicio `http` con `http2: true`, entonces el gateway le habla HTTP/2.
- **CA-41.3** — Dado una request gRPC (`content-type` `application/grpc*`), entonces se conservan `TE` y `Trailer`, y los trailers `grpc-status` y `grpc-message` del upstream llegan al cliente.
- **CA-41.4** — Dado un corte del gateway en una request gRPC, entonces responde HTTP 200 con `content-type: application/grpc` y `grpc-status`/`grpc-message` según RN-22, sin body de texto.
- **CA-41.5** — Dado un stream (cliente, servidor o bidireccional) que dura más que `REQUEST_DEADLINE_MS` y que el timeout de escritura (en el test, ambos reducidos a 1 s), entonces sigue abierto y los mensajes fluyen sin esperar el body completo.
- **CA-41.6** — Dado una llamada gRPC, entonces aplican breaker, rate limit y métricas; los logs y métricas registran el status HTTP equivalente del corte (p. ej. 429), no 200.

## 6. Reglas de negocio

| ID | Regla |
|---|---|
| RN-01 | **Prefijo estático y patrón:** el prefijo estático es todo lo anterior al primer `{`; una ruta coincide si el path empieza con él, en límite de segmento, y el resto del patrón coincide por segmentos (CA-01.10); la `/` final del patrón no cuenta (CA-01.13). Gana el prefijo más largo y después el patrón más específico; el peso solo reparte entre rutas con el mismo patrón, que incluye el texto antes y después de cada `{…}` (HU-01, HU-02, C-05, C-07). La prioridad no reemplaza a la auth: RN-29 (C-08). |
| RN-02 | **Orden de selección:** normalizar path → filtrar por host → rutas cuyo patrón coincide (RN-01) → prefijo más largo → patrón más específico → host específico sobre sin host → método (si ninguna ruta de ese patrón lo acepta, 404; no se cae a una ruta menos específica) → `canary_match` → peso → (suma 0) `created_at` más antiguo (C-05). |
| RN-03 | **Fallas cerradas:** auth desconocida → 401. **Fallas abiertas:** Redis caído → rate limit pasa, API keys van a la base, caché se omite. |
| RN-04 | **Estado local:** circuit breaker, expulsión pasiva y presupuesto de reintentos son locales a cada instancia. |
| RN-05 | **Estado compartido (Redis):** contadores de rate limit, caché de API keys, caché de respuestas, lock del poller y salud por instancia. |
| RN-06 | **Actor de auditoría:** `admin`, `readonly`, `register`, `health-poller` o `anonymous` (401). Nunca el token. |
| RN-07 | **Desactivación:** `deactivated_by` ∈ {`manual`, `health`}. El poller solo reactiva `health`; re-registrar con `register` reactiva solo `health`, y con `ADMIN_TOKEN`, cualquiera (C-06). |
| RN-08 | **Rutas descubiertas vs manuales:** `source` ∈ {`openapi`, `manual`}; el descubrimiento solo toca `openapi`, respeta `pinned_fields` y nunca pisa una manual. |
| RN-09 | **Identidad:** el gateway elimina `X-User-ID` y `X-User-Scopes` del cliente antes de cualquier filtro. |
| RN-10 | **Reintentos:** solo métodos idempotentes (o error antes de enviar); máximo 20 % de las requests de los últimos 10 s por servicio y por instancia; y solo si la request no tiene body o declara `Content-Length` ≤ 1 MB (1 048 576 bytes); si no, un solo intento (C-01). Solo con el circuito cerrado: un probe tiene un solo intento (C-10). |
| RN-11 | **Fallo del breaker:** solo lo atribuible al upstream: 5xx final, error de conexión, headers que no llegan dentro de `timeout_ms` desde el fin del body o WebSocket fallido; el plazo vencido esperando los headers, solo si un intento anterior de la request ya falló así; < 500 es éxito; sin resultado en los demás casos (cliente que se fue, body que falló o no llegó a tiempo, plazo vencido antes de llamar al upstream). Las transiciones, en la tabla de HU-14 (C-10, C-12). |
| RN-12 | **API keys:** `gw_` + 64 hex; solo se guarda SHA-256; en claro se muestra una sola vez; caché 60 s; revocar la borra del caché. Con `service_id`, la clave solo sirve para las rutas de ese servicio (otro servicio → 403); sin `service_id`, vale para todos según sus scopes. |
| RN-13 | **Permisos de administración:** `admin` todo; `readonly` solo GET; `register` solo `POST /gateway/register`; `/healthz` y `/readyz` sin token. Todo en el puerto 9090. |
| RN-14 | **Auditoría:** toda escritura, también las rechazadas (401 y 403) y fallidas; no se borra nunca; sin secretos. |
| RN-15 | **Baja en cascada:** borrar un servicio borra sus rutas y API keys, no la auditoría. |
| RN-16 | **Registro atómico:** todo `register` es una transacción; si falla, no cambia nada. |
| RN-17 | **Versión del servicio:** gana `version` del body; si falta, `info.version`. |
| RN-18 | **CORS único:** solo el gateway responde `Access-Control-*`; los del upstream se descartan. |
| RN-19 | **Apagado:** `/readyz` = 503; cierra el público primero; administración se mantiene durante el drenaje y cierra al final. |
| RN-20 | **Deseables:** host específico gana a sin host; deny gana a allow; caché solo con permiso del upstream (y `public` si hay credencial); validación y caché son opt-in. |
| RN-21 | **Respuestas:** errores en texto plano (salvo gRPC); listados `[]` si están vacíos; campos en snake_case; fechas en ISO 8601 UTC. |
| RN-22 | **Errores del gateway en gRPC:** 400 → 3 `INVALID_ARGUMENT`; 401 → 16 `UNAUTHENTICATED`; 403 → 7 `PERMISSION_DENIED`; 404 → 12 `UNIMPLEMENTED`; 413 y 429 → 8 `RESOURCE_EXHAUSTED`; 502 y 503 → 14 `UNAVAILABLE`; 504 → 4 `DEADLINE_EXCEEDED`. `grpc-message` = el texto del error HTTP. |
| RN-23 | **Formato de 401 público:** `unauthorized: <motivo>` para todo fallo de autenticación; 403 de scopes: `unauthorized: insufficient scopes`. |
| RN-24 | **Extensiones OpenAPI:** `x-gateway-auth` (`jwt`), `x-gateway-scopes` ([]), `x-gateway-rate-limit` (0), `x-gateway-timeout` (5000), `x-gateway-filters` ([]); deseables: `x-gateway-host` (ninguno), `x-gateway-canary-match` (ninguno), `x-gateway-ip-allow` ([]), `x-gateway-ip-deny` ([]), `x-gateway-cache` (false). Entre paréntesis, el valor si falta. |
| RN-25 | **Path:** se normaliza (`.`, `..`, `//`) antes de enrutar; `%2F`/`%2E` codificados, `;` y `\` sin codificar, `%5C` y `%00` → 400 (C-03). El upstream recibe el path normalizado. |
| RN-27 | **Prefijos entre servicios:** el prefijo estático (RN-01) de una ruta no puede quedar dentro del de una ruta de otro servicio, ni al revés, en límite de segmento; un prefijo idéntico sí (canary), y también el anidado cuando el servicio con el prefijo más corto tiene además el más profundo (canary con el mismo spec: compiten por peso). También es anidado, con las mismas excepciones, un prefijo que termina dentro de un segmento con `{` (`/api/v` de `/api/v{n}/orders`) y es prefijo textual del otro (`/api/v1/orders`). La `/` final del patrón no cuenta. Se compara solo el prefijo, contra todos los servicios (S-33, S-34) (C-04, C-07). Con el token `register`, una superposición nueva entre servicios necesita admin (RN-28). |
| RN-28 | **Límites del rol `register`** (C-06, H-29): en `POST /gateway/register` con el token `register`, un re-registro no cambia el `upstream_url` guardado (CA-16.10), no reactiva una desactivación `manual` (CA-16.11) no abre una superposición nueva con otro servicio, contada por par (servicio, prefijo) (CA-16.12), y no cambia `public_prefix`, `health_path`, `health_fail_threshold`, `cb_max_failures` ni `cb_cooldown_seconds` de un servicio existente (CA-16.13, C-07); cada caso da 403 y no cambia nada. Con `ADMIN_TOKEN`, `register` no tiene estos límites. Los 403 se auditan (RN-14). |
| RN-29 | **Ambigüedad entre patrones** (C-08, H-68, H-70): un patrón A *contiene* a B si todo path que coincide con B (CA-01.10) coincide con A; dos patrones *se solapan* si algún path coincide con los dos. Son *ambiguos* si se solapan y ninguno contiene al otro, o si se contienen mutuamente con formas distintas (`/r/{id}` y `/r/{a}.{b}`). No pueden existir dos rutas ambiguas o con el mismo patrón (CA-02.1) que tengan algún método en común (lista vacía = todos; `HEAD` cuenta como `GET`, porque los upstreams corren el handler de GET para un HEAD: C-09) y distinto `auth_type` o `auth_scopes` (como conjunto); da 409 (CA-16.14, CA-18.11). Si uno contiene estrictamente al otro, decide la prioridad de CA-01.10 sin restricción: `/users/me` en `/users/{id}`, `/r/{id}.pdf` en `/r/{id}`, `/x/{id}/orders` en `/x/{id}`. Se compara por segmento: un literal está en otro si son iguales y en un `{…}` si coincide con él; un `{…}` está en otro si su texto anterior extiende el del otro y el posterior también, y nunca en un literal; A está en B si tiene al menos los segmentos de B y cada uno está en el de B. Se compara contra las rutas de todos los servicios, también los inactivos (como S-34), en la transacción después de `bumpVersion` (S-35). Las rutas guardadas antes de C-08 no se revisan hasta la próxima escritura del servicio. |
| RN-26 | **Excepciones de streaming:** WebSocket y gRPC quedan exentos del timeout de escritura y de `REQUEST_DEADLINE_MS`; en gRPC, `timeout_ms` solo cuenta hasta recibir los headers de respuesta y no se reintenta después de enviar (S-21). |

## 7. Requisitos no funcionales

| ID | Requisito (medible) | Cómo se prueba |
|---|---|---|
| RNF-01 | Resolver la ruta sin acceso a base de datos y en < 1 ms (p99) con 1 000 rutas en la tabla, con paths de hasta 8 192 bytes (CA-07.4, C-08). | Benchmark + test que falla si hay consulta SQL en el camino caliente |
| RNF-02 | Un cambio de administración llega a todas las instancias en < 5 s. | Prueba con 2 instancias |
| RNF-03 | Un cambio aplica a la request siguiente en la instancia que lo recibió, sin reiniciar. | Test de integración |
| RNF-04 | Con Redis detenido: 0 respuestas 5xx causadas por Redis; las requests se atienden como si no hubiera límite ni caché; las API keys válidas pasan validándose en la base. | Test con Redis detenido |
| RNF-05 | Imagen de contenedor < 20 MB. | Chequeo de tamaño en CI |
| RNF-06 | Apagado: una request en curso de hasta 15 s termina con su respuesta normal. | Test de apagado (CA-26.5) |
| RNF-07 | Seguridad: sin secretos en código ni git; API keys solo como hash; tokens comparados en tiempo constante; query string y credenciales fuera de logs, métricas y auditoría; puerto 9090 no publicado en el compose fuera de la red interna; path normalizado (RN-25); JWKS solo por https, con `iss` y `aud` exigidos (CA-27.8, CA-27.9). | Revisión de seguridad en `/verificar` + tests |
| RNF-08 | Privacidad: se guarda `sub`/nombre de consumidor en logs, trazas y auditoría; no se registra la IP del cliente ni la query. El `actor` de auditoría es un rol, no una persona. La auditoría se conserva sin borrado. Retención: logs 30 días, trazas 7 días (pregunta 4). | Revisión de campos de log |
| RNF-09 | Concurrencia: toda la suite pasa con el detector de carreras activado. | CI |
| RNF-10 | Pool hacia upstreams: 200 conexiones inactivas en total, 20 por host, cierre a los 90 s. | Test de configuración |
| RNF-11 | Verificabilidad: cada CA del núcleo tiene al menos un test automatizado; los tiempos se controlan con reloj inyectable (S-01). | Informe de tests en `/verificar` |
| RNF-12 | Observabilidad: cada request produce exactamente 1 línea de log `request` y +1 en `gateway_requests_total`; las 10 alertas de HU-30 están cargadas y probadas. | Tests de logs/métricas + promtool |
| RNF-13 | Idioma y zona horaria: mensajes de error en inglés; fechas en UTC ISO 8601. No hay UI: accesibilidad e i18n de interfaz no aplican. | — |
| RNF-14 | Analítica de éxito (O1): `gateway_config_version` permite verificar sincronía; el tiempo de propagación se mide en la prueba de RNF-02. | Métricas del compose |

## 8. Modelo conceptual de datos

| Entidad | Atributos clave | Relaciones |
|---|---|---|
| Servicio | `name` (único), `version`, `upstream_url`, `public_prefix` (opcional), `health_path`, `is_active`, `deactivated_by`, `api_version`, `cb_max_failures`, `cb_cooldown_seconds`, `health_fail_threshold`, `initial_weight`, `registered_at`; deseables: `validate_requests`, `tls_profile`, `http2` | 1 servicio → N rutas; 1 servicio → N API keys (opcional) |
| Ruta | `id` estable, `source`, `path_pattern`, `upstream_url(s)`, `allowed_methods`, `strip_prefix`, `auth_type`, `auth_scopes`, `rate_limit_rpm`, `timeout_ms`, `retry_count`, `filters`, `weight`, `pinned_fields`, `created_at`; deseables: `canary_match`, `host`, `cache_enabled`, `ip_allow`, `ip_deny`, schema de request | N rutas → 1 servicio |
| API key | `key_hash` (único), `name`, `scopes`, `rate_limit_rpm`, `is_active`, `expires_at`, `rotated_from`, `created_at`, `last_used_at`, `service_id` (restringe la clave a ese servicio) | N claves → 0..1 servicio; `rotated_from` → otra clave |
| Auditoría | `at`, `actor`, `action`, `target`, `before`, `after`, `result`, `request_id` | Sin relación (sobrevive al borrado) |
| Estado de salud de instancia (efímero, Redis) | URL de instancia, fallos consecutivos, sana/no sana | Por instancia de upstream; compartido entre instancias del gateway |
| Perfil TLS (deseable) | nombre, CA, certificado y clave de cliente | Referenciado por servicio; las claves privadas no se guardan en la base |

## 9. Pantallas o puntos de entrada

No hay interfaz gráfica. Puntos de entrada:

| Punto de entrada | Para qué sirve | HU |
|---|---|---|
| Servidor público `:8080` (`/*`) | Tráfico de clientes: pipeline, proxy, WebSocket, gRPC | HU-01 a 15, 34 a 41 |
| `POST /gateway/register` | Registro y auto-descubrimiento | HU-16, 17 |
| `GET/POST /gateway/routes`, `PATCH/DELETE …/{id}` | Gestión de rutas | HU-18 |
| `PATCH …/weight`, `…/rate-limit`, `PUT …/upstreams` | Operación en caliente | HU-19 |
| `DELETE /gateway/services/{name}`, `POST …/deactivate` | Baja de servicios | HU-20 |
| `GET/POST /gateway/apikeys`, `DELETE …/{id}`, `POST …/{id}/rotate` | API keys | HU-21, 22 |
| `GET /gateway/audit` | Auditoría | HU-23 |
| `GET /metrics` | Métricas | HU-29 |
| `GET /healthz`, `GET /readyz` | Salud | HU-32 |
| Compose local + reglas de alerta | Entorno de desarrollo | HU-30, 33 |

## 10. Supuestos y decisiones

### 10.1 Decisiones del usuario (revisión de v0.1)

| # | Decisión | Dónde |
|---|---|---|
| D-01 | `public_prefix` es un campo del servicio, viene en `register`; sin prefijo no se quita nada. | HU-04, 16, 17 |
| D-02 | El poller chequea la unión sin repetir de los `upstream_urls` de las rutas (o el `upstream_url` del servicio). | CA-15.1 |
| D-03 | Instancia sana según el umbral de §7.4 (ver C-01). | HU-03, 15 |
| D-04 | Todo 401 público: `unauthorized: <motivo>`. | RN-23 |
| D-05 | Normalización de path y 400 ante `%2F`/`%2E`; también ante `;`/`\` crudos, `%5C` y `%00` (C-03). | CA-01.7, 01.8, RN-25 |
| D-06 | gRPC: conserva `TE`/`Trailer`, errores como `grpc-status`, streams exentos de deadline y timeout de escritura. | HU-41, RN-26 |
| D-07 | Validación OpenAPI lee `components` y resuelve `$ref` internos; externos → advertencia. | HU-40 |
| D-08 | Config de ruta de los deseables por API de rutas y por `x-gateway-*`; config de servicio en `register`. | HU-18, 17, RN-24 |
| D-09 | Nuevo rol `register` con `REGISTER_TOKEN`, solo `POST /gateway/register`. | HU-24, RN-13 |
| D-10 | Caché: opt-in por ruta, solo si el upstream lo permite, `public` si hay credencial, tope 1 MB. | HU-36 |
| D-11 | Canary por condición en la ruta; si no se cumple, compite por peso. | HU-34 |
| D-12 | Listas de IPs: el bloqueo gana; la lista permitida restringe. | HU-39 |
| D-13 | Validación opt-in por servicio; parámetros y body JSON. | HU-40 |

### 10.2 Contradicciones de la fuente resueltas

| # | Contradicción | Resolución |
|---|---|---|
| C-01 | §6.3 "sana si pasó su último health check" vs §7.4 "sale al llegar al umbral". | Manda §7.4 (D-03). |
| C-02 | §5.2 `unauthorized: <motivo>` vs motivos sueltos en §5.3/5.4. | Manda §5.2 (D-04). |
| C-03 | §3 no guarda `public_prefix` pero §4.8/§6.4 lo usan. | Campo del servicio (D-01). |
| C-04 | §7.4 "`upstream_urls` del servicio", pero es campo de la ruta. | D-02. |
| C-05 | §4.8 borra `TE`/`Trailer` y §7.2/§2 imponen límites que rompen gRPC (§13). | D-06. |
| C-06 | §9.1 solo lee `paths`, pero §13 valida schemas con `$ref`. | D-07. |
| C-07 | §4.2 "más los headers configurados" sin variable en §10. | Nueva variable `CORS_ALLOW_HEADERS` (S-05). |
| C-08 | §2 ambos servidores cierran vs §12 `/readyz` = 503 durante el drenaje. | RN-19 (relevamiento, hallazgo 5). |
| C-09 | §3 actor "nombre del token" vs §5.5 "el rol". | RN-06 (relevamiento, hallazgo 1). |

### 10.3 Supuestos propios

| # | Supuesto | Dónde |
|---|---|---|
| S-01 | Los tiempos fijos de producción (intervalos, TTL, ventanas, timeouts) se pueden inyectar o reducir **solo en tests**; en producción son los de fuente §10. | Todo |
| S-02 | 400 `invalid path` como texto del error de path codificado. | CA-01.8 |
| S-03 | `created_at` en rutas para desempatar cuando la suma de pesos es 0. | CA-02.3 |
| S-04 | Fallo de reconstrucción tras guardar: 500 `table rebuild failed`, el cambio queda, reintento por la recarga de respaldo, auditoría `error`. Fallo de base: 500 `internal error`, sin cambios. | CA-18.9 |
| S-05 | `CORS_ALLOW_HEADERS` (opcional, separada por coma) se suma a los headers fijos. | CA-06.3 |
| S-06 | `X-Forwarded-Proto` entrante se respeta solo desde `TRUSTED_PROXIES`; si no, `http`. `X-Forwarded-Host` = `Host` recibido. Las grafías con `_` de `Forwarded`, `X-Forwarded-For`, `-Host` y `-Proto` que manda el cliente no llegan al upstream (B-48). Los demás headers de reenvío y de IP del cliente, como dice CA-04.8 (C-13). **Riesgo aceptado:** un upstream que lea la primera IP de `X-Forwarded-For` detrás de un proxy que no está en `TRUSTED_PROXIES` ve la IP de ese proxy. En Kubernetes, `TRUSTED_PROXIES` lleva el CIDR del Ingress o del balanceador que está delante del gateway: si no, la IP de la conexión es la del Ingress para todos los clientes, y el rate limit por IP (CA-12.7) y los upstreams (`X-Forwarded-For`, `X-Real-IP`) ven a todos con la misma IP. | CA-04.5, CA-04.6, CA-04.8 |
| S-07 | JWKS caído: se usan las claves anteriores; sin claves nunca descargadas, 401 `unauthorized: invalid token`. Timeout de descarga 5 s. No afecta arranque ni `/readyz`. | CA-08.7 |
| S-08 | Redis caído al arrancar: arranca degradado, reintenta en segundo plano, `/readyz` 200. Los avisos van por PostgreSQL (arquitectura D-05), así que la propagación no depende de Redis. | CA-26.2 |
| S-09 | Sin Redis el poller no corre y el balanceo usa el último estado leído; sin dato, la instancia se considera sana. | CA-15.8 |
| S-10 | Tokens de administración ≥ 32 caracteres y distintos entre sí; `JWT_SECRET` ≥ 32 bytes. | CA-27.3 |
| S-11 | `register` acepta `health_path`, `api_version` e `initial_weight` (default 100) para que el canary de fuente §9.5 pueda registrar la v2 con peso 0. Desde C-06, el primer registro de la v2 lo hace un admin con `ADMIN_TOKEN` (CA-16.12); los siguientes, la v2 con su token `register`. | CA-16.3, 17.8 |
| S-12 | **Decidido por el usuario:** una API key con `service_id` solo sirve para las rutas de ese servicio (otro → 403 `unauthorized: API key not allowed for this service`, se chequea antes que los scopes); sin `service_id`, vale para todos según sus scopes. | CA-09.8, 09.9, RN-12 |
| S-13 | Extensiones `x-gateway-*` inválidas hacen fallar el registro con 502; una operación que choca con una ruta manual del mismo servicio no se crea (WARN). | CA-17.6, 17.9 |
| S-14 | Tolerancia de ±2 puntos en el reparto por peso con 10 000 requests. | CA-02.1 |
| S-15 | Rate limit con ventana deslizante exacta (por timestamps), no aproximada. | CA-12.1 |
| S-16 | 413 `request body too large` también en administración. | CA-24.7 |
| S-17 | `limit` > 1000 en auditoría se recorta a 1000 (no da error). | CA-23.4 |
| S-18 | Header `X-Cache: HIT/MISS` para observar la caché. | CA-36.1 |
| S-19 | Timeout de descarga del OpenAPI: 10 s. | CA-17.1 |
| S-20 | La expulsión pasiva (5 errores, 30 s) y el umbral del poller son independientes; una instancia está fuera si cumple cualquiera. | HU-03 |
| S-21 | En gRPC, `timeout_ms` cuenta solo hasta los headers de respuesta; no hay reintento tras enviar. | RN-26 |
| S-22 | Mapeo de códigos HTTP a `grpc-status` de RN-22; logs y métricas registran el status HTTP equivalente. | CA-41.4, 41.6 |
| S-23 | Textos nuevos de error: `field "<campo>" is not editable`, `forbidden: register-only token`, `ip not allowed`, `invalid request: <detalle>`, `shutting down`, `internal error`. | Varios |
| S-24 | PATCH de rutas: `id`, `service_id`, `source`, `pinned_fields` y `created_at` no son editables (400). | CA-18.5 |
| S-25 | Un cambio de `public_prefix` recrea las rutas descubiertas con ids nuevos. | CA-17.10 |
| S-26 | Caché: no se purga al editar o borrar una ruta; expira por TTL (la clave incluye el id de ruta). | HU-36 |
| S-27 | Compresión: `br` preferido; solo tipos de texto ≥ 1024 bytes. Host: coincidencia exacta, sin comodines. | HU-35, 37 |
| S-28 | Orden del pipeline con deseables: IPFilter entre RouteMatch y Auth; validación entre RateLimit y Filters; caché y compresión dentro de Proxy. | §4 |
| S-29 | RNF-01 usa 1 000 rutas como tamaño de prueba (no está en la fuente). | RNF-01 |
| S-31 | 1 MB = 1 048 576 bytes en el tope de reintentos. Con un solo intento, si se agota el plazo (CA-13.6) sigue rigiendo el 504 (C-01). | CA-13.9, 13.10 |
| S-32 | No se admiten matrix params (`/users;id=1`): un `;` crudo da 400 porque Tomcat y Spring lo resuelven (`..;` como `..`). Quien lo necesite manda `%3B`, que llega codificado (C-03). | CA-01.8 |
| S-33 | RN-27 compara solo el prefijo estático, sin métodos ni host: es más estricto y evita casos borde (host vacío vale para todos) (C-04). | RN-27 |
| S-34 | RN-27 compara contra las rutas de todos los servicios, también los inactivos, para que reactivar uno no deje prefijos anidados (C-04). | RN-27 |
| S-35 | El chequeo de RN-27 corre en la transacción después del `UPDATE config_state`, cuyo bloqueo de fila serializa a los escritores: dos registros simultáneos no pasan los dos (C-04). | CA-16.9, 18.10 |
| S-36 | Coincidencia por patrón (C-05): con `{` en medio de un segmento (`/v{n}/items`) el segmento se compara por segmentos y no por límite del prefijo, así que `/v2/items` coincide (antes no). El patrón agrupa por su forma: los nombres de `{…}` no cuentan. Los literales distinguen mayúsculas, como el prefijo: un upstream que no las distingue puede servir `/x/1/ORDERS` con la ruta de `/x/{id}` (riesgo aceptado). Un path sin el segmento que pide el `{…}` (`/x/` para `/x/{id}`) no coincide. Desde C-07, el texto después de la última `}` del segmento también es literal (`/r/{id}.pdf` no coincide con `/r/42` ni comparte grupo con `/r/{id}`), lo que hay entre la primera `{` y la última `}` vale por cualquier texto no vacío, y la `/` final del patrón no cuenta (`/x/{id}/orders/` = `/x/{id}/orders`). | CA-01.10, CA-01.13, RN-01 |
| S-37 | Si dos patrones de forma distinta coinciden con un path y empatan en todo lo de CA-01.10 (`/{a}.x` y `/x.{a}` con `/x.x`), gana el de forma menor en orden de bytes: una misma request va siempre a la misma ruta y nunca se sortea entre formas distintas (C-07). Desde C-08 solo desempata entre rutas con la misma auth (RN-29). | CA-01.10 |
| S-38 | Topes del puerto público (C-08): 8 192 bytes de path, como el default de nginx, y 64 KiB de headers (`MaxHeaderBytes`). Son constantes, no variables de entorno. Con 1 000 rutas bajo el mismo prefijo, un path de 8 KiB cuesta unos 0,3 ms de lookup (medido: 2,5 ms con 64 KiB, H-71). | CA-07.4, CA-07.5, RNF-01 |
| S-39 | Override de método (C-09): el gateway rechaza los headers de override y el `_method` en la query de un POST (CA-07.6), pero no lee el body, así que no ve el `_method` de un formulario (Rails, Laravel, Symfony). **Requisito para los upstreams:** tener desactivado el override de método (`Rack::MethodOverride`, `_method` de Laravel, `http_method_override` de Symfony); si no, la auth por método de RN-29 no los protege. Se rechaza en vez de quitar el header porque quitarlo convierte en silencio un DELETE pedido en el POST que lo transporta. **Riesgo aceptado (H-89):** CA-07.6 compara el nombre `_method` exacto, pero PHP convierte `.`, el espacio y un `[` sin cerrar en `_`, saca los espacios iniciales y corta en NUL, así que `?.method=`, `?+_method=`, `?[method=` o `?_method%00x=` pasan y llegan como `$_GET['_method']`; el mismo requisito de arriba (override desactivado) cubre este caso. **Override de URL (C-11):** `X-Original-URL` y `X-Rewrite-URL`, que algunos frameworks usan para enrutar en vez del path (Symfony con `trusted_headers`, módulos de IIS), se rechazan con 400 (CA-07.7); no hace falta desactivarlos en el upstream. Un balanceador delante del gateway que los agregue (IIS/ARR) tiene que dejar de mandarlos. | CA-07.6, CA-07.7, RN-29 |
| S-40 | Probe con body lento (C-10): con N = 1 y cualquier request como probe, un cliente que manda el body a goteo ocupa el lugar hasta que vence `REQUEST_DEADLINE_MS` (15 s por defecto) y sale sin resultado; si lo repite (unas 4 veces por minuto), las demás requests del servicio reciben 503 mientras siga. **Riesgo aceptado.** Mitigación: bajar `REQUEST_DEADLINE_MS` o aplicar rate limit en las rutas con body de ese servicio. En la v1.1, una tasa mínima de body para los probes (T-92). Otros riesgos aceptados: un error transitorio en el probe reabre el circuito (no se reintenta) y el plazo desde la llegada le quita al upstream lo que dura el pipeline. | CA-14.2, CA-13.6 |
| S-41 | Falla atribuible al upstream (C-12): `timeout_ms` cuenta desde el fin del body, así que un cliente no puede provocar una falla con el upstream sano (H-100). **Riesgos aceptados:** (1) una ruta con `timeout_ms` mayor o igual al plazo que queda y un upstream colgado nunca suma fallos (el plazo vence antes, sin resultado); lo saca de servicio el health poller (HU-15); (2) un upstream que se cuelga después de empezar a leer el body, sin terminar de leerlo, tampoco suma fallos, por la misma razón; (3) `timeout_ms` ya no acota la lectura de la respuesta ni el envío del body: los acotan `REQUEST_DEADLINE_MS` y los timeouts del servidor. | CA-13.6, CA-13.7, CA-14.5, RN-11 |
| S-30 | Generales: un binario con dos servidores, Go; los servicios exponen `/openapi.json` y `health_path`; un balanceador termina TLS; Prometheus es el único sistema de métricas; por ahora solo local; deseables después del núcleo. | — |

## 11. Preguntas abiertas

- [ ] **1.** Dónde viven los certificados y claves de los perfiles TLS (HU-38). — Asumido: archivos montados en un directorio configurado por variable de entorno; el servicio referencia el perfil por nombre.
- [ ] **2.** gRPC/HTTP2 con clientes (HU-41): h2c entre balanceador y gateway. — Asumido: sí.
- [ ] **3.** Carga objetivo (req/s y latencia añadida por el gateway). — Asumido: se define con benchmark en `/arquitectura`; por ahora solo RNF-01.
- [x] **4.** Retención de logs y trazas, y hosting de producción. — Respondida (2026-10-19): logs 30 días, trazas 7 días; hosting en Kubernetes como destino y Docker Compose en local.
- [ ] **5.** `Origen: F-xx`: el relevamiento no numera funcionalidades. — Asumido: se cita por bloque del relevamiento y sección de la fuente.

## Historial de cambios

| Versión | Fecha | Cambio |
|---|---|---|
| 0.1 | 2026-10-17 | Borrador inicial: 41 HU (33 núcleo + 8 deseables), 21 RN, 14 RNF; decisiones de clarificación de la sección 13. |
| 0.2 | 2026-10-17 | Revisión contra la fuente: decisiones D-01 a D-09 (incluido rol `register`), contradicciones C-01 a C-09, faltantes M1–M16, criterios reescritos para ser verificables con valores exactos y reloj inyectable; RN-22 a RN-26; supuestos S-01 a S-30. |
| 0.3 | 2026-10-17 | S-12: una API key con `service_id` queda restringida a ese servicio (CA-09.8, CA-09.9, RN-12). |
| 1.0 | 2026-10-17 | Aprobado por el usuario. |
| 1.0 | 2026-10-17 | Corrección de detalle desde `/arquitectura`: CA-25.6 (versión global, D-06, resuelve la contradicción con CA-29.6) y S-08 (avisos por PostgreSQL, D-05). |
| 1.1 | 2026-10-17 | C-01: tope de 1 MB en el body para reintentos. Cambian CA-13.1, CA-13.3, CA-13.4 y RN-10; se agregan CA-13.9, CA-13.10 y S-31. |
| 1.2 | 2026-10-17 | C-02: JWKS solo por https y con `JWT_ISSUER`/`JWT_AUDIENCE` obligatorios. Se agregan CA-27.8 y CA-27.9; cambian CA-08.5, CA-08.6 y RNF-07. |
| 1.2 | 2026-10-17 | Corrección de detalle desde `/verificar` (H-22): CA-27.5 aclara que una variable real vacía cuenta como no definida (ya implementado en B-04). |
| 1.3 | 2026-10-17 | C-03: 400 `invalid path` también ante `;` y `\` sin codificar, `%5C` y `%00` (H-03 de la sexta verificación). Cambian CA-01.8, RN-25 y D-05; se agrega S-32. |
| 1.4 | 2026-10-17 | C-04: 409 si una ruta queda anidada con una de otro servicio (H-01 de la sexta verificación). Se agregan RN-27, CA-16.9, CA-18.10, S-33 a S-35; se aclara CA-02.1. |
| 1.4 | 2026-10-17 | Aclaración de RN-27 en T-73 (decidida con el usuario): un anidado no es conflicto si el servicio con el prefijo más corto también tiene el más profundo; sin esto, un canary con el mismo spec daba 409, contra CA-16.9. |
| 1.4 | 2026-10-18 | Corrección de detalle desde `/arreglar` B-19 (H-01 de la novena verificación): CA-18.10 nombra también el `DELETE`, que RN-27 ya prohibía (un borrado no puede dejar un anidado). |
| 1.5 | 2026-10-18 | C-05 (H-50 de la decimotercera verificación): el patrón se compara por segmentos y el peso solo reparte entre rutas del mismo patrón; la ruta más específica por path decide y, si no acepta el método, 404. Cambian HU-01, CA-01.3, CA-01.5, HU-02, CA-02.1, CA-34.1, RN-01 y RN-02; se agregan CA-01.9 a CA-01.11 y S-36. |
| 1.6 | 2026-10-19 | C-06 (H-29): límites del rol `register`. Se agregan RN-28 y CA-16.10 a CA-16.12; cambian CA-16.5, CA-16.9, RN-07, RN-27 y S-11. |
| 1.7 | 2026-10-19 | C-07 (H-57, H-58, H-60, H-61 de la decimocuarta verificación): el texto después de `}` cuenta para coincidir y para la forma; la `/` final del patrón no cuenta; RN-27 ve el `{` a mitad de segmento; con `register`, superposiciones por par (servicio, prefijo) y sin cambiar los campos de salud y breaker; tope de 3600 s para `cb_cooldown_seconds`. Cambian CA-01.10, CA-02.1, CA-16.4, CA-16.9, CA-16.12, CA-17.5, CA-18.2, CA-18.3, CA-18.10, RN-01, RN-27, RN-28 y S-36; se agregan CA-01.12, CA-01.13, CA-16.13 y S-37. |
| 1.7 | 2026-10-19 | Detalle desde T-87 (H-54, H-66): CA-15.1 aclara que `health_path` se guarda limpio y bien escapado (400 si no) y que el GET usa esa misma URL; `upstream_url` se guarda sin `/` final. |
| 1.8 | 2026-10-19 | C-08 (H-68, H-70, H-71, H-72 de la decimoquinta verificación): dos rutas ambiguas (RN-29) con distinta auth y métodos en común dan 409 en vez de decidirse por prioridad; el discovery compara por patrón; topes de 8 KiB de path (414) y 64 KiB de headers (431); 400 para `//`, `.` y `..` en patrones y prefijos. Se agregan RN-29, CA-07.4, CA-07.5, CA-16.14, CA-18.11 y S-38; cambian CA-01.10, CA-02.1, CA-16.4, CA-17.5, CA-17.7, CA-17.9, CA-18.2, RN-01, RNF-01 y S-37. |
| 1.8 | 2026-10-19 | Detalle desde T-89: CA-07.5 aclara que `net/http` lee hasta unos 8 KiB más que `MaxHeaderBytes` antes de responder 431. |
| 1.8 | 2026-10-19 | Detalle desde T-88 (aprobado por el usuario): en CA-01.10, el desempate entre dos `{…}` cuenta solo el texto antes de la primera `{` y después de la última `}`; contando el del medio, una ruta contenida en otra podía perder (`/x/{z}a` contra `/x/{a}-{b}-{c}`) y RN-29 dejaba guardarlas con distinta auth. |
| 1.8 | 2026-10-19 | Detalle (decidido por el usuario): se responde la pregunta abierta 4: logs 30 días, trazas 7 días; Kubernetes como destino y Docker Compose en local. RNF-08 nombra la retención. |
| 1.9 | 2026-10-19 | C-09 (H-81 de la decimosexta verificación): `HEAD` cuenta como `GET` al comparar métodos en RN-29; 400 `method override not allowed` ante headers de override de método o `_method` en la query de un POST. Se agregan CA-07.6 y S-39; cambian RN-29, CA-16.14 y CA-18.11. |
| 1.9 | 2026-10-19 | Detalle (decidido por el usuario en la decimoctava verificación): S-39 anota como riesgo aceptado los nombres que PHP pliega a `_method` (H-89); no cambia CA-07.6. |
| 2.0 | 2026-10-19 | C-10 (H-95 y H-96 de la decimoctava verificación): el breaker se define con una tabla de estados y transiciones (T1 a T13); decide antes de leer el body; en semiabierto hasta N = 1 probes, sea cual sea su body, con un solo intento y sin bufferizar; `REQUEST_DEADLINE_MS` corre desde que llega la request. Cambian CA-13.6, CA-14.1, CA-14.2, CA-14.3, CA-14.4, CA-14.5, RN-10 y RN-11; se agrega S-40. |
| 2.1 | 2026-10-19 | C-11 (H-94 c de la decimoséptima verificación): 400 `url override not allowed` ante `X-Original-URL` o `X-Rewrite-URL`, en el mismo chequeo que CA-07.6. Se agrega CA-07.7; cambia S-39. |
| 2.2 | 2026-10-19 | C-12 (H-100 y H-101 de la decimonovena verificación): solo es falla del breaker lo atribuible al upstream; `timeout_ms` cuenta desde el fin del body hasta los headers de respuesta; el plazo vencido mientras el cliente manda el body o antes de llamar al upstream queda sin resultado, y esperando los headers cuenta solo si un intento anterior ya falló por el upstream; con el tiempo agotado no empieza ni el primer intento. Cambian CA-13.6, CA-13.7, CA-14.5, RN-11 y la definición de resultado de HU-14; se agrega S-41. |
| 2.2 | 2026-10-20 | Detalle (B-40, H-109 y H-113 de la vigésima verificación, decidido por el usuario): en CA-13.7, `timeout_ms` también cubre la conexión al upstream, con o sin body, y su timeout es un error de conexión (reintento, falla del breaker y de la instancia); en S-41 (2), el upstream que se cuelga después de empezar a leer el body. |
| 2.2 | 2026-10-20 | Detalle (B-42, H-111): en CA-11.2, una identidad que no puede ir en un header da 401 `invalid token` sin llamar al upstream. |
| 2.2 | 2026-10-20 | Detalle (B-43, H-126 de la vigesimoprimera verificación, decidido por el usuario): en CA-29.4, un timeout de conexión cuenta como `reason="connection"` y `timeout` queda para los headers que no llegan. |
| 2.2 | 2026-10-20 | Detalle (B-48, H-128 de la vigesimosegunda verificación, decidido por el usuario): en S-06, las grafías con `_` de los headers de reenvío del cliente no llegan al upstream. |
| 2.3 | 2026-10-20 | C-13 (H-129 y H-130 de la vigesimosegunda verificación): CA-04.5 fija `X-Forwarded-For` (solo el peer desde un peer no confiable), `X-Real-IP` y `X-Forwarded-Prefix`; se agrega CA-04.8 (ningún header de reenvío o de IP del cliente llega al upstream, en ninguna grafía, salvo los que conserva un proxy confiable); S-06 suma el riesgo de los proxies no declarados y la nota de Kubernetes. |
