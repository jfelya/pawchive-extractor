# Bot de Telegram — Pawchive Extractor

El bot es un segundo frontend sobre el mismo motor (`internal/core`): encola
descargas desde el móvil, usa el mismo índice, la misma carpeta y las mismas
reglas que la app de escritorio.

## Qué puede hacer

- Enviar un enlace de **post** → se encola al momento.
- Enviar un enlace de **creador** → pide confirmación y encola todos sus posts.
- `/estado`, `/cola`, `/pausa`, `/reanudar`, `/cancelar <id>`, `/detalle`,
  `/silenciar 1h`.
- Un resumen al terminar cada lote: posts, archivos, nuevos, omitidos,
  duplicados, fallos y tamaño.

No puede borrar archivos, vaciar el índice, elegir rutas ni ejecutar comandos.

## Requisitos

- El PC encendido y despierto: las descargas corren aquí, no en Telegram.
- `PawchiveBot.exe` junto a `PawchiveExtractor.exe` (o en cualquier carpeta).
- Un bot creado en [@BotFather](https://t.me/BotFather) con su token.

## Instalación (una vez)

```powershell
.\PawchiveBot.exe -setup
```

Pide el token, lo verifica con `getMe`, lo guarda **cifrado con DPAPI** en
`%APPDATA%\PawchiveExtractor\bot.json` y muestra un código de emparejamiento.
Si el bot ya está corriendo, reinícialo después del setup para que use el token
nuevo.

```
Código de emparejamiento: 7KQ4M2
En Telegram, abre @tu_bot y envía:  /start 7KQ4M2
```

También vale un `/start` a secas mientras esté sin emparejar: el primer
`/start` reclama el bot para ese chat. Después, cualquier otro chat se ignora
(en silencio, con una línea en el log). El código sigue sirviendo para
emparejar sin escribir `/start`.

Alternativas:

```powershell
$env:PAWCHIVE_BOT_TOKEN = "123:ABC"   # solo para pruebas; no se guarda
.\PawchiveBot.exe -setup -token "123:ABC" -chat 123456789
```

## Uso diario

```powershell
.\PawchiveBot.exe        # bandeja, sin consola persistente
.\PawchiveBot.exe -setup # consola, solo para configurar
```

Es **un solo ejecutable**. En modo bandeja se relanza oculto y la consola se
cierra; `-console` lo deja en primer plano para depurar. Si el PC se apaga,
`/estado` lo dice y nada avanza.

Al iniciar sesión ya hay un acceso directo en `shell:startup`
(`Pawchive Bot.lnk` → `PawchiveBot.exe`, minimizado). Para quitarlo, borra ese
acceso directo. Si mueves la carpeta del proyecto, edita su ruta.

## Comandos

| Comando | Qué hace |
|---|---|
| `/ayuda` | Lista de comandos y qué enlaces acepta |
| `/artistas` | Top 10 de pawchive por popularidad (se actualiza) |
| `/artista <nombre>` | Busca artistas por nombre exacto o parecido |
| `/ver <enlace>` | Navegar un creador o abrir un post con preview |
| `/buscar <texto>` | Buscar dentro del creador abierto, o en todo el sitio |
| `/estado` | Post actual, archivo, %, cola, fallos y PC |
| `/cola` | Hasta 10 trabajos pendientes con su id |
| `/pausa` | Termina el post actual y no toma más |
| `/reanudar` | Vuelve a tomar trabajo |
| `/cancelar <id>` | Quita un trabajo **en cola**; no borra archivos |
| `/detalle` | Desglose por post del último lote |
| `/silenciar 30m\|1h\|2h` | Silencia progreso y resúmenes |

## Buscar artistas

- `/artista <nombre>` o **envía el nombre directamente** (sin enlace): busca en
  el catálogo completo del sitio y devuelve hasta 10 coincidencias. La app de
  escritorio usa el mismo catálogo para su buscador de creadores.
- Orden: exacto, empieza por, contiene, y luego parecido por distancia de
  edición (tolera erratas); la popularidad solo desempata.
- Cada resultado es un botón que abre sus posts con `/ver`.
- El catálogo (~100.000 artistas, 18 MB) se guarda en
  `creators-cache.json` y se refresca cada 7 días.

## Navegar desde el bot

- `/artistas` muestra el **top 10 de pawchive por popularidad** (el mismo orden
  que el sitio en `/artists?sort_by=favorited`), con `🔄 Actualizar`. Al elegir
  uno se abre su lista de posts.
- `/ver <creador>` muestra 8 posts por página con `◀ ▶`. Solo carga más posts
  cuando avanzas, así un creador con cientos de entradas no cuesta 10 peticiones
  de golpe.
- Al abrir un post se envía su **preview** (800 px) con la lista de archivos.
- Cada archivo es una casilla `☐/☑`, en páginas de 8: `◀ Archivos` / `Archivos ▶`
  para los posts con más archivos. `⬇️ Seleccionados (N)` encola solo esos.
- `⬇️ Todo` encola el post completo y `🖼 Previews` manda un álbum con hasta 8
  previews.
- `◀ Volver` cierra el post y deja la lista donde estaba.
- `/buscar <texto>` busca dentro del creador abierto; sin creador abierto busca
  en todo el sitio.

No hay visor con zoom como en la app: Telegram muestra las imágenes como fotos
o álbum, y el resto es texto y botones.

## Índice compartido con la app

App y bot pueden estar abiertos a la vez:

- Cada escritura del índice toma un mutex con nombre de Windows y **relee el
  archivo antes de escribir**, así ninguno pisa los registros del otro.
- Antes de cada post, el motor relee el índice, de modo que no vuelve a bajar
  lo que acaba de guardar el otro proceso.
- El límite de peticiones es por proceso: con ambos abiertos pueden coincidir
  2 req/s. Sigue siendo cortés, pero no es 1 req/s global.

## Archivos del bot

En `%APPDATA%\PawchiveExtractor\`:

| Archivo | Contenido |
|---|---|
| `bot.json` | Token cifrado (DPAPI), chat autorizado, límites |
| `queue.json` | Cola persistente; un job `running` vuelve a `queued` al arrancar |
| `bot-state.json` | Offset de `getUpdates` y último error |
| `creators-cache.json` | Catálogo de artistas (~18 MB), se refresca cada 7 días |
| `logs\bot-AAAAMMDD.log` | Una línea por evento, sin token ni chat id; rota a 2 MB, 7 días |

La cola se escribe **antes** de empezar cada trabajo, así que matar el proceso
no pierde nada: al volver, lo pendiente se reintenta y los archivos ya
registrados se omiten.

## Comportamiento de los lotes

- Un post suelto es un lote de 1.
- Un creador se expande en posts al empezar (máx. 2.000), conservando el orden
  de la API. Cada post se descarga con el motor normal (HD → firmada → preview,
  WebP, dedupe por hash).
- Un fallo de post no detiene el lote; se reintenta una vez a los 30 s y, si
  vuelve a fallar, se anota en el resumen.
- El resumen final llega al terminar el último post del lote; `/detalle` guarda
  el desglose.

## Seguridad

- Allowlist de chat y usuario; el resto se ignora en silencio y se registra.
  El emparejamiento inicial es el primer `/start` (o el código); hazlo justo
  después de crear el bot y comprueba `chatId` en `bot.json`.
- Sin shell, sin rutas arbitrarias, sin borrados. Solo `core.ParseInput` decide
  qué es un enlace.
- El token nunca se escribe en logs, respuestas ni en el repositorio; si se
  filtra, se revoca en BotFather y se repite `-setup`.
- Solo long polling: no abre puertos ni necesita certificados.

## Diagnóstico

```powershell
.\PawchiveBot.exe -dry-run "https://pawchive.pw/patreon/user/5043939"
.\PawchiveBot.exe -dry-run "/estado"
```

`-dry-run` ejecuta el router sin red ni descargas y muestra la respuesta y los
botones. Útil para comprobar qué entiende el bot antes de encolar algo.

Si no responde: revisa `logs\`, que el proceso siga vivo (`/estado`), que el
chat esté emparejado (`/id`) y que el token siga válido (`-setup`).

## Compilar

`.\build.ps1` genera `PawchiveExtractor.exe` y `PawchiveBot.exe` en la raíz.
El bot no usa Wails: es un binario de consola de ~9 MB.
