---
name: archivos
description: "Subida y almacenamiento de archivos: límites de tipo y tamaño, almacenamiento de objetos, URLs firmadas, imágenes optimizadas y acceso con permisos. Usar al permitir subir fotos, documentos o adjuntos (uploads, S3, storage)."
---

# Subida y manejo de archivos

**Principio:** un archivo subido es una entrada más: se valida, se guarda fuera del código y se sirve con permisos.

## Cómo

1. **Límites:** tipos permitidos (comprobando el contenido, no solo la extensión), tamaño máximo y cantidad.
2. **Almacenamiento de objetos** (S3 o compatible, Cloudflare R2, el storage de Supabase o de Firebase), no el disco del servidor ni la base de datos.
3. **Nombres generados por el sistema;** el nombre original se guarda aparte, como dato.
4. **Subida directa** al almacenamiento con una URL firmada para los archivos grandes, así no pasan por tu servidor.
5. **Acceso:** los archivos privados se sirven con URLs firmadas que vencen; son públicos solo si la spec lo dice.
6. **Imágenes:** redimensionalas y comprimilas (WebP o AVIF), quitales los metadatos (por ejemplo, la ubicación GPS) y generá las miniaturas en segundo plano.
7. **Borrado:** cuando se borra el registro, se borra el archivo o se programa su limpieza.
8. **Archivos de desconocidos:** si cualquiera puede subirlos, considerá analizarlos con un antivirus.

## Excusas que no valen

| Excusa | Respuesta |
|---|---|
| "Los guardo en una carpeta del servidor." | Se pierden en cada despliegue y no escalan. |
| "Valido la extensión y listo." | Se cambia en un segundo; mirá el contenido. |
| "Los dejo públicos, total nadie tiene el enlace." | Los enlaces se comparten y terminan indexados. |

## Listo cuando

- [ ] El tipo, el tamaño y la cantidad están limitados.
- [ ] Los archivos viven en almacenamiento de objetos con nombres generados.
- [ ] Los privados se sirven con URLs firmadas que vencen.
