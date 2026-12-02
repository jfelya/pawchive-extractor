# Pawchive Extractor

Gestor de escritorio para archivar posts de creadores de [pawchive.pw](https://pawchive.pw).
Descarga la mejor resolución disponible, organiza por creador y post, evita
repetidos y puede convertir a WebP.

Hecho con Wails v2 (Go + WebView2). El sitio **nunca** se renderiza: todo se
obtiene por HTTP + JSON, sin ejecutar su JavaScript.

## Requisitos

- Windows 10/11 con WebView2 (incluido en Windows 11)
- Para compilar: Go 1.23+ y Wails v2 (`go install github.com/wailsapp/wails/v2/cmd/wails@latest`)

`cwebp.exe` va embebido en el binario; no hay que instalarlo.

## Compilar

```powershell
.\build.ps1
```

El script compila y deja `PawchiveExtractor.exe` en la **raíz del proyecto**
(también en `build\bin`) y `PawchiveBot.exe` en la raíz. Son portables: un
archivo cada uno, sin instalador.
El icono del bot va incrustado en `cmd/bot/rsrc_windows_amd64.syso`; si cambias
`build/windows/icon.ico`, regenéralo con
`rsrc -ico build/windows/icon.ico -o cmd/bot/rsrc_windows_amd64.syso`.
`cwebp.exe` va embebido con SHA-256 fijado y se extrae a la caché del usuario
en el primer uso.

## Ejecutar

Abre el `.exe` y pega una URL de creador o de post en la barra superior:

- `https://pawchive.pw/patreon/user/79018763`
- `https://pawchive.pw/fanbox/user/59261102`
- `https://pawchive.pw/patreon/user/5043939/post/144325006`
- `patreon/79018763`

## Bot de Telegram (opcional)

Encola descargas desde el móvil con el mismo motor, índice y carpeta que la app.

```powershell
.\PawchiveBot.exe -setup   # pide el token de @BotFather y da un código
.\PawchiveBot.exe          # bandeja, sin consola persistente
```

Envía un enlace de post (se encola al momento) o de creador (descargar todo o
ver posts). `/artistas` muestra el top 10 real de pawchive; `/artista <nombre>`
busca por nombre o parecido; `/ver <enlace>` navega con previews y casillas
(paginadas de 8 en 8) para elegir archivos; `/buscar <texto>` busca posts.
Además: `/estado`, `/cola`, `/pausa`, `/reanudar`, `/cancelar <id>`, `/detalle`.
El bot arranca solo al iniciar sesión (acceso directo `Pawchive Bot` en
`shell:startup` → `PawchiveBot.exe`).
El PC debe estar encendido: las descargas corren aquí. Guía completa:
[docs/TELEGRAM-BOT.md](docs/TELEGRAM-BOT.md).

## Qué hace hoy

- Lista posts de cualquier creador y servicio soportado por la API.
- Busca dentro del creador (título y contenido).
- Abre un post y muestra sus archivos y sus enlaces externos, clasificados
  como directos o manuales (Mega, Drive, Mediafire).
- Descarga con resolución en cascada: HD → URL firmada → preview 800 px.
  El servidor de archivos exige un `User-Agent`; el downloader envía uno propio
  (sin él responde 403 y el archivo HD se perdía).
- Avisa en la tarjeta y en el modal cuando un post solo tiene preview; se
  descarga directo, sin diálogo de confirmación.
- Descarga con 2 hilos por defecto y progreso por archivo en vivo.
- Selección de posts: "Seleccionar todo" afecta solo a la página o resultados
  visibles; el botón de descarga cambia entre **Descargar todo** (archivo
  completo del creador) y **Descargar seleccionados (N)**.
- Con una búsqueda activa, el botón descarga **todos los resultados** de todas
  las páginas, no solo la visible.
- Descarga por archivo dentro de un post: casillas + "Descargar seleccionados".
- Reutiliza contenido idéntico entre posts: el token de 64 hex de la ruta es el
  SHA-256 real del archivo (verificado), así que no se vuelve a bajar.
- Todos los archivos de imagen se convierten a WebP (HD y previews), con calidad
  99 para previews y 85 para originales; si el WebP de un preview supera el
  tamaño del original se baja la calidad por pasos, pero siempre se entrega WebP.
- Tras una conversión verificada, el original se elimina: la carpeta queda solo
  con los WebP. Se puede reactivar con "Conservar originales".
- El procesado y la descarga no abren ventanas de consola.
- Pestaña **Creadores** con el directorio general del sitio y búsqueda por
  nombre o parecido sobre el catálogo completo (compartido con el bot).
- Si el upscale está activo, los previews además se amplían con Lanczos y el
  WebP resultante se limita a ~2× el peso del preview original.
- El visor ajusta la imagen a la ventana, sin scroll y manteniendo proporción.
- La sección Descargas muestra los enlaces externos de cada post y los abre.
- Organiza en `Destino\Creador [servicio]\AAAA-MM-DD - Título [id]\01 - archivo.ext`.
- Registra lo descargado en `%APPDATA%\PawchiveExtractor\index.json`.
- Al arrancar revisa el índice y reubica archivos movidos por nombre.
- Botón para abrir la carpeta de cada descarga desde la vista Descargas.
- Inicio con pills de creadores recientes y fijos (lewdua, EggCandy, Alextheantear).
- Escribe `_links.txt` con los enlaces externos encontrados en el post.
- Tema oscuro/claro, ES/EN, ventana maximizada con controles nativos.
- WebP embebido (libwebp 1.5.0) con parámetros equivalentes a XnConvert
  (calidad, método, filtro, sharp YUV, lado mayor 1920, conservar originales)
  y upscale Lanczos opcional.

## Paginación y búsqueda

**Paginación.** Cada página trae 50 posts usando el mismo parámetro del sitio
(`/api/v1/<servicio>/user/<id>?o=<offset>`). El total se lee una vez de la
página del creador ("of 1140") y se guarda en memoria. La barra inferior muestra
`‹ 1 2 3 … 18 ›` con la página actual resaltada y el total; cada clic pide solo
ese bloque de 50. No se carga la colección completa de golpe.

**Búsqueda.** El cuadro "Buscar dentro del creador" consulta el archivo completo
del creador mediante `?q=`, no solo la página visible, y pagina los resultados
de 50 en 50. Campos buscados: **título del post y texto del contenido**. No se
busca en nombres de archivo, etiquetas ni URLs de enlaces.

Los resultados se verifican en el cliente: solo se muestran posts cuyo título o
contenido contienen el término, y cuando el match está en el cuerpo se muestra
un fragmento del texto para que se vea por qué coincide.

## Índice de descargas

`%APPDATA%\PawchiveExtractor\index.json` es un JSON con:

- `files`: clave `servicio|postID|rutaOrigen`. Incluye el ID del post porque el
  mismo archivo puede aparecer en varios posts.
- Campos por registro: `dest`, `sha256`, `bytes`, `name`, `orig_path`, `source`,
  `kind`, `title`, `downloaded_at`.
- `hashes`: `sha256 → clave`, para reutilizar contenido idéntico.

Comportamiento:

- Un archivo cuenta como descargado solo si el registro existe **y** el archivo
  sigue en disco (salvo con "Recordar descargas sin el archivo", explicado
  abajo). Si borras la carpeta, se vuelve a descargar.
- Al arrancar se revisa el índice y se intenta reubicar archivos movidos por
  nombre.
- Antes de reorganizar archivos a mano, copia el índice (`.bak`) y actualiza
  `dest`/`sha256`/`bytes`; si algo queda apuntando a un archivo eliminado, se
  puede reparar por hash.
- Si las carpetas se comprimen en ZIP, los registros pueden apuntar al propio
  `.zip`: la app no lee dentro, pero sigue considerando el contenido descargado.
  Al repuntar hay que borrar el `sha256` de esos registros (si no, un duplicado
  futuro copiaría el ZIP como si fuera la imagen).
- **Recordar descargas sin el archivo** (Ajustes, activado por defecto): un
  registro cuenta como descargado aunque el archivo se haya movido o borrado.
- **Gestión del índice** (Ajustes): lista agrupada por artista con número de
  registros y tamaño; permite borrar los registros de un artista o todo el
  índice. Los archivos en disco no se tocan.
- Si al descargar un post la app detecta archivos que ya tenía registrados,
  pregunta si quieres volver a descargarlos; si aceptas, los baja de nuevo.

## Seguridad

- El HTML del sitio nunca se renderiza: solo se parsea texto y JSON.
- CSP estricta en la interfaz: `script-src 'self'`, sin scripts remotos; imágenes
  limitadas a `pawchive.pw` y `img.pawchive.pw`.
- Allowlist de hosts: el downloader solo acepta URLs de `pawchive.pw` y sus
  subdominios; un `server` manipulado en la API se descarta.
- Validación por magic bytes: se rechaza HTML disfrazado de imagen o archivo.
- No se ejecuta nada descargado. El único binario externo es `cwebp`, embebido
  con SHA-256 fijado.
- `service`/`user` se validan antes de construir rutas.
- Los enlaces externos se abren en el navegador del sistema, nunca en la app.

## Documentación

- [Estado del proyecto](docs/PROJECT_STATE.md) — arquitectura, índice y decisiones.
- [Bot de Telegram](docs/TELEGRAM-BOT.md) — instalación, comandos y cola.
- [Diseño original](docs/superpowers/specs/2026-11-24-pawchive-extractor-design.md) y actualizaciones.
- [Sistema de color](docs/design/color-system.md) — paleta reutilizable.
- [Organización de archivos](docs/archive-organization.md) — guía para ordenar colecciones descargadas.
- [Índice de documentos](docs/README.md).

## Estructura

```
main.go / app.go      arranque Wails y API expuesta a la interfaz
frontend/             HTML + CSS + JS sin framework
internal/core/        motor sin interfaz: config, índice, descargas
internal/queue/       cola persistente del bot
internal/bot/         Telegram, router de comandos y worker
internal/pawchive/    cliente HTTP, modelos, rate limiter
internal/resolve/     orden de candidatos por archivo
internal/download/    descarga atómica, validación por bytes
internal/imageproc/   Lanczos + cwebp
internal/naming/      nombres seguros y romanización de kana
internal/store/       índice JSON con escritura entre procesos
cmd/probe/            diagnóstico de un post por consola
cmd/bot/              PawchiveBot.exe (Telegram)
docs/                 diseño, estado y guía del bot
```

## Estado

Verificado en uso real:

- API pública, paginación con total, búsqueda por título/contenido y selección.
- HD real: PNG de 4.6 MB; el servidor exige `User-Agent` propio.
- Conversión WebP con `cwebp` embebido (preview 99 / original 85), borrado del
  original tras verificar y tope de peso en upscale.
- Índice con clave por post; migración automática de claves antiguas.
- Visor ajustado a la ventana para verticales y panorámicas.
- Arranque maximizado, tema oscuro/claro, ES/EN, sin ventanas de consola.

Pendiente:

- Progreso agregado por post (hoy es por archivo).
- Historial visual de descargas entre sesiones.
- `waifu2x` / kemono como módulos aparte (documentados en el diseño).
- Firma de código del ejecutable.
