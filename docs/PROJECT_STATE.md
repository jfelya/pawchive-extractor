# Estado del proyecto — Pawchive Extractor

Última actualización: 2026-12-02

Documento de contexto autoritativo. Para detalles de diseño, ver
`docs/superpowers/specs/2026-11-24-pawchive-extractor-design.md`; para la paleta,
`docs/design/color-system.md`; para la organización de archivos descargados,
`C:\Users\Fely\Documents\Pawchive\ARCHIVE_ORGANIZATION_GUIDE.md`.

## Qué es

Aplicación de escritorio para Windows que archiva posts de creadores de
pawchive.pw (Patreon, Fanbox y otros servicios de la API), descargando la mejor
resolución disponible, organizando por creador/post y convirtiendo a WebP.

- Stack: **Wails v2** (Go + WebView2), frontend HTML/CSS/JS sin framework.
- El sitio **nunca se renderiza**: solo HTTP + JSON, sin ejecutar su JavaScript.
- Binario único de ~13 MB en la raíz del proyecto (`PawchiveExtractor.exe`).

## Compilar y ejecutar

```powershell
.\build.ps1      # compila y copia el exe a la raíz
```

- Go 1.23+ y Wails v2 en el PATH.
- `wails build` deja además `build\bin\PawchiveExtractor.exe`.
- No requiere instalador ni runtime adicional (WebView2 viene con Windows 11).

## Arquitectura

```
main.go / app.go        arranque Wails y adaptador fino sobre core
frontend/               index.html, style.css, app.js (sin build step)
internal/core/          motor sin interfaz: config, índice, descargas, parseo
internal/queue/         cola persistente (posts y lotes de creador)
internal/bot/           cliente Telegram, router y worker de la cola
internal/pawchive/      cliente API, modelos, rate limiter con reintentos
internal/resolve/       candidatos por archivo (HD → firmada → preview)
internal/download/      descarga atómica, UA propio, validación por bytes
internal/imageproc/     Lanczos + cwebp embebido (SHA fijado)
internal/naming/        nombres Windows y romanización kana
internal/store/         índice JSON por post, migración de claves
internal/winproc/       procesos hijos sin ventana de consola
cmd/probe/              diagnóstico de un post por consola
cmd/bot/                PawchiveBot.exe (Telegram)
docs/                   diseño, paleta, estado
```

Flujo: UI o Telegram → `internal/core` → índice (¿ya descargado?) → API →
resolver → descarga → imageproc → disco → índice. La UI recibe el progreso por
eventos Wails; el bot, por un callback que edita un mensaje.

## Red

- Una conexión de API, 1 req/s (burst 2), retiros 1→2→4→8 s con jitter y
  respeto a `Retry-After` ante 429/5xx.
- El servidor de archivos `n*.pawchive.pw` responde **403 sin `User-Agent`** y
  también con UA de navegador sin cabeceras de navegador. El downloader envía
  `pawchive-extractor/0.2` (verificado 200).
- Allowlist de hosts: solo `pawchive.pw` y subdominios.

## Resolución de archivos

1. Archivo completo: `server + "/data" + path` (+ `?f=nombre`).
2. URL firmada temporal (`temp_url`) si existe.
3. Preview: `img.pawchive.pw/thumbnail/data + path` (lado mayor ≤ 800 px).

Cada resultado reporta su origen (`full`, `signed`, `preview`) y la UI lo muestra.

## Imagen

- Filtro base (equivalente a XnConvert): lado mayor 1920, Lanczos, `cwebp`
  `-q 85 -m 6 -f 20 -sharpness 0 -sharp_yuv -metadata none`.
- Previews: calidad 99; si el WebP supera el peso del original se baja la
  calidad por pasos (96/93/90); siempre se entrega WebP.
- Upscale opcional de previews (Lanczos + afilado a 1280) con tope de peso ~2×
  el original.
- Tras una conversión verificada se elimina el original (configurable con
  "Conservar originales", apagado por defecto).
- `cwebp.exe` 1.5.0 va embebido y se verifica por SHA-256 al extraerlo.

## Índice de descargas

`%APPDATA%\PawchiveExtractor\index.json`:

- Clave `servicio|postID|rutaOrigen`; el ID del post evita colisiones cuando un
  mismo archivo aparece en varios posts.
- Campos: `dest`, `sha256`, `bytes`, `name`, `orig_path`, `source`, `kind`,
  `title`, `downloaded_at`. `bytes` es el tamaño final en disco (WebP incluido).
- `hashes`: `sha256 → clave`.
- Por defecto `isDownloaded` exige registro **y** archivo en disco; si falta, se
  reintenta. La opción **Recordar descargas sin el archivo** (Ajustes, activada
  por defecto) hace que baste el registro: mover o borrar las carpetas no
  provoca re-descargas.
- **Gestión del índice**: en Ajustes se lista por artista (registros, tamaño,
  cuántos sin archivo) con opción de borrar un artista o todo el índice. Al
  descargar algo ya registrado, la app pregunta si quieres bajarlo de nuevo.
- **App y bot a la vez**: cada escritura toma un mutex con nombre de Windows y
  relee el archivo antes de guardar; antes de cada post el motor relee el
  índice. Así ninguno pierde los registros del otro ni vuelve a bajar lo mismo.
  El rate limit es por proceso (2 req/s como máximo con ambos abiertos).
- `VerifyIndex` al arrancar reubica archivos movidos por nombre.
- Migración automática de claves antiguas `servicio|ruta` al cargar.
- Antes de reorganizar archivos: copiar a `.bak`, actualizar `dest`/`sha`/`bytes`
  y reparar por hash los que queden sin archivo.

## Interfaz

- Ventana maximizada con controles nativos. Tema oscuro por defecto y claro;
  ES/EN.
- **Inicio**: búsqueda, pills de recientes y fijos (lewdua, EggCandy,
  Alextheantear).
- **Creadores**: directorio del sitio; al abrir un creador muestra sus posts con
  paginación `‹ 1 2 3 … N ›` (50 por página, total leído del sitio).
- **Descargas**: tarjetas por post con progreso, resultado por archivo, enlaces
  externos y "Abrir carpeta".
- Modal de post: visor ajustado a la ventana, archivos con casillas y enlaces.
- Selección: "Seleccionar todo" solo lo visible; el botón de descarga alterna
  entre *Descargar todo* y *Descargar seleccionados*; con búsqueda activa
  descarga todos los resultados de todas las páginas.

## Seguridad

- Sin render del sitio; solo parseo de texto/JSON.
- CSP: `script-src 'self'`; imágenes solo de `pawchive.pw`, `img.pawchive.pw` y
  `data:`.
- Allowlist de hosts y validación de `service`/`user`.
- Validación por magic bytes; HTML se rechaza con cualquier extensión.
- No se ejecuta nada descargado; `cwebp` es el único binario externo y va
  embebido con hash fijado.
- Enlaces externos se abren en el navegador del sistema.

## Bot de Telegram

`PawchiveBot.exe` (`cmd/bot`) es un segundo frontend sobre `internal/core`.

- Long polling (`getUpdates`), sin puertos ni webhooks. Cola persistente en
  `%APPDATA%\PawchiveExtractor\queue.json`, un worker.
- Token cifrado con DPAPI en `bot.json`; allowlist de chat/usuario; sin shell,
  sin rutas y sin borrados.
- Enlaces de post se encolan al momento; los de creador piden confirmación y se
  expanden en posts (máx. 2.000). Resumen al cerrar cada lote + `/detalle`.
- Comandos: `/estado`, `/cola`, `/pausa`, `/reanudar`, `/cancelar <id>`,
  `/detalle`, `/silenciar`, `/ayuda`.
- Un fallo de post no detiene el lote: se reintenta una vez a los 30 s y, si
  vuelve a fallar, se anota.
- Navegador visual: `/ver <creador>` pagina 8 posts con botones (carga perezosa),
  abre el post con su preview, permite marcar archivos (`☐/☑`) en páginas de 8,
  descargar solo esos o todo, y `/buscar` dentro del creador o en todo el sitio.
- `/artista <nombre>` (o el nombre a secas) usa el mismo catálogo cacheado que
  la app (~100.000 artistas) con coincidencia exacta, prefijo, contenido y
  erratas. El catálogo se refresca cada 7 días.
- La app de escritorio usa ese mismo catálogo para su búsqueda de creadores.
- La bandeja muestra el error si el bot no puede arrancar (token revocado, red).
- Se lanza sin ventana con `PawchiveBot.exe` (bandeja con menú para abrir la app,
  la carpeta y los logs) o con `-background`; la consola se cierra al arrancar y
  el acceso directo de inicio apunta al mismo ejecutable.
- La cola se escribe antes de empezar cada job: matar el proceso no pierde
  trabajo; al arrancar, lo `running` vuelve a `queued` y los archivos ya
  registrados se omiten.
- Guía: `docs/TELEGRAM-BOT.md`.

## Limitaciones conocidas

- La API no expone el total de resultados de una búsqueda; el paginador muestra
  "Página X" en modo búsqueda.
- El progreso es por archivo, no agregado por post.
- El historial de descargas no persiste entre sesiones (solo el índice).
- El bot necesita el PC encendido y despierto; no hay VPS ni webhooks.
- `waifu2x` y kemono quedaron documentados como módulos futuros, no integrados.

## Trabajo de organización de archivos (fuera de la app)

- **AlexTheAnteater / 10 Meters Tall**: 269 páginas → 14 volúmenes de 20 páginas
  + Extras; páginas 129-131 reemplazadas por PNG del ZIP y convertidas a WebP
  1408×1920; 547 registros del índice reapuntados. El usuario comprimió luego
  cada volumen en un ZIP: el índice apunta a esos ZIP.
- **Lewdua / Natasha**: 167 posts → 70 historias + Extras (Making Of, Polls,
  Illustrations, Videos); 1166 imágenes de historia, duplicados eliminados; 1348
  registros reapuntados. Igual que Alex, hoy comprimido por historia en ZIP y el
  índice apunta a cada ZIP.
- **EggCandy**: 21 posts con ZIP → solo carpeta inglesa extraída y convertida
  (165 WebP, lado mayor 1920), imágenes sueltas y portadas eliminadas, ZIP
  originales conservados en `_zips_original`; **393 registros reapuntados a los
  32 ZIP por post** (0 con `dest` inexistente). Se limpió `sha256` de esos
  registros para que un duplicado futuro no copie el ZIP como si fuera una
  imagen.

### Archivos comprimidos como destino

Si el usuario comprime las carpetas finales, el índice se puede actualizar
apuntando `dest` al `.zip` correspondiente. La app no lee dentro del ZIP, pero
`isDownloaded` sigue siendo verdadero y no vuelve a descargar. Es la solución
usada para `10 Meters Tall`, `Natasha - lewdua` y `EggCandy`.

**Importante al repuntar a ZIP:** borrar `sha256` de esos registros y reconstruir
el mapa `hashes`. Si se deja el hash original, un archivo futuro con el mismo
hash haría que la app copie el ZIP entero como si fuera esa imagen. Se limpiaron
1.895 registros con `dest` ZIP en los tres archivos.

Quedan 11 registros fuera de EggCandy apuntando a carpetas movidas fuera de
`Pawchive` (FasstArt: Gardevoir ×2; 玲瓏: un post). No se repuntaron porque el
destino nuevo no está en el árbol; no afectan a EggCandy.

Guía reutilizable: `C:\Users\Fely\Documents\Pawchive\ARCHIVE_ORGANIZATION_GUIDE.md`.

## Documentos

| Archivo | Contenido |
|---|---|
| `README.md` | Uso, características y estado resumido |
| `docs/PROJECT_STATE.md` | Este documento: contexto y estado autoritativo |
| `docs/TELEGRAM-BOT.md` | Bot de Telegram: instalación, comandos, cola y seguridad |
| `docs/superpowers/specs/2026-11-24-pawchive-extractor-design.md` | Diseño original + actualizaciones |
| `docs/design/color-system.md` | Paleta reutilizable |
| `C:\Users\Fely\Documents\Pawchive\ARCHIVE_ORGANIZATION_GUIDE.md` | Organización de archivos descargados |

## Pruebas

`go test ./...` cubre cliente API, resolver, descarga (UA, fallback, magic
bytes), naming/romanización, store (claves por post, migración, dos escritores
concurrentes), imageproc (encoder embebido, resize, upscale, tope de tamaño),
creators (búsqueda exacta, prefijo, erratas, ruido multibyte), core (ParseInput,
parseo de creadores, encodeBest, descarga completa con fetcher falso, búsqueda
sobre el catálogo) y bot (cliente Telegram, router de comandos, allowlist,
confirmación de creador, pausa/cancelación, paginación de archivos, reintentos).
