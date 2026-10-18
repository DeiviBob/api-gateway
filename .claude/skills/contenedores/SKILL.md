---
name: contenedores
description: "Empaquetar la app con Docker: imágenes chicas y reproducibles, sin secretos, sin root, docker compose para desarrollo y chequeo de salud. Usar al dockerizar o preparar el despliegue en contenedores (Docker, Dockerfile)."
---

# Contenedores

**Principio:** la imagen tiene que ser chica, reproducible y no conocer ningún secreto.

## Cómo

1. **Imagen base oficial con versión fija,** nunca `latest`; usá las variantes livianas cuando sirvan.
2. **Construcción en etapas:** se compila en una y a la imagen final se copia solo el resultado.
3. **Ordená el Dockerfile para aprovechar la caché:** primero las dependencias (con el lockfile) y después el código.
4. **`.dockerignore`** con `node_modules`, `.git`, `.env`, compilados y logs.
5. **Nada de secretos en la imagen** ni en los argumentos de construcción: se pasan como variables de entorno al ejecutar (skill `configuracion`).
6. **Correr con un usuario sin privilegios,** no como root.
7. **Un proceso por contenedor,** logs por la salida estándar, y un `HEALTHCHECK` o el chequeo de salud de la plataforma (skill `observabilidad`).
8. **`docker compose` para desarrollar:** levanta la app con sus servicios (base de datos, cola), con volúmenes para los datos.
9. **Escaneá la imagen** en busca de vulnerabilidades, por ejemplo con Trivy o Docker Scout.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Uso la imagen latest." | Hoy anda; mañana cambia sola y no sabés por qué se rompió. |
| "Copio todo con COPY . ." | Copiás el `.env`, el `.git` y cientos de megas de más. |
| "Corre como root, total es un contenedor." | Si alguien entra, entra con todos los permisos. |

## Listo cuando

- [ ] La imagen se construye igual cada vez y no tiene secretos.
- [ ] Corre sin root y con chequeo de salud.
- [ ] `docker compose up` levanta todo lo necesario para desarrollar.
