# Reorganización de archivos descargados (Pawchive Extractor)

Guía reutilizable para ordenar colecciones descargadas por creador. Se aplicó con
éxito a dos archivos con estructuras distintas:

- **AlexTheAnteater / 10 Meters Tall**: un manga con páginas numeradas, compilados
  y extras → 14 volúmenes de 20 páginas.
- **Lewdua / Natasha**: historias episódicas con partes y spin-offs → 70 carpetas
  de historia + Extras.

## 0. Reglas de seguridad

1. **No tocar el código de la app.** Solo archivos y `index.json`.
2. **Backup del índice** antes de empezar: copiar
   `%APPDATA%\PawchiveExtractor\index.json` a `index.json.bak-<tarea>`.
3. **Construir copiando, no moviendo.** No borrar originales hasta verificar.
4. Guardar un **manifiesto** `src → dst` de cada archivo copiado (JSON en %TEMP%).
   Es la base para actualizar el índice y para auditar.
5. Verificar antes de borrar:
   - todo archivo origen aparece en el manifiesto;
   - todo destino existe;
   - las secuencias están completas y numeradas;
   - no hay carpetas vacías.

## 1. Inventario y clasificación

- Los nombres de carpeta de la app tienen el formato
  `AAAA-MM-DD - Título [postID]`.
- Extraer fecha, título e ID con regex. Ordenar por fecha y luego por ID.
- Clasificar cada post:
  - **Historia**: tiene imágenes de una escena/secuencia.
  - **Extra**: "Making Of", "Timelapse", "WIP", "Poll", "Summary", "Notice",
    "Translations", "Sneakies", "Status update", "Videos".
- Contar archivos por post. Los posts con 0 archivos (encuestas, avisos) se
  omiten.

## 2. Agrupar historias

Normalizar el título para obtener la clave de grupo:

- Quitar prefijos entre corchetes/paréntesis: `[HD Files]`, `[NSFW]`, `[🔞]`,
  `[Lore]`, `[Timelapse]`, `(HD Files)`, etc.
- Normalizar guiones (`– — -`) y espacios.
- Quitar marcadores de parte al final:
  `part N`, `pt N`, `pt. N`, `parts N & M`, `N/M`, `(part N)`, `page N`,
  `comic page N`, `final page`, `conclusion`.
- **No quitar** sufijos de personajes ("- Natasha and Alison"): suelen ser parte
  del nombre de la historia.
- **No usar regex que recorte años**: `^\d+\s*-\s*` borra "2018-" de nombres con
  fecha. Usar `^\d{1,3}\s+-\s+` (solo el índice "01 - ").
- Los títulos genéricos repetidos en años distintos ("Natasha" 2018 y 2022) se
  separan con el año.

Además de la normalización, mantener una **lista curada de fusiones** para casos
que el texto no resuelve:

```python
GROUPS = [
  ("Alice in the Showers", ["alice in the shower"]),          # singular/plural
  ("Karen, Natasha and Miss Rosewood", ["karen, natasha and miss rosewood",
                                        "http lewdua.com 2018 09 10 karen",
                                        "final page (9th) of the comic"]),
  ("Getting Romantic", ["getting romantic"]),                  # + "- David and Natasha"
  ("In the Bathroom", ["in the bathroom - natasha, david, alison",
                       "david in the bathroom with natasha"]),
  ("Natasha vs Alison", ["natasha vs alison", "and the winner is"]),
]
```

Revisar siempre la lista de grupos resultante: los títulos genéricos o los
"FINAL PAGE" sin el nombre de la historia necesitan asignación manual.

## 3. Orden cronológico

- Partes de una historia: por **fecha del post**.
- Empates (HD y versión normal publicadas el mismo día): por ID de post.
- Dentro de cada post: orden natural de los nombres (`01 - ...`, `02 - ...`).

## 4. Duplicados

Reglas que funcionaron:

- **Dentro de un mismo post**: solo eliminar duplicados **exactos** (mismo
  SHA-256). Nunca deduplicar por similitud: las variantes "(hairy)" / normal son
  imágenes distintas que deben conservarse.
- **Entre posts del mismo grupo**: deduplicar por SHA-256 y por hash perceptual
  (dHash 8×8, distancia ≤ 5). Conservar la versión de **mayor área**
  (`ancho × alto`). Esto elimina pares HD/normal y recaps entre partes.
- Comparar solo contra imágenes aceptadas del grupo.
- No deduplicar entre historias distintas.
- Tras construir, hacer una pasada final de duplicados exactos en todo el árbol
  (algunos extras repiten archivos) y reparar el índice por hash.

Rendimiento observado: Lewdua 1427 imágenes → 1166 en historias (18 % duplicado);
10MT 268 páginas con 100 candidatas repetidas y solo 6 variantes reales.

## 5. Numeración

- Renumerar **después** de deduplicar: `001.webp`, `002.webp`, …
- Mantener la extensión original (`.webp`, `.jpg`, `.png`).
- Verificar que la secuencia sea `1..N` sin huecos.
- Páginas dobles (10MT): un archivo `075-076 - ...` cubre dos números; la
  comprobación de cobertura debe aceptar rangos.

## 6. Extras

Categorías usadas (ajustar al contenido):

- `Extras/Making Of/<post>`: making-of, timelapse, WIP con proceso.
- `Extras/Polls & Announcements/<post>`: encuestas, resúmenes, avisos,
  traducciones, sneakies.
- `Extras/Illustrations/<post>`: posts de una sola imagen o ilustraciones
  sueltas.
- `Extras/Videos/<post>`: mp4 y otros no-imagen que acompañaban a un post.
- `Extras/Other/<serie>`: spin-offs y series cortas. Agrupar sus páginas y
  numerarlas igual que una historia (ej. Growing Competition 1–33).

## 7. Actualizar el índice

El índice (`index.json`) tiene registros con
`key = servicio|postID|ruta_origen`, `dest`, `sha256`, `bytes`, etc.

1. Cargar el manifiesto `src → dst`.
2. Para cada registro del creador: si `dest` está en el manifiesto, actualizar
   `dest` al nuevo destino y recalcular `sha256`/`bytes`.
3. Si un duplicado apunta a un archivo eliminado, reapuntarlo al archivo
   conservado (el manifiesto ya mapea duplicados → conservado).
4. Tras la limpieza final, reparar registros cuyo `dest` ya no exista buscando
   por `sha256` en el árbol.
5. Eliminar registros de archivos que ya no existen y no tienen reemplazo.
6. Reconstruir el mapa `hashes` y guardar.
7. **No tocar registros de otros creadores.**
8. Verificar: 0 registros del creador con `dest` inexistente.

### Destino ZIP

Si `dest` apunta a un `.zip`:

- **Borrar `sha256`** del registro (no es el hash de la imagen) y reconstruir
  `hashes`. Si se deja, un duplicado futuro hará que la app copie el ZIP entero
  como si fuera un archivo.
- `bytes` puede quedar como referencia; la app no lee dentro del ZIP.
- Verificar que el ZIP existe y que el registro ya no aparece en `hashes`.

## 8. Documentación del resultado

Dejar en la carpeta final un `_report.txt` con: número de historias, imágenes,
extras, duplicados eliminados, calidad aplicada y fecha.

## 9. Diferencias por tipo de archivo

| Tipo | Estructura |
|---|---|
| Manga con páginas numeradas (10MT) | `Volume NN - Pages X-Y/` con páginas numeradas; extras aparte |
| Historias episódicas (Lewdua) | `<Historia>/001.webp…` fusionando partes |
| Ilustraciones sueltas | `Extras/Illustrations/<post>` |
| Colección mixta | Historias + Extras, con lista curada de fusiones |

## 10. Caso: ZIP con varios idiomas (EggCandy)

Los ZIP de Fanbox suelen traer una carpeta por idioma:

```
Root/En/  Root/Jp/  Root/Kr/  Root/No Text/
Eng/  Jpn/  Kor/            (a veces sin carpeta raíz)
```

Procedimiento:

1. Detectar las carpetas de idioma con `/(en|eng|english)/` (case-insensitive).
2. Extraer **solo** esas imágenes, ordenadas por el número del nombre
   (`e1, e2, e10` → orden natural, no lexicográfico).
3. Ignorar las demás carpetas (Jp/Kr/No Text) y cualquier portada. La portada
   suele ser un archivo suelto del post (`01 - cover.webp`), no está dentro del
   ZIP.
4. Aplicar el filtro WebP de la app (1920, q85, m6, f20, sharp_yuv).
5. Numerar `001.webp…` y **borrar las imágenes sueltas** del post (incluida la
   portada): el ZIP ya contenía esas páginas en mejor calidad.
6. Mover los ZIP a una carpeta global `_zips_original/<post>/` para conservar
   los otros idiomas sin ensuciar el post. Se pueden borrar cuando el usuario
   confirme.
7. Posts sin ZIP: no tocar.

**Índice.** Los WebP extraídos no tienen `orig_path` de la API, así que no se
pueden indexar como un archivo normal. Para que la app los reconozca como
descargados:

- Conservar una copia de `index.json` **antes** de borrar las imágenes sueltas
  (`.bak-egg`).
- Agrupar los registros viejos por `post_id`; para cada post, asignar los WebP
  en orden a esos registros (varios registros pueden apuntar al mismo WebP) y
  recalcular `sha256`/`bytes`.
- `source` se puede marcar como `zip-en`.
- Resultado: todos los `orig_path` del post quedan con un `dest` existente y la
  app omite la re-descarga. La correspondencia es aproximada, no página a página.
- Si después el usuario comprime las carpetas finales, reapuntar `dest` al `.zip`
  correspondiente (mismo `sha256`/`bytes` por ZIP). La app no lee dentro, pero
  `isDownloaded` sigue siendo verdadero. Así se hizo con `10 Meters Tall` y
  `Natasha - lewdua`.

## 11. Trampas encontradas

- **PowerShell y `[` `]`**: `Get-ChildItem 'ruta [patreon]'` no encuentra nada;
  usar `-LiteralPath`. Python `os.listdir` no tiene ese problema.
- **Regex de índice**: `^\d+\s*-\s*` recorta años (`2018-`). Usar `^\d{1,3}\s+-\s+`.
- **ZIP adjuntos**: pueden contener las páginas en resolución mucho mayor
  (10MT: PNG 2200×3000). Extraerlas, aplicar el filtro WebP de la app
  (lado mayor 1920, q85, m6, f20, sharp_yuv) y descartar el ZIP.
- **Páginas dobles**: un solo archivo cubre dos números.
- **Posts vacíos**: encuestas/avisos sin imágenes; no crear carpeta.
- **Nombres con emoji/🔞**: conservar; Windows los acepta. Sanear solo
  `<>:"/\|?*`.
- **Carpeta renombrada por el usuario** durante la tarea: volver a leer el
  nombre real antes de actualizar rutas.
- **App abierta**: mantiene el índice en memoria; cerrarla antes de modificarlo
  o reiniciarla después.
