# Pawchive Extractor — Diseño

Fecha: 2026-11-24
Estado: aprobado para implementación

## 1. Intención

Herramienta de escritorio para Windows que archiva posts de creadores alojados en
pawchive.pw (Patreon, Fanbox y otros servicios), descargando la mejor resolución
disponible de cada archivo, organizándolos en disco y convirtiéndolos a WebP de
forma opcional.

El objetivo no es "un script que baja imágenes", sino un gestor de archivo
personal: buscar, elegir, descargar, recordar lo ya bajado y no repetir trabajo.

## 2. Por qué

- El sitio es cómodo para navegar, pero malo para archivar: paginación de 50,
  sin descarga masiva, sin control de resolución ni de nombres.
- Algunos creadores tienen HD y otros solo previews. La app debe distinguirlo
  sola y avisar, no asumir.
- El sitio inyecta scripts publicitarios maliciosos (malvertising). La app debe
  obtener los datos **sin ejecutar el sitio**.

## 3. Objetivos

1. Multi-creador y multi-servicio (patreon, fanbox y los que exponga la API).
2. Resolver la mejor calidad por archivo: HD → URL firmada temporal → preview 800 px.
3. Avisar cuando solo hay preview y preguntar antes de descargar.
4. Descargar archivos directos y videos; detectar enlaces externos (Mega, Drive,
   Mediafire) y avisar sin intentar resolverlos.
5. Buscar dentro de un creador (título y contenido) y descargar la selección.
6. Organizar por creador y post, con numeración consecutiva.
7. Registro local que reconozca lo ya descargado aunque los archivos se muevan.
8. Conversión WebP opcional con parámetros equivalentes a XnConvert.
9. Upscale Lanczos opcional para previews (mejora percibida, no real).
10. Interfaz de escritorio pulida, oscura por defecto, ES/EN.

## 4. No objetivos

- Reproducir o renderizar el sitio web.
- Gestionar suscripciones, cuentas o pagos.
- Procesar video (solo descargarlo tal cual).
- Distribuir el contenido descargado.

## 5. Anti-objetivos

- Un navegador embebido que ejecute JavaScript del sitio.
- Descargar previews silenciosamente creyendo que es HD.
- Bloquear el sitio con ráfagas de peticiones (429).
- Duplicar archivos que ya existen en otro post.

## 6. Restricciones técnicas verificadas

| Hecho | Evidencia |
|---|---|
| API pública sin login | `/api/v1/{service}/user/{id}?o=N` y `/post/{id}` responden 200 |
| Búsqueda por creador | `?q=Natasha` devuelve posts por título y contenido |
| Búsqueda global | `/api/v1/posts?q=...` responde 200 |
| Catálogo de creadores | `/api/v1/creators` ≈ 16 MB, ignora `q`, lento |
| Archivo completo | `server + "/data" + path` → 200 (Alex: PNG 4.6 MB) |
| Archivo ausente | mismo patrón → 404 (lewdua: solo previews) |
| URL firmada | `temp_url` con `?e=` y `?s=`, caduca |
| Preview | `img.pawchive.pw/thumbnail/data` + path → 200, lado mayor ≤ 800 px |
| Duplicados | 20 rutas compartidas en lewdua, 59 en Alex |
| Rate limit | ráfagas producen HTTP 429 |
| Anuncios | scripts a excavatenearbywand.com, phonydepth.com, cabniphikd.in |

## 7. Enfoques considerados

| Enfoque | Resultado |
|---|---|
| **Wails v2 (Go + UI web)** | **Elegido.** Binario ~12 MB, Go ya instalado, WebView2 presente, UI en CSS |
| Tauri 2 | Descartado por el usuario |
| Python + PySide6 | Descartado: empaquetado 80–120 MB y UI más costosa |
| .NET / Avalonia | Descartado: XAML encarece temas y transiciones |
| App web local | Descartado: no es una app de escritorio |

## 8. Arquitectura

```
main.go / app.go          Wails: ventana, bindings, eventos de progreso
frontend/                 HTML + CSS + JS sin framework (mismo diseño que la maqueta)
internal/pawchive/        cliente HTTP, modelos, endpoints, rate limiter
internal/resolve/         elección de la mejor URL por archivo
internal/download/        cola, workers, reanudación, dedupe
internal/imageproc/       cwebp, Lanczos, upscale, metadatos
internal/store/           SQLite (modernc, sin CGO): posts, archivos, descargas
internal/naming/          sanea nombres y romaniza kana
docs/                     diseño, paleta, módulos futuros
```

Flujo: UI → `app.go` → store (¿ya descargado?) → cliente API → resolver →
descarga → imageproc → disco → store.

## 9. Resolución de archivos

Orden por archivo:

1. `server + "/data" + path` (+ `?f=nombre`). Si responde 200, es el original.
2. `temp_url`, si existe. Es el original con firma temporal.
3. `img.pawchive.pw/thumbnail/data + path`. Preview ≤ 800 px.

Cada archivo guarda: resolución real, origen (`full`, `signed`, `preview`),
bytes y SHA-256. La UI muestra la etiqueta y, si es preview, pregunta.

Requisito del servidor: los hosts `n*` devuelven **403 si la petición no lleva
User-Agent** y también con UA de navegador sin cabeceras de navegador. El
downloader envía `pawchive-extractor/0.2`, que se verificó con respuesta 200.

## 10. Red y cortesía

- Una sola conexión de API; 1 petición/s por defecto, burst 2.
- Descargas de archivos: 2 simultáneas contra hosts de almacenamiento.
- 429/503: espera exponencial 1→2→4→8→16 s con jitter, máximo 6 intentos,
  respetando `Retry-After`.
- Caché: catálogo de creadores 24 h; listas de posts 10 min; detalles 1 h.
- Sin reintentos agresivos: si un post falla 3 veces, se marca y se sigue.

## 11. Modelo de datos (índice JSON)

Implementación actual: `internal/store`, un documento JSON con escritura atómica
(`index.json` en `%APPDATA%\PawchiveExtractor`). Es suficiente para decenas de
miles de registros, no requiere CGO y se puede inspeccionar a mano. La interfaz
pública es estrecha para poder migrar a SQLite sin tocar llamadores.

- `files["<service>|<path>"]` → `{post_id, user, title, name, source, kind, dest, sha256, bytes, downloaded_at}`
- `hashes[sha256]` → clave del archivo

Dedupe: primero por `(service, path)`. El token de 64 hex de la ruta es el
SHA-256 real del archivo (verificado contra un PNG de 4.6 MB), así que si ya
existe un registro con ese hash se enlaza o copia sin descargar de nuevo.
Al arrancar se revisa que cada `dest` exista y se reubica por nombre si el
usuario movió la carpeta.


Movimiento de archivos: cada descarga guarda `dest_path` y `sha256`; al abrir la
app se verifica en segundo plano y se corrige la ruta si el archivo se movió
(búsqueda por hash en la carpeta destino).

## 12. Estructura en disco

```
<Destino>/<Creador> [<servicio>]/<YYYY-MM-DD> - <Titulo> [<postId>]/
    01 - <nombre>.<ext>
    02 - <nombre>.<ext>
    _extras/<nombre>.<ext>        archivos no imagen
    _links.txt                    enlaces externos detectados
```

- Título saneado y romanizado cuando sea posible.
- Consecutivo de dos dígitos según orden del post.
- `_links.txt` solo si hay enlaces externos o no descargables.

## 13. Nombres y romanización

1. Normalizar Unicode (NFC).
2. Kana → romaji Hepburn mediante tabla (hiragana y katakana).
3. Quitar caracteres inválidos de Windows `<>:"/\|?*` y de control.
4. Colapsar espacios, recortar a 120 caracteres.
5. Si tras el paso 2 no queda ASCII, añadir ` [<postId>]` para garantizar
   un nombre único y legible.
6. Kanji sin lectura conocida se conserva: Windows 11 soporta Unicode; la
   romanización completa exigiría un diccionario (ver módulos futuros).

## 14. Imagen

- **WebP**: `cwebp.exe` oficial 1.5.0 **embebido en el ejecutable** (741 KB,
  SHA-256 `6fcb8098…67`), extraído a la caché del usuario en el primer uso.
  Parámetros: `-q 85 -m 6 -f 20 -sharpness 0 -sharp_yuv`.
- **Redimensionado**: lado mayor 1920 px, solo si excede, sin ampliar.
  Lanczos en Go (`github.com/disintegration/imaging`), luego se codifica.
- **Previews**: se convierten siempre a WebP con calidad 99 (configurable) y
  nunca se amplían si el upscale está apagado. Si el WebP resultante pesa más
  que el original, se descarta y se conserva el original.
- **Upscale**: opcional e independiente; cuando está activo, el preview se
  amplía con Lanczos a 1280 px y se afila suavemente.
- **Metadatos**: se eliminan por defecto.
- **Conservar originales**: opcional; por defecto se conserva.

## 15. Interfaz

- Wails v2, WebView2, frontend sin framework.
- Tema oscuro por defecto, tema claro alternativo, transición de 250 ms.
- ES por defecto, EN alternativo; textos en un diccionario plano.
- Pantallas: Creador (grid/lista, filtros, búsqueda local y remota), Detalle de
  post, Descargas, Ajustes, Historial.
- Estados de archivo visibles: HD, preview, enlace externo, duplicado.
- Cola con progreso por post y por archivo.

## 16. Seguridad

- Nunca se renderiza HTML del sitio; solo se parsea texto y JSON.
- CSP en la interfaz: `script-src 'self'`, imágenes solo de `pawchive.pw`,
  `img.pawchive.pw` y `data:`; sin objetos ni frames.
- Allowlist de hosts: `pawchive.pw` y subdominios. Las URLs de archivo que
  lleguen de otro host se descartan antes de descargar.
- Validación por magic bytes; HTML se rechaza para cualquier extensión.
- `service` e `user` se validan con regex/numérico antes de construir rutas.
- Sin ejecución de archivos descargados. `cwebp` va embebido con SHA-256 fijado.
- Sin telemetría.

## 17. Módulos futuros (documentados, no implementados)

- **Kemono** (`kemono.cr`) como fuente alternativa: hoy es una SPA con anti-bot;
  requeriría navegador o ingeniería inversa. Se deja como adaptador de fuente.
- **waifu2x / Real-ESRGAN** para upscale con IA: ~50 MB de modelo, 5–30 s por
  imagen en CPU, puede inventar detalle. Se documenta la integración.

## 18. Criterios de aceptación

1. Pegar una URL de creador carga su lista y permite buscar dentro.
2. Pegar una URL de post lo abre y permite descargarlo.
3. Un post con HD descarga el original; uno sin HD avisa y respeta la decisión.
4. La descarga masiva de una selección funciona y no repite archivos.
5. Los archivos quedan numerados y con nombres legibles.
6. Tras mover la carpeta, la app sigue reconociendo lo descargado.
7. WebP se aplica solo si está activo, con los parámetros configurados.
8. Ninguna función requiere ejecutar JavaScript del sitio.

## 19. Actualización 2026-11-25

Cambios aplicados después del diseño inicial:

- **Paginación real**: `?o=` de 50 en 50, total leído de la página del creador,
  controles `‹ 1 2 3 … N ›` y "Página X de Y".
- **Búsqueda**: `?q=` sobre todo el archivo, paginada; verificación en cliente
  por título/contenido y fragmento del match. Campos: título y contenido.
- **Selección**: "Seleccionar todo" solo lo visible; botón único que alterna
  *Descargar todo* / *Descargar seleccionados (N)*; con búsqueda activa descarga
  todos los resultados de todas las páginas.
- **HD**: el downloader envía `User-Agent` propio; sin él los hosts `n*`
  responden 403 y se perdía el original.
- **Previews**: se convierten siempre a WebP (99) con escalera de calidad si
  inflan el archivo; el upscale es independiente y está activo por defecto.
- **Índice**: clave `servicio|postID|ruta` para evitar colisiones entre posts;
  migración automática de claves antiguas; `isDownloaded` exige archivo en disco.
- **Visor**: la imagen se ajusta a la ventana (vertical y panorámica) sin scroll.
- **UI**: Inicio + Creadores (directorio) + Descargas + Ajustes; pills de
  recientes/fijos; aviso flotante al descargar; el modal se cierra al descargar.
- **Seguridad**: CSP, allowlist de hosts, validación de `service`/`user`, HTML
  rechazado para cualquier extensión.
- **Índice y organización**: ver `docs/PROJECT_STATE.md` y la guía de
  organización de archivos descargados.
