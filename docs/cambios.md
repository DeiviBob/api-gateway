# Registro de cambios

| ID | Fecha | Pedido | Decisión | Impacto | Documentos |
|---|---|---|---|---|---|
| C-01 | 2026-10-17 | Tope de body para reintentos según D-23 | El body se guarda para reintentar solo si no hay body o `Content-Length` ≤ 1 MB (1 048 576 bytes). Si es mayor o de tamaño desconocido (chunked), hay un solo intento y, si falla, 502 (504 si se agotó el plazo). | Cambian CA-13.1, CA-13.3, CA-13.4 y RN-10; se agregan CA-13.9, CA-13.10 y S-31. No cambian datos, API ni dependencias. Como todavía no hay tareas, se incluye al generarlas. | `02-spec.md` 1.1, `03-arquitectura.md` 1.1 |
| C-02 | 2026-10-17 | JWT más seguro antes de HU-08 (H-09, H-12) | `JWT_JWKS_URL` solo `https://`, sin excepción para loopback; con JWKS, `JWT_ISSUER` y `JWT_AUDIENCE` son obligatorios al arrancar y se exigen en cada token. Con HMAC siguen opcionales. Fuera del cambio: OTLP por http y H-15. | Se agregan CA-27.8 y CA-27.9; cambian CA-08.5, CA-08.6 y RNF-07. Nueva T-64 (S, Fase 0); se ajustan T-27 y T-28. Sin cambios de datos, API ni dependencias. Riesgo: en desarrollo, un IdP local necesita TLS. | `02-spec.md` 1.2, `03-arquitectura.md` 1.2, `04-tareas.md` 1.1 |
