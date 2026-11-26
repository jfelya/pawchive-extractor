# Sistema de color — Pawchive Extractor

Paleta reutilizable para apps de escritorio con tema oscuro por defecto y tema
claro alternativo. Probada en la maqueta `docs/mockups/01-ui-concept.html`.

## Tokens

| Token | Oscuro | Claro | Uso |
|---|---|---|---|
| `bg` | `#0e1014` | `#f4f2ee` | Fondo de la ventana |
| `panel` | `#14171d` | `#ffffff` | Tarjetas, barra lateral, superficies elevadas |
| `panel-2` | `#191d25` | `#faf8f5` | Superficie secundaria, inputs, filas |
| `panel-3` | `#1f2430` | `#f1eee8` | Elemento activo, barra de selección |
| `line` | `#252a34` | `#e5e0d8` | Bordes y divisores |
| `txt` | `#e7eaf0` | `#1c1e24` | Texto principal |
| `muted` | `#939cad` | `#6b7280` | Texto secundario |
| `faint` | `#6b7486` | `#9aa1ad` | Metadatos, ayudas (nunca cuerpo) |
| `accent` | `#ff8a5b` | `#dd5f28` | Acción principal, foco, progreso |
| `accent-2` | `#ffb27a` | `#f08a52` | Fin del degradado del acento |
| `accent-soft` | `rgba(255,138,91,.13)` | `rgba(221,95,40,.11)` | Fondos de acento translúcidos |
| `ok` | `#4ade80` | `#15803d` | Éxito, HD disponible |
| `warn` | `#fbbf24` | `#b45309` | Solo preview, enlaces externos |
| `danger` | `#f87171` | `#b91c1c` | Error, borrado |

## Contraste (aproximado)

| Combinación | Ratio | Veredicto |
|---|---|---|
| `txt` sobre `bg` (oscuro) | ≈ 16:1 | AAA |
| `muted` sobre `panel` (oscuro) | ≈ 5.6:1 | AA |
| `accent` sobre `bg` (oscuro) | ≈ 7:1 | AA/AAA |
| `txt` sobre `panel` (claro) | ≈ 15:1 | AAA |
| `muted` sobre `panel` (claro) | ≈ 4.8:1 | AA |
| `accent` sobre `panel` (claro) | ≈ 4.2:1 | AA para 18 px+, evitar en texto pequeño |

Regla: `faint` solo para metadatos de 11–12 px que no son esenciales.

## Escala y forma

- Radios: `8` (chips), `10` (botones/inputs), `12` (filas), `14` (tarjetas), `16–18` (paneles/modales).
- Espaciado base: 4 px. Escala: 4, 8, 12, 16, 22, 24.
- Tipografía: `"Segoe UI Variable Text", "Segoe UI", system-ui, sans-serif`.
- Transiciones: 160–180 ms para interacción, 250–280 ms para tema.
- Sombra oscura: `0 14px 40px rgba(0,0,0,.42)`.
- Sombra clara: `0 14px 40px rgba(30,25,20,.10)`.

## Uso semántico

- **Acento**: una sola acción principal por pantalla. El degradado
  `accent → accent-2` se usa en botón primario, barra de progreso y marca.
- **`ok`**: "HD" y descarga completa.
- **`warn`**: "solo preview", enlace externo, decisión pendiente.
- **`danger`**: errores y acciones destructivas.
- Nunca usar color como único indicador: siempre acompañar con texto o icono.

## CSS (copiar y pegar)

```css
:root[data-theme="dark"]{
  --bg:#0e1014; --panel:#14171d; --panel-2:#191d25; --panel-3:#1f2430;
  --line:#252a34; --txt:#e7eaf0; --muted:#939cad; --faint:#6b7486;
  --accent:#ff8a5b; --accent-2:#ffb27a; --accent-soft:rgba(255,138,91,.13);
  --ok:#4ade80; --warn:#fbbf24; --danger:#f87171;
  --shadow:0 14px 40px rgba(0,0,0,.42);
}
:root[data-theme="light"]{
  --bg:#f4f2ee; --panel:#ffffff; --panel-2:#faf8f5; --panel-3:#f1eee8;
  --line:#e5e0d8; --txt:#1c1e24; --muted:#6b7280; --faint:#9aa1ad;
  --accent:#dd5f28; --accent-2:#f08a52; --accent-soft:rgba(221,95,40,.11);
  --ok:#15803d; --warn:#b45309; --danger:#b91c1c;
  --shadow:0 14px 40px rgba(30,25,20,.10);
}
```

## Go (Wails)

```go
package ui

type Theme struct {
    BG, Panel, Panel2, Panel3 string
    Line, Text, Muted, Faint  string
    Accent, Accent2, AccentSoft string
    OK, Warn, Danger          string
}

var Dark = Theme{
    BG: "#0e1014", Panel: "#14171d", Panel2: "#191d25", Panel3: "#1f2430",
    Line: "#252a34", Text: "#e7eaf0", Muted: "#939cad", Faint: "#6b7486",
    Accent: "#ff8a5b", Accent2: "#ffb27a", AccentSoft: "rgba(255,138,91,0.13)",
    OK: "#4ade80", Warn: "#fbbf24", Danger: "#f87171",
}

var Light = Theme{
    BG: "#f4f2ee", Panel: "#ffffff", Panel2: "#faf8f5", Panel3: "#f1eee8",
    Line: "#e5e0d8", Text: "#1c1e24", Muted: "#6b7280", Faint: "#9aa1ad",
    Accent: "#dd5f28", Accent2: "#f08a52", AccentSoft: "rgba(221,95,40,0.11)",
    OK: "#15803d", Warn: "#b45309", Danger: "#b91c1c",
}
```

## Otras plataformas

- **Qt**: `QPalette` con `Window=#0e1014`, `Base=#14171d`, `Text=#e7eaf0`,
  `Highlight=#ff8a5b`, `HighlightedText=#1a1206`.
- **Flutter**: `ColorScheme.dark(background:#0e1014, surface:#14171d,
  primary:#ff8a5b, onSurface:#e7eaf0)`.
- **WinUI**: recursos `SolidColorBrush` con los mismos hex y
  `SystemAccentColor=#ff8a5b`.
