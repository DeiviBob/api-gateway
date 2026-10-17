# Registro de cambios

| ID | Fecha | Pedido | Decisión | Impacto | Documentos |
|---|---|---|---|---|---|
| C-01 | 2026-10-17 | Tope de body para reintentos según D-23 | El body se guarda para reintentar solo si no hay body o `Content-Length` ≤ 1 MB (1 048 576 bytes). Si es mayor o de tamaño desconocido (chunked), hay un solo intento y, si falla, 502 (504 si se agotó el plazo). | Cambian CA-13.1, CA-13.3, CA-13.4 y RN-10; se agregan CA-13.9, CA-13.10 y S-31. No cambian datos, API ni dependencias. Como todavía no hay tareas, se incluye al generarlas. | `02-spec.md` 1.1, `03-arquitectura.md` 1.1 |
