# Changelog

Formato: [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/). Versiones: [SemVer](https://semver.org/lang/es/).

## [Sin publicar]

### Seguridad
- go1.27.5 por GO-2026-6859 (`net/http`: un servidor HTTP/1 puede caerse por una carrera de `MaxBytesReader` con los headers, corregido en go1.27.4) y GO-2026-7052 (`net/http/internal/http2`, corregido en go1.27.5) (B-53).

## [1.0.0] — 2026-10-21

Primera versión. Cubre HU-01 a HU-33 de `docs/02-spec.md` (v2.3). Verificación: `docs/05-verificacion.md` (APTO).

### Agregado
- **Enrutamiento:**
  - por prefijo más largo y patrón más específico, con `{…}` por segmento (HU-01);
  - canary por peso (HU-02);
  - balanceo round-robin entre instancias sanas, con expulsión pasiva (HU-03);
  - strip del prefijo y headers de reenvío (HU-04);
  - proxy de WebSocket (HU-05).
- **Borde:**
  - CORS centralizado (HU-06);
  - límite de body (HU-07);
  - JWT con HS256 o JWKS RS256/ES256 (HU-08);
  - API keys con scopes (HU-09);
  - auth por ruta con proveedores extensibles (HU-10);
  - filtros de headers y anti-suplantación (HU-11).
- **Resiliencia:**
  - rate limit distribuido con ventana deslizante en Redis (HU-12);
  - `timeout_ms`, reintentos con presupuesto y `REQUEST_DEADLINE_MS` (HU-13);
  - circuit breaker por servicio, con tabla de estados (HU-14);
  - health poller (HU-15).
- **Administración (puerto 9090):**
  - `register` con auto-descubrimiento desde OpenAPI y `x-gateway-*` (HU-16, HU-17);
  - rutas a mano (HU-18);
  - cambios en caliente (HU-19);
  - baja y desactivación de servicios (HU-20);
  - API keys con rotación sin corte (HU-21, HU-22);
  - auditoría de toda escritura (HU-23);
  - roles `admin`, `readonly` y `register` (HU-24).
- **Operación:**
  - tabla de rutas en memoria, sincronizada por `LISTEN/NOTIFY` (HU-25);
  - arranque con migraciones y apagado ordenado (HU-26);
  - configuración validada al arrancar (HU-27);
  - logs JSON con request id (HU-28);
  - métricas Prometheus y 10 alertas (HU-29, HU-30);
  - trazas OTLP/HTTP (HU-31);
  - `/healthz` y `/readyz` (HU-32);
  - imagen `scratch` de menos de 20 MB y compose local (HU-33).
- Manifiestos de Kubernetes de ejemplo en `deploy/k8s/` (sin aplicar; ver `docs/06-entrega.md`).

### Cambió (durante el desarrollo, antes de la primera versión)
- C-01: tope de 1 MB para guardar el body de los reintentos.
- C-02: endurecimiento de JWT.
- C-03 y C-07: 400 ante paths ambiguos (`;`, `\`, `%5C`, `%00`).
- C-04, C-05, C-08 y C-09: 409 ante rutas que pueden coincidir con el mismo path con distinta auth (`HEAD` cuenta como `GET`), y 400 ante override de método.
- C-06: límites del token `register`.
- C-10 y C-12: tabla de estados del breaker; solo cuenta como falla lo atribuible al upstream.
- C-11: 400 ante `X-Original-URL` y `X-Rewrite-URL`.
- C-13: headers de reenvío y de IP del cliente según `TRUSTED_PROXIES`.

Detalle de cada cambio en `docs/cambios.md`.

### Corregido
- B-01 a B-52, encontrados en las 26 verificaciones (detalle en `docs/04-tareas.md`, "Correcciones"). Los últimos:
  - B-49 y B-51: el dial y el handshake TLS de un intento abandonado ya no quedan vivos; terminan juntos en el límite del intento;
  - B-50: go1.27.3 por GO-2026-6809;
  - B-52: con el plazo vencido, la respuesta es 504 y no cuenta como falla del breaker.

### Seguridad
- `govulncheck ./...` sin vulnerabilidades (go1.27.3).
- Sin secretos en el repositorio ni en su historial.
- Imagen sin root (65532).
- Administración solo en `127.0.0.1` (compose) o `ClusterIP` con NetworkPolicy (Kubernetes).
