# Entrega — API Gateway v1.0.0

> Fecha: 2026-10-21 · Spec v2.3 · Verificación del 2026-10-21 (vigesimosexta, APTO, sobre `5214e03`)

**Estado:** preparada y **sin publicar**. Antes del tag y del despliegue faltan:

| # | Falta | Quién |
|---|---|---|
| 1 | Mergear el PR [DeiviBob/api-gateway#20](https://github.com/DeiviBob/api-gateway/pull/20) (B-52 y la verificación APTO) y el PR de esta entrega. Hoy `main` está en `84f9cf4`, que la vigesimoquinta dio NO APTO por H-161 | Usuario |
| 2 | La salida de `TestCA_33_1` en local sobre `main` con B-52 (§3.4). En el sandbox no hay internet | Usuario |
| 3 | Confirmar el tag `v1.0.0` sobre el `main` resultante | Usuario |
| 4 | Confirmar el despliegue en Kubernetes (§3) | Usuario |

## 1. Qué se entregó
| HU | Título | Estado |
|---|---|---|
| HU-01 | Resolver la ruta por prefijo más largo y patrón más específico | ✅ Entregada |
| HU-02 | Reparto canary por peso | ✅ Entregada |
| HU-03 | Balancear entre instancias sanas del upstream | ✅ Entregada |
| HU-04 | Reescritura de path y headers de reenvío | ✅ Entregada |
| HU-05 | Proxy de WebSocket | ✅ Entregada |
| HU-06 | CORS centralizado | ✅ Entregada |
| HU-07 | Límite de tamaño del body | ✅ Entregada |
| HU-08 | Autenticación JWT | ✅ Entregada |
| HU-09 | Autenticación por API key | ✅ Entregada |
| HU-10 | Auth por ruta, scopes y proveedores extensibles | ✅ Entregada |
| HU-11 | Filtros de headers y anti-suplantación | ✅ Entregada |
| HU-12 | Rate limiting distribuido | ✅ Entregada |
| HU-13 | Timeout, reintentos y plazo total | ✅ Entregada |
| HU-14 | Circuit breaker por servicio | ✅ Entregada |
| HU-15 | Health poller | ✅ Entregada |
| HU-16 | Registrar o actualizar un servicio | ✅ Entregada |
| HU-17 | Auto-descubrimiento desde OpenAPI | ✅ Entregada |
| HU-18 | Gestionar rutas a mano | ✅ Entregada |
| HU-19 | Cambiar peso, rate limit y upstreams en caliente | ✅ Entregada |
| HU-20 | Dar de baja o desactivar un servicio | ✅ Entregada |
| HU-21 | Crear, listar y revocar API keys | ✅ Entregada |
| HU-22 | Rotar una API key sin corte | ✅ Entregada |
| HU-23 | Auditoría de escrituras | ✅ Entregada |
| HU-24 | Autenticación y roles de la API de administración | ✅ Entregada |
| HU-25 | Tabla de rutas en memoria sincronizada entre instancias | ✅ Entregada |
| HU-26 | Arranque, migraciones y apagado ordenado | ✅ Entregada |
| HU-27 | Configuración por variables de entorno | ✅ Entregada |
| HU-28 | Logs estructurados y request id | ✅ Entregada |
| HU-29 | Métricas Prometheus | ✅ Entregada |
| HU-30 | Reglas de alerta | ✅ Entregada |
| HU-31 | Trazas distribuidas | ✅ Entregada |
| HU-32 | Liveness y readiness | ✅ Entregada |
| HU-33 | Imagen mínima y entorno local | ✅ Entregada |
| HU-34 a HU-41 | Deseables: canary por header, host, caché, compresión, TLS/mTLS, listas de IPs, validación OpenAPI, HTTP/2 y gRPC | ⏳ Pendientes (T-49 a T-58), fuera de la v1.0 |

Matriz completa (51 ✅ · 0 ❌ · 0 ⚠️): `docs/05-verificacion.md` §2.

## 2. Cómo usarlo
- **Local:** `cp .env.example .env`, completar los secretos con `openssl rand -hex 32` (`POSTGRES_PASSWORD` con `-hex 16`) y `docker compose up --build`. Público en `localhost:8080`, administración en `127.0.0.1:9090`, Prometheus en `127.0.0.1:9091`. `curl localhost:8080/echo/hello` responde el servicio de ejemplo.
- **Registrar un servicio:** `POST :9090/gateway/register` con `REGISTER_TOKEN` o `ADMIN_TOKEN`. El gateway descarga `<upstream_url>/openapi.json` (README, "Registrar un servicio").
- **Usuarios de prueba:** no hay usuarios. El acceso es por token de rol (`ADMIN_TOKEN`, `ADMIN_READONLY_TOKEN`, `REGISTER_TOKEN`) en la administración, y por JWT o API key en las rutas. Cada entorno genera sus propios valores; ninguno está en el repo.

## 3. Despliegue
| Entorno | Dónde | Cómo se actualiza |
|---|---|---|
| Local | Docker Compose (`compose.yaml`) | `docker compose up --build` |
| CI | GitHub Actions (`.github/workflows/`) | En cada PR: lint, tests, integración, `govulncheck`, `promtool` e imagen < 20 MB |
| Producción | Kubernetes ≥ 1.30 administrado (D-17; DOKS o GKE Autopilot, a elegir), con Postgres 18 y Redis 8 administrados | `kubectl apply -k deploy/k8s` con un tag de imagen nuevo e inmutable. **No desplegado:** espera la confirmación del usuario |

### 3.1 Qué trae `deploy/k8s/` (validado con `kustomize build` y `kubeconform -strict`, Kubernetes 1.31: 9 recursos válidos)
| Recurso | Lo importante |
|---|---|
| `Namespace` | `api-gateway` |
| `ConfigMap` | Todo menos los secretos (arquitectura §10). `TRUSTED_PROXIES` con un CIDR de ejemplo que hay que reemplazar |
| `Secret` (a mano) | `secret.example.yaml` lista las claves y el comando `kubectl create secret`. No está en la base, para que nunca se aplique vacío |
| `Deployment` | 2 réplicas, `RollingUpdate` con `maxUnavailable: 0`. Probes: liveness y startup en `/healthz`; readiness en `/readyz`, con timeout de 2 s y 3 fallos, porque `/readyz` consulta la base con 1 s de tope (CA-32.2). `terminationGracePeriodSeconds: 25` y `preStop` de 5 s con la acción `sleep`, porque la imagen `scratch` no tiene shell. Corre como 65532, con la raíz de solo lectura y sin capacidades. Sin `HTTP_PROXY`/`HTTPS_PROXY` |
| `Service` | `api-gateway` (8080) y `api-gateway-admin` (9090), los dos `ClusterIP` |
| `PodDisruptionBudget` | `minAvailable: 1` |
| `NetworkPolicy` | 8080 solo desde `ingress-nginx`; 9090 solo desde `monitoring` y `gateway-admin` (ajustar las etiquetas) |
| `Ingress` | Ejemplo para ingress-nginx: body de 11 MB, para que el 413 lo dé el gateway; timeouts de 3600 s para WebSocket |

Comprobado en Docker: la imagen arranca y atiende con `read_only`, `cap_drop: ALL`, `no-new-privileges` y el usuario 65532. `/readyz` da 200, `/echo/hello` da 200 y `-healthcheck` sale con 0.

### 3.2 Checklist previo (antes de `kubectl apply`)
1. PR #20 y el de esta entrega mergeados; CI en verde en `main`.
2. `make build` en `main`, push de la imagen con tag inmutable (`1.0.0`, nunca `latest`) y el `newName` de `kustomization.yaml` apuntando a ese registro.
3. Postgres administrado creado, con backup diario y PITR de 7 días, y **una restauración probada** (§4). El DSN con `sslmode=require`.
4. Redis administrado, sin persistencia ni AOF (arquitectura §17: una API key revocada no puede volver del disco).
5. El Secret creado con valores nuevos (`openssl rand -hex 32`), distintos de los de cualquier otro entorno.
6. El ConfigMap revisado:
   - `TRUSTED_PROXIES` con el CIDR de los pods del Ingress o del LB;
   - `REDIS_ADDR`;
   - `CORS_ORIGINS`;
   - JWKS o `JWT_SECRET`;
   - `OTEL_EXPORTER_OTLP_ENDPOINT`.
7. Que el cluster no inyecte `HTTP_PROXY`/`HTTPS_PROXY` en el pod. La imagen `scratch` no tiene shell ni `env`, así que se mira en la spec: `kubectl -n api-gateway get pod -l app.kubernetes.io/name=api-gateway -o yaml | grep -i proxy` tiene que salir vacío, salvo `NO_PROXY` con los upstreams.
8. NetworkPolicy con las etiquetas reales del namespace del Ingress y del de monitoreo. Prometheus raspando `api-gateway-admin:9090/metrics` con `ADMIN_READONLY_TOKEN` como `credentials_file`.
9. Las alertas de §4.1 cargadas en el Prometheus o Alertmanager de producción.
10. Retención en el backend de observabilidad: logs 30 días y trazas 7 días (§4).

### 3.3 Publicación (cada paso con confirmación del usuario)
```sh
kubectl -n api-gateway create secret generic api-gateway ...   # ver secret.example.yaml
kubectl apply -k deploy/k8s
kubectl -n api-gateway rollout status deploy/api-gateway --timeout=5m
```
Las migraciones corren al arrancar, una instancia a la vez (lock de goose, CA-26.4). La primera réplica las aplica y la segunda espera.

### 3.4 Verificación después de publicar
| Prueba | Esperado |
|---|---|
| `kubectl -n api-gateway get pods` | 2/2 `Running`, `READY 1/1` |
| `curl https://api.example.com/<ruta sin auth>` | La respuesta del servicio, con `X-Request-Id` |
| Una ruta `jwt` sin token | 401 |
| Prometheus: `up{job="gateway"}` | 1 por réplica; ninguna de las 10 alertas ni de las 3 de §4.1 disparada |
| `gateway_active_routes` | > 0 |
| Una IP real en `X-Real-IP` del upstream (y no la del Ingress) | Confirma `TRUSTED_PROXIES` |
| Logs del pod | Líneas JSON `request` con `status`, `latency_ms` y `service` |

**CA-33.1 en local sobre `main`** (pedido del usuario): **pendiente.** El usuario la reportó como PASS, pero la salida todavía no está pegada acá; en el sandbox no se puede correr, porque necesita internet. Se completa con la salida de:
```sh
git checkout main && git pull && go test -count=1 -tags e2e -run TestCA_33_1 -v ./test/e2e/...
```
```text
(pegar la salida acá)
```

### 3.5 Plan de vuelta atrás
| Situación | Qué hacer | Tiempo |
|---|---|---|
| El rollout no termina (probes en rojo) | `RollingUpdate` con `maxUnavailable: 0` deja las réplicas viejas atendiendo. `kubectl -n api-gateway rollout undo deploy/api-gateway` | < 2 min |
| Errores después del rollout (5xx, alertas) | `kubectl -n api-gateway rollout undo deploy/api-gateway` (o `--to-revision=N`; se guardan 5 revisiones) | < 2 min |
| Configuración mala (ConfigMap o Secret) | Volver a aplicar la versión anterior del ConfigMap o del Secret y `kubectl -n api-gateway rollout restart deploy/api-gateway`. Si una variable es inválida, el pod no arranca y el log la nombra; las réplicas viejas siguen | < 5 min |
| Migración con problemas | Las migraciones expanden y después contraen, así que la imagen anterior funciona con el esquema nuevo: alcanza con `rollout undo`. Las bajadas de goose existen pero no se aplican solas. Si hay que bajar el esquema, primero un backup, y con confirmación | Según el caso |
| Datos dañados en Postgres | Restaurar con PITR (7 días) en una instancia nueva, apuntar el DSN y reiniciar. Con confirmación | 30–60 min |
| Primera publicación fallida | `kubectl delete -k deploy/k8s` deja el cluster como estaba. Los datos de Postgres quedan | < 5 min |

### 3.6 Dónde mirar errores y logs
- **Logs:** `slog` JSON a stdout. Con `kubectl -n api-gateway logs deploy/api-gateway -f`, o en el backend de logs. Hay una línea `request` por request (`request_id`, `status`, `latency_ms`, `service`, `upstream`, `trace_id`); los errores del upstream van como `upstream error` (ERROR) y los eventos de health, breaker y administración también. Para buscar una request, usar el `X-Request-Id` que recibe el cliente.
- **Métricas y alertas:** `/metrics` en el 9090, con token. Hay 10 alertas en `deploy/prometheus/alerts.yml` y 3 de operación en §4.1.
- **Trazas:** OTLP/HTTP a `OTEL_EXPORTER_OTLP_ENDPOINT`, con un span por intento al upstream. El `trace_id` está en el log.
- **Salud:** `/healthz` (proceso vivo, sin consultar dependencias) y `/readyz`. `/readyz` da 503 `routes not loaded`, `database unavailable` (la base tarda 1 s o más) o `shutting down`, y sigue en 200 con Redis caído (CA-32.1 a 32.4).
- **Auditoría:** `GET :9090/gateway/audit`, para ver quién cambió qué en la administración.

## 4. Operación
| Tema | Cómo está resuelto |
|---|---|
| Respaldos | Postgres administrado con backup diario y PITR de 7 días (arquitectura §15). **Restauración: sin probar todavía**; es el paso 3 del checklist, antes de producción. Redis no se respalda: su contenido es efímero (RN-05) |
| Cuentas y accesos | Todavía no hay cuentas de producción. Proveedor de Kubernetes, registro de imágenes, Postgres, Redis y dominio, a nombre del dueño (usuario) y con doble factor. Acceso al cluster solo para quien opera. Los tokens de rol, solo en el Secret, sin personas en `actor` (RN-08) |
| Costos | USD 80–120/mes estimado: 2 nodos chicos, Postgres y Redis administrados y LB (arquitectura §15). Se confirma al elegir el proveedor. **Alerta de costo: configurarla en el panel del proveedor** al crear la cuenta (por ejemplo al 80 % de USD 120) |
| Incidentes | Ver §4.2 |
| Seguridad (revisión final) | Sin secretos en el repo ni en el historial; el auditor de seguridad revisó el código el 2026-10-21 sobre `5214e03`, y los archivos de esta entrega (`deploy/k8s/`, `CHANGELOG.md`, README) no llevan valores. `govulncheck ./...`: sin vulnerabilidades. Sin modo debug: no hay `pprof` ni nivel DEBUG; los logs son INFO o más. Administración fuera del Ingress, pods sin root, raíz de solo lectura y sin capacidades |
| Imagen | `scratch` de 18,5 MB, sin root, `govulncheck` limpio con go1.27.3. Dependabot (`.github/dependabot.yml`) y el `govulncheck` del CI avisan de vulnerabilidades nuevas; ante un aviso, subir Go o la dependencia y publicar un patch |
| **`TRUSTED_PROXIES`** | Con el CIDR del Ingress o del LB que está delante (S-06, C-13). Sin eso, el rate limit por IP cuenta a todos los clientes como uno solo y los upstreams ven a todos con la IP del Ingress. Se confirma con la prueba de `X-Real-IP` de §3.4 |
| **Proxy de salida** | Sin `HTTP_PROXY`/`HTTPS_PROXY` en el pod del gateway, o con los upstreams en `NO_PROXY` (H-159): a través de un proxy, el CONNECT y el handshake TLS no respetan `timeout_ms` |
| **Plazo vencido sostenido** | Alerta `GatewayDeadlineSustained` (§4.1): más del 5 % de las requests de un servicio vence `REQUEST_DEADLINE_MS` durante 10 min. Esas requests no cuentan para el breaker (C-12), así que un upstream que falla siempre después del plazo no lo abre (H-172); lo saca el health poller. En las rutas HTTP, `timeout_ms` menor que `REQUEST_DEADLINE_MS` |
| **Descriptores y goroutines** | Alertas `GatewayFileDescriptorsHigh` (> 80 % de `process_max_fds` durante 5 min) y `GatewayGoroutinesHigh` (> 20 000 durante 10 min) (§4.1). WebSocket no tiene tope de conexiones ni timeout de inactividad, y no hay techo de dials por host (H-156, H-157, H-164) |
| **WebSocket** | Las rutas WebSocket con `timeout_ms` corto (por ejemplo, 5000, el valor por defecto): un handshake abandonado retiene su socket hasta `timeout_ms`, y se admite hasta 300 000 (H-164) |
| **Retención** | Logs 30 días y trazas 7 días, en el backend de observabilidad (RNF-08, D-20). Ejemplos: Loki `limits_config.retention_period: 720h` (con el compactor y `retention_enabled: true`); Tempo `compactor.compaction.block_retention: 168h`; en un servicio administrado, la retención del dataset en 30 d y 7 d. La auditoría (`audit_log`) no se borra (RN-14; la retención configurable es T-95, v1.1) |
| **Administración (9090)** | Solo desde la red de administración y de monitoreo: `ClusterIP` + NetworkPolicy, nunca en el Ingress (H-135, RNF-07) |
| **Servicios detrás del gateway** | Con el override de método desactivado (S-39, H-89, riesgo aceptado). Hasta el `/cambio` de H-142, que no lean headers de reenvío fuera de CA-04.8, o un proxy que los descarte |
| **Datos de antes de C-08 y C-09** | Si la base viene de una versión de desarrollo: revisar a mano los pares HEAD/GET de distinta auth (H-94 a) y las duplicadas con `pinned_fields` antes de re-registrar (H-97). En una base nueva no aplica |

### 4.1 Alertas de operación (para el Prometheus de producción)
Además de las 10 de `deploy/prometheus/alerts.yml`. Validadas con `promtool check rules` y `promtool test rules` (`prom/prometheus:v3.15.0`). No están en el repo: sumarlas a `alerts.yml` cambia HU-30 y va por `/cambio` (v1.1).
```yaml
groups:
  - name: gateway-operacion
    rules:
      - alert: GatewayDeadlineSustained
        expr: |
          sum by (service) (rate(gateway_upstream_errors_total{reason="deadline"}[5m]))
            / sum by (service) (rate(gateway_requests_total[5m])) > 0.05
        for: 10m
        labels: { severity: warning }
        annotations:
          summary: "{{ $labels.service }}: más del 5 % de las requests vence el plazo (H-172)"
      - alert: GatewayFileDescriptorsHigh
        expr: process_open_fds{job="gateway"} / process_max_fds{job="gateway"} > 0.8
        for: 5m
        labels: { severity: critical }
        annotations:
          summary: "{{ $labels.instance }}: descriptores al {{ $value | humanizePercentage }} (H-156, H-157, H-164)"
      - alert: GatewayGoroutinesHigh
        expr: go_goroutines{job="gateway"} > 20000
        for: 10m
        labels: { severity: warning }
        annotations:
          summary: "{{ $labels.instance }}: {{ $value }} goroutines (H-156, H-157, H-164)"
```
Los umbrales (5 %, 80 % y 20 000) son supuestos: se ajustan después de una semana de tráfico real.

### 4.2 Incidentes
1. **Quién avisa:** Alertmanager, a la guardia (canal y persona que defina el dueño), con las alertas `critical`: `GatewayDown`, `GatewayNoActiveRoutes`, `CircuitBreakerOpenLong`, `CriticalUpstreamErrorRate`, `CriticalLatencyP99` y `GatewayFileDescriptorsHigh`. Las `warning`, al canal del equipo, sin despertar a nadie.
2. **Primero estabilizar:** si empezó después de un despliegue o un cambio de configuración, se vuelve atrás (§3.5) antes de investigar. Si es un upstream, el breaker lo corta solo; para sacarlo a mano, `POST :9090/gateway/services/<name>/deactivate`.
3. **Medir el impacto:** `gateway_requests_total` por `status` y `service`, y los logs por `request_id`.
4. **Comunicar:** al dueño y a los equipos de los servicios afectados. Qué pasa, desde cuándo y qué se hizo.
5. **Cerrar:** el arreglo entra con su test por `/arreglar`, y una revisión sin culpables queda en `docs/`.

## 5. Problemas conocidos
Todos se registraron con severidad y, por el criterio del usuario, van a la v1.1 (`docs/05-verificacion.md` §5). Los que más pesan en la operación:
- **Recursos:** WebSocket sin tope de conexiones ni timeout de inactividad (H-156, Medio). Sin techo de dials por host contra un upstream colgado (H-157, Medio, sin medir). Un handshake WebSocket abandonado retiene el socket hasta `timeout_ms` (H-164, Medio). Se mitigan con las alertas de §4.1 y `timeout_ms` corto.
- **Breaker:** un upstream que falla siempre justo después del plazo no lo abre (H-172, Bajo). Un 5xx que llega al vencer el plazo da 502 o 504 según cuál gana (H-171, Bajo).
- **Tests de B-52:** detectan el arreglo por probabilidad y el de reintento no prueba C-12 (H-168, Medio). La espera nueva tiene supuestos sin comprobar (H-169, Bajo).
- **Headers de reenvío:** los que están fuera de la lista de CA-04.8 pasan hasta el `/cambio` de H-142 (Medio).
- **Override de método en el body:** no se inspecciona; riesgo aceptado (S-39, H-89).
- **Clientes de salida:** el health poller, discovery y JWKS usan `DefaultTransport` (H-158, Bajo). El pool hereda `ProxyFromEnvironment` (H-159, Bajo; mitigado en §4).
- **Arquitectura §15** pide h2c hacia el pod. El servidor público de la v1.0 no habla h2c: llega con gRPC (T-57, T-58). El Service y el Ingress van en HTTP/1.1.
- **Sandbox:** `make build` necesita la CA del proxy en la nube (H-47). En local y en el CI funciona.
- **Ponytail:** `/ponytail:ponytail-review` y `/ponytail:ponytail-debt` no están disponibles en la nube. Quedan para correrlos en local sobre `35f8a1b..main`.

## 6. Atajos pendientes
`/ponytail:ponytail-debt` no está disponible en la nube; la lista sale de buscar `ponytail:` en el código (sin `docs/`), cruzada con las notas de las tareas.

| Archivo | Atajo (`ponytail:`) | Cuándo revisarlo |
|---|---|---|
| `internal/catalog/routes.go:104` | Los `auth_type` válidos repiten los que registra `app` en `auth.Registry` (`catalog` no puede importar `auth`) | Al sumar un proveedor de auth nuevo (HU-10) |
| `internal/obs/otlp.go:23` | El exportador OTLP no reintenta ni comprime: un lote que falla se pierde | Si el colector pierde trazas o el tráfico de trazas pesa |
| `internal/app/shutdown.go:48` | El apagado hace polling de las conexiones hijacked, en vez de esperar una notificación | Si el apagado con mucho WebSocket tarda (junto con H-156) |
| `internal/resilience/budget.go:61` | El presupuesto de reintentos usa ventanas de 1 s, así que la de 10 s avanza de a segundos | Si hace falta un presupuesto más fino bajo ráfagas |

## 7. Próximos pasos
| Prioridad | Idea | Origen |
|---|---|---|
| Alta | Mergear PR #20, tag `v1.0.0`, checklist de §3.2 y primer despliegue | Entrega |
| Alta | Probar la restauración de Postgres antes de producción | Operación (§4) |
| Alta | `/cambio` (v1.1) para WebSocket: timeout de inactividad, tope de conexiones y del dial abandonado (H-156, H-164) | Hallazgo |
| Media | Prueba de carga contra un upstream mudo y, si hace falta, `MaxConnsPerHost` (H-157) | Hallazgo |
| Media | Sumar las 3 alertas de §4.1 a `alerts.yml` con sus tests (`/cambio` de HU-30) | Entrega |
| Media | `/cambio` de CA-04.8 (H-142) | Hallazgo |
| Media | Tests deterministas de B-52 con reloj falso (H-168, H-169) y el resto de Medios y Bajos de la v1.1 | Hallazgo |
| Media | Rechazar o avisar `timeout_ms` ≥ `REQUEST_DEADLINE_MS` en HTTP (H-172), por `/cambio` | Hallazgo |
| Baja | Corrección de detalle en la spec: la excepción del plazo vencido en CA-13.7 y CA-29.4 (H-170) | Hallazgo |
| Baja | T-92 (tasa mínima de body para los probes) y T-95 (retención de `audit_log`, bloqueada hasta `/cambio` de RN-14) | v1.1 |
| Baja | Deseables HU-34 a HU-41 (T-49 a T-58), con h2c y gRPC | Fuera de alcance |
| Baja | T-59 a T-63 (revisión de seguridad, rendimiento, trazabilidad, simplificación, documentación) y T-80 | Pulido |
| Baja | `/ponytail:ponytail-review` y `/ponytail:ponytail-debt` en local | Atajo |

## 8. Lecciones aprendidas
- **Qué funcionó del proceso:**
  - La verificación independiente con evidencia. Cada vuelta encontró algo real que los tests no veían (H-141, H-153, H-161), y siempre con una reproducción en el compose antes de arreglarlo.
  - El test rojo primero con el transport real contra sockets reales (regla de B-40). Atrapó carreras que los fakes ocultaban.
  - Las mutaciones con `go test -overlay` para medir si un test prueba algo. Varias veces "el test pasa" no alcanzaba (H-155, H-162).
  - El criterio explícito del usuario para cerrar la versión (sin ❌ ni Altos; el resto a la v1.1). Cortó una cola de hallazgos menores que no terminaba.
- **Qué mejorar la próxima vez:**
  - Los timeouts de red de `net/http` (dial, TLS, `WithoutCancel`, proxy) costaron 7 correcciones encadenadas (B-40, B-41, B-43, B-47, B-49, B-51 y B-52). Conviene, antes de implementar, una tabla de cada timer, quién lo arma, quién lo cancela y qué pasa cuando dos vencen juntos.
  - Un supuesto de una tarea (el `min` de B-51) trajo un Alto. Un supuesto que cambia lo decidido por el usuario se pregunta, no se anota.
  - 26 verificaciones son muchas. Una `/verificar` más chica después de cada fase, con prueba manual, hubiera encontrado antes los problemas de concurrencia.
  - Los tests de carreras de tiempo real detectan por probabilidad. Mejor un unitario determinista con reloj inyectable, más el de tiempo real como guarda.
- **Para una skill propia:** "timeouts y cancelación en clientes HTTP de Go". Una checklist de los timers de `net/http.Transport`, el `WithoutCancel` del dial, el proxy, quién gana cuando vencen juntos, y la prueba estándar con un listener mudo y descriptores. Se repetiría en cualquier proyecto con proxy o clientes salientes (skill `crear-skill`).
