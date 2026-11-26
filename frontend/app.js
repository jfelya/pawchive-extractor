const App = () => window.go?.main?.App;
const THUMB = "https://img.pawchive.pw/thumbnail/data";

window.addEventListener("unhandledrejection", e => {
  try { toast("Error: " + (e.reason?.message || e.reason), "err"); } catch {}
});

const state = {
  service: "", user: "", creator: "", post: "",
  posts: [], page: 1, total: 0, totalPages: 0, query: "", loading: false, done: false,
  selected: new Set(), selectedPosts: new Map(), bulkCancel: false,
  config: null, lang: "es", theme: "dark",
  gallery: { files: [], i: 0 },
};

const I18N = {
  es: {
    "nav.home": "Inicio", "nav.creators": "Creadores", "nav.downloads": "Descargas", "nav.settings": "Ajustes",
    "dir.title": "Creadores del sitio", "dir.subtitle": "Los creadores que muestra pawchive. Usa la barra superior para buscar uno concreto.",
    "storage.indexed": "Archivos registrados",
    "top.placeholder": "Nombre, URL de creador o de post…",
    "home.title": "Encuentra un creador", "home.subtitle": "Escribe un nombre como Maplestar o pega un enlace de pawchive.pw.",
    "home.recent": "Recientes", "home.fixed": "Fijos", "home.noRecent": "Todavía no has abierto ningún creador.",
    "hero.loaded": "posts", "hero.refresh": "Actualizar", "hero.downloadSelected": "Descargar selección", "hero.downloadAll": "Descargar todo", "hero.downloadUnselected": "Descargar todo",
    "banner.previewTitle": "Solo preview",
    "banner.previewText": "Los archivos originales no están archivados para este creador. Lo máximo disponible es 800 px.",
    "search.creator": "Buscar dentro del creador…", "more.load": "Cargar más",
    "dl.title": "Descargas", "dl.active": "activas", "dl.done": "completadas", "dl.failed": "con error",
    "dl.clear": "Limpiar completadas", "dl.empty": "Todavía no hay descargas en esta sesión.",
    "set.title": "Ajustes", "set.subtitle": "Procesado de imagen y descargas",
    "set.folder": "Carpeta de descargas", "set.folderLabel": "Destino|Se crea una subcarpeta por creador y por post",
    "set.pick": "Elegir…",
    "set.webp": "Conversión a WebP", "set.quality": "Calidad|Equivalente a la barra de XnConvert",
    "set.maxside": "Lado mayor máximo|Solo reduce, nunca amplía", "set.method": "Método de compresión",
    "set.previewQuality": "Calidad de previews|99 % por defecto. Solo se aplica cuando la descarga es un preview.",
    "set.filter": "Fuerza del filtro", "set.sharp": "Nitidez del filtro",
    "set.sharpyuv": "Conversión RGB→YUV nítida", "set.keep": "Conservar originales",
    "set.upscale": "Mejorar previews (upscale)", "set.upscaleInfo": "Lanczos + nitidez suave|No añade detalle real; solo percepción.",
    "set.upscaleNote": "Alternativa documentada: waifu2x / Real-ESRGAN (módulo opcional).",
    "set.downloads": "Descargas", "set.remember": "Recordar descargas sin el archivo|No vuelve a descargar lo registrado aunque muevas o borres las carpetas.", "set.index": "Índice de descargas", "set.indexRefresh": "Actualizar", "set.indexClearAll": "Borrar todo", "set.indexNote": "Registros por artista. Borrar un artista hace que la app olvide esas descargas; los archivos no se tocan.", "idx.records": "registros", "idx.missing": "sin archivo", "idx.clear": "Borrar", "idx.confirmGroup": "¿Borrar los registros de este artista? Los archivos no se eliminan.", "idx.confirmAll": "¿Borrar TODO el índice? La app olvidará todas las descargas.", "set.net": "Red y cortesía", "set.rate": "Peticiones por segundo|Evita el bloqueo 429",
    "set.concurrency": "Descargas simultáneas", "set.save": "Guardar ajustes",
    "sel.all": "Seleccionar todo", "sel.unselect": "Deseleccionar todo", "sel.download": "Descargar seleccionados", "sel.downloadResults": "Descargar resultados", "post.download": "Descargar post", "post.downloadAll": "Post completo", "post.selectAll": "Seleccionar todo", "post.unselectAll": "Quitar selección", "post.downloadSel": "Descargar seleccionados",
    "notice.start": "Descargando: ", "notice.searching": "Buscando resultados…", "notice.noResults": "Sin resultados para descargar", "notice.done": "Completado: ", "notice.fail": "Error en: ",
  },
  en: {
    "nav.home": "Home", "nav.creators": "Creators", "nav.downloads": "Downloads", "nav.settings": "Settings",
    "dir.title": "Site creators", "dir.subtitle": "Creators featured by pawchive. Use the top bar to search for a specific one.",
    "storage.indexed": "Indexed files",
    "top.placeholder": "Name, creator URL or post URL…",
    "home.title": "Find a creator", "home.subtitle": "Type a name like Maplestar or paste a pawchive.pw link.",
    "home.recent": "Recent", "home.fixed": "Pinned", "home.noRecent": "You haven't opened any creator yet.",
    "hero.loaded": "posts", "hero.refresh": "Refresh", "hero.downloadSelected": "Download selection", "hero.downloadAll": "Download all", "hero.downloadUnselected": "Download all",
    "banner.previewTitle": "Preview only",
    "banner.previewText": "Original files are not archived for this creator. The best available is 800 px.",
    "search.creator": "Search inside creator…", "more.load": "Load more",
    "dl.title": "Downloads", "dl.active": "active", "dl.done": "completed", "dl.failed": "failed",
    "dl.clear": "Clear completed", "dl.empty": "No downloads in this session yet.",
    "set.title": "Settings", "set.subtitle": "Image processing and downloads",
    "set.folder": "Download folder", "set.folderLabel": "Destination|A subfolder per creator and post is created",
    "set.pick": "Browse…",
    "set.webp": "WebP conversion", "set.quality": "Quality|Equivalent to XnConvert slider",
    "set.maxside": "Max long side|Only shrinks, never enlarges", "set.method": "Compression method",
    "set.previewQuality": "Preview quality|99% by default. Applied only when the download is a preview.",
    "set.filter": "Filter strength", "set.sharp": "Filter sharpness",
    "set.sharpyuv": "Sharp RGB→YUV conversion", "set.keep": "Keep originals",
    "set.upscale": "Enhance previews (upscale)", "set.upscaleInfo": "Lanczos + light sharpen|No real detail added, only perceived.",
    "set.upscaleNote": "Documented alternative: waifu2x / Real-ESRGAN (optional module).",
    "set.downloads": "Downloads", "set.remember": "Remember downloads without the file|Never re-download what is already recorded, even if you move or delete the folders.", "set.index": "Download index", "set.indexRefresh": "Refresh", "set.indexClearAll": "Clear all", "set.indexNote": "Records per artist. Clearing an artist makes the app forget those downloads; files are not touched.", "idx.records": "records", "idx.missing": "missing", "idx.clear": "Clear", "idx.confirmGroup": "Clear the records of this artist? Files are not deleted.", "idx.confirmAll": "Clear the WHOLE index? The app will forget every download.", "set.net": "Network & courtesy", "set.rate": "Requests per second|Avoids 429 blocks",
    "set.concurrent": "Concurrent downloads", "set.save": "Save settings",
    "sel.all": "Select all", "sel.unselect": "Deselect all", "sel.download": "Download selected", "sel.downloadResults": "Download results", "post.download": "Download post", "post.downloadAll": "Full post", "post.selectAll": "Select all", "post.unselectAll": "Clear selection", "post.downloadSel": "Download selected",
    "notice.start": "Downloading: ", "notice.searching": "Collecting results…", "notice.noResults": "No results to download", "notice.done": "Completed: ", "notice.fail": "Failed: ",
  },
};

const t = key => (I18N[state.lang][key] || key).split("|")[0];
const tSub = key => (I18N[state.lang][key] || "").split("|")[1] || "";

function setText(el, text) {
  if (!el.children.length) { el.textContent = text; return; }
  if (el.firstChild && el.firstChild.nodeType === 3) el.firstChild.nodeValue = text;
  else el.insertBefore(document.createTextNode(text + " "), el.firstChild);
}

function applyI18n() {
  document.documentElement.lang = state.lang;
  document.querySelectorAll("[data-i18n]").forEach(el => {
    const v = t(el.dataset.i18n);
    if (v) setText(el, v);
  });
  document.querySelectorAll("[data-i18n-ph]").forEach(el => { el.placeholder = t(el.dataset.i18nPh); });
  document.querySelectorAll(".fl small").forEach(el => {
    const key = el.closest(".field")?.querySelector(".fl")?.dataset.i18n;
    const sub = key ? tSub(key) : "";
    if (sub) el.textContent = sub;
  });
}

const applyTheme = () => { document.documentElement.dataset.theme = state.theme; };
const thumbURL = f => (f?.path ? THUMB + f.path : "");
const fmtDate = s => (s ? s.slice(0, 10) : "");
const fmtNum = n => String(n ?? 0).replace(/\B(?=(\d{3})+(?!\d))/g, ".");
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function fmtBytes(n) {
  if (!n) return "0 B";
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + " KB";
  return (n / 1024 / 1024).toFixed(1) + " MB";
}

function toast(msg, type = "") {
  const el = document.createElement("div");
  el.className = "log-item";
  el.innerHTML = `<div class="lt">${esc(msg)}</div><div class="lr ${type}">${type === "err" ? "error" : ""}</div>`;
  document.getElementById("dlLog").prepend(el);
}

let noticeTimer = null;
function notify(text, kind = "", ms = 1800) {
  const el = document.getElementById("notice");
  document.getElementById("noticeText").textContent = text;
  el.className = "notice show " + kind;
  el.hidden = false;
  el.onclick = () => showView("downloads");
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    el.classList.remove("show");
    setTimeout(() => { el.hidden = true; }, 260);
  }, ms);
}

/* ---------------- navigation ---------------- */
function setActiveNav(view) {
  document.querySelectorAll(".nav-item[data-view]").forEach(b => b.classList.toggle("active", b.dataset.view === view));
}

function showView(view) {
  ["home", "creators", "downloads", "settings"].forEach(v => {
    document.getElementById("view-" + v).hidden = v !== view;
  });
  setActiveNav(view);
}

function showHome() {
  state.service = ""; state.user = ""; state.creator = ""; state.posts = [];
  state.selected.clear();
  state.selectedPosts.clear();
  document.getElementById("creatorInput").value = "";
  document.getElementById("clearInput").hidden = true;
  document.getElementById("homeStatus").hidden = true;
  document.getElementById("creatorResults").innerHTML = "";
  document.getElementById("creatorWrap").hidden = true;
  showView("home");
}

function showCreators() {
  if (state.user) {
    document.getElementById("directoryPane").hidden = true;
    document.getElementById("creatorWrap").hidden = false;
    showView("creators");
    return;
  }
  document.getElementById("directoryPane").hidden = false;
  document.getElementById("creatorWrap").hidden = true;
  showView("creators");
  loadDirectory();
}

document.querySelectorAll(".nav-item[data-view]").forEach(btn => {
  btn.addEventListener("click", () => {
    const v = btn.dataset.view;
    if (v === "home") { showHome(); return; }
    if (v === "creators") { showCreators(); return; }
    showView(v);
    if (v === "settings") loadIndexSummary();
  });
});

/* ---------------- creator pills ---------------- */
const BASE_CREATORS = [
  { service: "patreon", user: "5043939", name: "lewdua" },
  { service: "fanbox", user: "59261102", name: "EggCandy" },
  { service: "patreon", user: "79018763", name: "Alextheantear" },
];
const RECENT_KEY = "paw.recent";

function readRecent() {
  try {
    const v = JSON.parse(localStorage.getItem(RECENT_KEY) || "[]");
    return Array.isArray(v) ? v : [];
  } catch { return []; }
}

function isBase(c) {
  return BASE_CREATORS.some(b => b.service === c.service && b.user === c.user);
}

function recordVisit(service, user, name) {
  if (!service || !user) return;
  const all = readRecent();
  const prev = all.find(r => r.service === service && r.user === user);
  const rest = all.filter(r => !(r.service === service && r.user === user));
  rest.unshift({
    service, user,
    name: name || prev?.name || user,
    visits: (prev?.visits || 0) + 1,
    last: Date.now(),
  });
  localStorage.setItem(RECENT_KEY, JSON.stringify(rest.slice(0, 24)));
  renderPills();
}

function saveVisitName(service, user, name) {
  const all = readRecent();
  const i = all.findIndex(r => r.service === service && r.user === user);
  if (i < 0 || !name) return;
  all[i].name = name;
  localStorage.setItem(RECENT_KEY, JSON.stringify(all));
  renderPills();
}

function pillHTML(c, withVisits) {
  const icon = `https://pawchive.pw/icons/${c.service}/${c.user}`;
  const sub = withVisits && c.visits ? `<span class="pv">${c.visits} ${c.visits === 1 ? "visita" : "visitas"}</span>` : "";
  return `<button class="pill" data-s="${esc(c.service)}" data-u="${esc(c.user)}" data-n="${esc(c.name)}" title="${esc(c.service)}/${esc(c.user)}">
    <img src="${esc(icon)}" alt="">
    <span class="pc"><span class="pn">${esc(c.name)}</span>${sub}</span>
  </button>`;
}

function renderPills() {
  const recent = readRecent().filter(c => !isBase(c));
  const recentHost = document.getElementById("recentPills");
  const baseHost = document.getElementById("basePills");
  if (!recentHost || !baseHost) return;

  recentHost.innerHTML = recent.map(c => pillHTML(c, true)).join("");
  baseHost.innerHTML = BASE_CREATORS.map(c => pillHTML(c, false)).join("");
  document.getElementById("noRecent").hidden = recent.length > 0;

  document.querySelectorAll(".pill").forEach(el => {
    el.onclick = () => loadCreator(el.dataset.s, el.dataset.u, el.dataset.n);
  });
  document.querySelectorAll(".pill img").forEach(img => {
    img.onerror = () => { img.style.display = "none"; };
  });
}

/* ---------------- creator search ---------------- */
function renderCreatorCards(host, hits) {
  host.innerHTML = hits.map(h => `
      <div class="creator-card" data-s="${esc(h.service)}" data-u="${esc(h.user)}" data-n="${esc(h.name)}">
        <img loading="lazy" src="${esc(h.iconUrl)}" alt="">
        <div>
          <div class="cc-name">${esc(h.name || h.user)}</div>
          <div class="cc-sub">${esc(h.serviceLabel || h.service)} · ${esc(h.user)}</div>
        </div>
        <span class="cc-go">›</span>
      </div>`).join("");
  host.querySelectorAll(".creator-card").forEach(card => {
    card.onclick = () => loadCreator(card.dataset.s, card.dataset.u, card.dataset.n);
  });
  host.querySelectorAll(".creator-card img").forEach(img => {
    img.onerror = () => { img.style.visibility = "hidden"; };
  });
}

async function searchCreators(q) {
  const status = document.getElementById("homeStatus");
  const host = document.getElementById("creatorResults");
  host.innerHTML = "";
  status.hidden = false;
  status.textContent = state.lang === "es" ? `Buscando “${q}”…` : `Searching “${q}”…`;
  try {
    const hits = await App().SearchCreators(q);
    if (!hits || !hits.length) {
      status.textContent = state.lang === "es" ? "Sin resultados en el directorio del sitio." : "No results in the site directory.";
      return;
    }
    status.textContent = state.lang === "es" ? `${hits.length} creadores encontrados` : `${hits.length} creators found`;
    renderCreatorCards(host, hits);
  } catch (e) {
    status.textContent = "Error: " + e;
  }
}

let dirLoaded = false;

async function loadDirectory() {
  if (dirLoaded) return;
  const status = document.getElementById("dirStatus");
  status.hidden = false;
  status.textContent = state.lang === "es" ? "Cargando creadores…" : "Loading creators…";
  try {
    const hits = await App().ListCreators();
    renderCreatorCards(document.getElementById("dirGrid"), hits || []);
    status.textContent = state.lang === "es" ? `${(hits || []).length} creadores` : `${(hits || []).length} creators`;
    dirLoaded = true;
  } catch (e) {
    status.textContent = "Error: " + e;
  }
}

/* ---------------- creator ---------------- */
async function loadCreator(service, user, name, openPost) {
  state.service = service;
  state.user = user;
  state.creator = name || user;
  state.posts = [];
  state.page = 1;
  state.total = 0;
  state.totalPages = 0;
  state.query = "";
  state.done = false;
  state.selected.clear();
  state.selectedPosts.clear();

  document.getElementById("creatorService").textContent = service;
  document.getElementById("creatorId").textContent = user;
  document.getElementById("creatorName").textContent = state.creator;
  document.getElementById("avatar").textContent = state.creator.slice(0, 2);
  document.getElementById("resultCount").textContent = "";
  document.getElementById("loadedCount").textContent = "…";
  document.getElementById("pageInfo").textContent = "";
  document.getElementById("previewBanner").hidden = true;
  document.getElementById("postSearch").value = "";
  document.getElementById("directoryPane").hidden = true;
  document.getElementById("creatorWrap").hidden = false;
  showView("creators");
  document.getElementById("heroBanner").style.backgroundImage = "";
  document.getElementById("avatar").textContent = state.creator.slice(0, 2);
  recordVisit(service, user, name || "");

  App().CreatorTotal(service, user).then(n => {
    if (n > 0) {
      state.total = n;
      state.totalPages = Math.ceil(n / 50);
      document.getElementById("loadedCount").textContent = fmtNum(n);
      renderPaginator();
      updatePageInfo();
    }
  }).catch(() => {});

  App().CreatorProfile(service, user).then(p => {
    if (p.name) {
      state.creator = p.name;
      document.getElementById("creatorName").textContent = p.name;
      saveVisitName(service, user, p.name);
    }
    if (p.iconUrl) {
      document.getElementById("avatar").innerHTML = `<img src="${esc(p.iconUrl)}" alt="">`;
    }
    if (p.bannerUrl) {
      document.getElementById("heroBanner").style.backgroundImage =
        `linear-gradient(120deg, rgba(10,12,16,.45), rgba(10,12,16,.60)), url("${p.bannerUrl}")`;
    }
  }).catch(() => {});

  await loadPage(1);

  if (openPost) {
    try {
      const post = await App().GetPost(service, user, openPost);
      openModal(post);
    } catch (e) { toast(String(e), "err"); }
  }
}

async function loadPage(page) {
  if (state.loading) return;
  state.loading = true;
  try {
    const offset = Math.max(0, (page - 1) * 50);
    let posts = await App().ListPosts(state.service, state.user, offset, state.query) || [];
    const rawLen = posts.length;
    if (state.query) posts = filterMatches(posts, state.query);
    state.posts = posts;
    state.page = page;
    state.done = rawLen < 50;
    renderPosts();
    renderPaginator();
  } catch (e) {
    toast("No se pudo cargar: " + e, "err");
  } finally {
    state.loading = false;
  }
}

function pageWindow(current, total) {
  const out = [];
  const push = p => { if (!out.includes(p)) out.push(p); };
  push(1);
  for (let p = current - 1; p <= current + 1; p++) if (p > 1 && p < total) push(p);
  if (total > 1) push(total);
  out.sort((a, b) => a - b);
  const withGaps = [];
  for (let i = 0; i < out.length; i++) {
    if (i > 0 && out[i] - out[i - 1] > 1) withGaps.push(0);
    withGaps.push(out[i]);
  }
  return withGaps;
}

function updatePageInfo() {
  const el = document.getElementById("pageInfo");
  if (!el) return;
  if (!state.user) { el.textContent = ""; return; }
  const es = state.lang === "es";
  if (state.query || state.totalPages <= 0) {
    el.textContent = es ? `Página ${state.page}` : `Page ${state.page}`;
    return;
  }
  el.textContent = es
    ? `Página ${state.page} de ${state.totalPages}`
    : `Page ${state.page} of ${state.totalPages}`;
}

function renderPaginator() {
  const host = document.getElementById("paginator");
  if (!host) return;
  const searching = !!state.query;
  const page = state.page;
  const totalPages = state.totalPages;
  const hasNext = totalPages > 0 ? page < totalPages : !state.done;

  if (!searching && totalPages <= 1) { host.innerHTML = ""; return; }

  let html = `<button class="pg" data-page="${page - 1}" ${page > 1 ? "" : "disabled"}>‹</button>`;
  if (totalPages > 0 && !searching) {
    for (const p of pageWindow(page, totalPages)) {
      html += p === 0
        ? `<span class="pinfo">…</span>`
        : `<button class="pg ${p === page ? "on" : ""}" data-page="${p}">${p}</button>`;
    }
    html += `<span class="pinfo">${state.total} posts</span>`;
  } else {
    html += `<span class="pinfo">Página ${page}</span>`;
  }
  html += `<button class="pg" data-page="${page + 1}" ${hasNext ? "" : "disabled"}>›</button>`;
  host.innerHTML = html;

  host.querySelectorAll(".pg").forEach(b => {
    if (b.disabled) return;
    b.onclick = () => {
      loadPage(Number(b.dataset.page));
      window.scrollTo({ top: 0, behavior: "smooth" });
    };
  });
  updatePageInfo();
}

function plainText(html) {
  return (html || "")
    .replace(/<[^>]*>/g, " ")
    .replace(/&nbsp;/g, " ")
    .replace(/&amp;/g, "&")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/\s+/g, " ")
    .trim();
}

function filterMatches(posts, query) {
  const t = query.trim().toLowerCase();
  if (!t) return posts;
  const out = [];
  for (const p of posts) {
    const title = (p.title || "").toLowerCase();
    if (title.includes(t)) {
      p._snippet = "";
      out.push(p);
      continue;
    }
    const content = plainText(p.content).toLowerCase();
    const i = content.indexOf(t);
    if (i >= 0) {
      const start = Math.max(0, i - 60);
      const end = Math.min(content.length, i + 90);
      p._snippet = (start > 0 ? "…" : "") + plainText(p.content).slice(start, end).trim() + (end < content.length ? "…" : "");
      out.push(p);
    }
  }
  return out;
}

function updateSelectionUI() {
  const visible = state.posts;
  const allSelected = visible.length > 0 && visible.every(p => state.selected.has(p.id));
  const selAll = document.getElementById("selectAllBtn");
  if (selAll) selAll.textContent = allSelected ? t("sel.unselect") : t("sel.all");
  const label = document.getElementById("dlBtnLabel");
  if (label) {
    if (state.selected.size > 0) {
      label.textContent = `${t("sel.download")} (${state.selected.size})`;
    } else if (state.query) {
      label.textContent = t("sel.downloadResults");
    } else {
      label.textContent = t("hero.downloadAll");
    }
  }
}

function coverOf(p) {
  const isImg = f => f && f.path && /\.(jpe?g|png|gif|webp|bmp)$/i.test(f.name || f.path);
  if (isImg(p.file)) return p.file;
  const a = (p.attachments || []).find(isImg);
  if (a) return a;
  return (p.file && p.file.path) ? p.file : ((p.attachments || [])[0] || null);
}

function renderPosts() {
  const grid = document.getElementById("grid");
  const list = document.getElementById("list");
  const badge = p => p.has_full
    ? `<span class="badge hd">HD</span>`
    : `<span class="badge prev">Preview</span>`;
  const pick = `<span class="pick"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3"><path d="m5 12 5 5L20 6"/></svg></span>`;

  grid.innerHTML = state.posts.map((p, i) => {
    const img = thumbURL(coverOf(p));
    return `<article class="card ${state.selected.has(p.id) ? "sel" : ""}" data-i="${i}">
      <div class="thumb">${badge(p)}${pick}${img ? `<img loading="lazy" src="${esc(img)}" alt="">` : ""}</div>
      <div class="card-body">
        <div class="card-title">${esc(p.title)}</div>
        <div class="card-meta"><span>${fmtDate(p.published)}</span><span>${(p.attachments || []).length} arch.</span></div>
        ${p._snippet ? `<div class="card-snippet">${esc(p._snippet)}</div>` : ""}
      </div>
    </article>`;
  }).join("");

  list.innerHTML = state.posts.map((p, i) => {
    const img = thumbURL(coverOf(p));
    return `<div class="row ${state.selected.has(p.id) ? "sel" : ""}" data-i="${i}">
      <div class="mini">${img ? `<img loading="lazy" src="${esc(img)}" alt="">` : ""}</div>
      <div>
        <div class="rtitle">${esc(p.title)}</div>
        <div class="rmeta"><span>${fmtDate(p.published)}</span><span>·</span><span>${(p.attachments || []).length} archivos</span></div>
        ${p._snippet ? `<div class="card-snippet">${esc(p._snippet)}</div>` : ""}
      </div>
      <div>${p.has_full ? '<span class="chip ok">HD</span>' : '<span class="chip warn">Preview</span>'}${pick}</div>
    </div>`;
  }).join("");

  document.querySelectorAll("#grid img, #list img").forEach(img => {
    img.onerror = () => { img.style.visibility = "hidden"; };
  });

  const hd = state.posts.filter(p => p.has_full).length;
  if (!state.total) document.getElementById("loadedCount").textContent = state.posts.length;
  document.getElementById("resultCount").textContent = state.query
    ? `${state.posts.length} resultados · página ${state.page}`
    : `${state.posts.length} posts`;
  const banner = document.getElementById("previewBanner");
  banner.hidden = !(state.posts.length > 0 && hd === 0);

  document.querySelectorAll(".card,.row").forEach(el => {
    el.addEventListener("click", async e => {
      const i = Number(el.dataset.i);
      if (e.target.closest(".pick")) {
        const p = state.posts[i];
        if (state.selected.has(p.id)) {
          state.selected.delete(p.id);
          state.selectedPosts.delete(p.id);
        } else {
          state.selected.add(p.id);
          state.selectedPosts.set(p.id, p);
        }
        el.classList.toggle("sel", state.selected.has(p.id));
        updateSelectionUI();
        return;
      }
      try {
        const post = await App().GetPost(state.service, state.user, state.posts[i].id);
        await openModal(post);
      } catch (err) {
        toast("No se pudo abrir el post: " + err, "err");
      }
    });
  });
  updateSelectionUI();
}

/* ---------------- modal & gallery ---------------- */
let modalPost = null;

async function openModal(post) {
  modalPost = post;
  document.getElementById("mTitle").textContent = post.title;
  document.getElementById("mBadge").textContent = post.has_full ? "HD" : "Preview";
  document.getElementById("mBadge").className = "chip " + (post.has_full ? "ok" : "warn");

  const files = [];
  if (post.file?.path) files.push(post.file);
  (post.attachments || []).forEach(f => { if (f.path) files.push(f); });

  state.gallery = { files, i: 0 };
  state.modalFiles = files;
  state.fileSel = new Set();
  renderGallery();

  document.getElementById("mMeta").textContent = `${fmtDate(post.published)} · ${files.length} archivos`;
  renderFileList();
  renderFileSel();

  const note = document.getElementById("mPreviewNote");
  if (!post.has_full) {
    note.hidden = false;
    note.textContent = state.lang === "es"
      ? "Solo preview: el archivo original no está archivado. Se descargará a 800 px como máximo."
      : "Preview only: the original file is not archived. It will download at 800 px max.";
  } else {
    note.hidden = true;
  }

  document.getElementById("modal").classList.add("show");

  try {
    const links = await App().ExtractLinks(post.content || "");
    const host = document.getElementById("mLinks");
    if (!Array.isArray(links) || !links.length) {
      host.innerHTML = "";
    } else {
      host.innerHTML = `<div class="links">` + links.map(l => {
        const label = l.kind === "direct" ? "directo" : (l.kind === "cloud" ? "manual" : "otro");
        const cls = l.kind === "direct" ? "ok" : (l.kind === "cloud" ? "warn" : "");
        return `<div class="link-row" data-url="${esc(l.url)}">
          <span class="lh ${cls}">${esc(l.host)}</span>
          <span class="lu">${esc(l.url)}</span>
          <span class="chip ${cls}">${label}</span>
        </div>`;
      }).join("") + `</div>`;
      host.querySelectorAll(".link-row").forEach(r => { r.onclick = () => App().OpenURL(r.dataset.url); });
    }
  } catch (e) {
    console.error("links:", e);
  }
}

function renderFileList() {
  const full = modalPost?.has_full;
  document.getElementById("mFiles").innerHTML = state.modalFiles.map(f => `
    <label class="file ${state.fileSel.has(f.path) ? "sel" : ""}" data-path="${esc(f.path)}">
      <input type="checkbox" ${state.fileSel.has(f.path) ? "checked" : ""}>
      <span class="nm">${esc(f.name)}</span>
      <span class="chip ${full ? "ok" : "warn"}">${full ? "HD" : "Preview"}</span>
    </label>`).join("");
  document.querySelectorAll("#mFiles .file").forEach(row => {
    row.querySelector("input").addEventListener("change", e => {
      const p = row.dataset.path;
      e.target.checked ? state.fileSel.add(p) : state.fileSel.delete(p);
      row.classList.toggle("sel", e.target.checked);
      renderFileSel();
    });
  });
}

function renderFileSel() {
  const n = state.fileSel.size;
  const btn = document.getElementById("mDownloadSel");
  btn.disabled = n === 0;
  btn.textContent = `${t("post.downloadSel")} (${n})`;
  document.getElementById("mSelectAll").textContent =
    n === state.modalFiles.length && n > 0 ? t("post.unselectAll") : t("post.selectAll");
}

document.getElementById("mSelectAll").onclick = () => {
  if (state.fileSel.size === state.modalFiles.length) state.fileSel.clear();
  else state.modalFiles.forEach(f => state.fileSel.add(f.path));
  document.querySelectorAll("#mFiles .file").forEach(row => {
    const on = state.fileSel.has(row.dataset.path);
    row.classList.toggle("sel", on);
    row.querySelector("input").checked = on;
  });
  renderFileSel();
};

document.getElementById("mDownloadSel").onclick = async () => {
  if (!modalPost || !state.fileSel.size) return;
  const post = modalPost;
  const paths = [...state.fileSel];
  document.getElementById("modal").classList.remove("show");
  await runPost(post, paths);
};

function renderGallery() {
  const { files, i } = state.gallery;
  const img = document.getElementById("mPreview");
  if (!files.length) {
    img.innerHTML = "";
    document.getElementById("gCount").textContent = "";
    document.getElementById("gStrip").innerHTML = "";
    document.getElementById("gPrev").disabled = true;
    document.getElementById("gNext").disabled = true;
    return;
  }
  const f = files[i];
  img.innerHTML = `<img src="${esc(thumbURL(f))}" alt="">`;
  document.getElementById("gCount").textContent = `${i + 1} / ${files.length}`;
  document.getElementById("gPrev").disabled = i === 0;
  document.getElementById("gNext").disabled = i === files.length - 1;
  document.getElementById("gStrip").innerHTML = files.map((x, k) =>
    `<img loading="lazy" src="${esc(thumbURL(x))}" class="${k === i ? "active" : ""}" data-k="${k}" alt="">`
  ).join("");
  document.querySelectorAll("#gStrip img").forEach(el => {
    el.onclick = () => { state.gallery.i = Number(el.dataset.k); renderGallery(); };
  });
}

function stepGallery(d) {
  const { files, i } = state.gallery;
  const next = Math.max(0, Math.min(files.length - 1, i + d));
  if (next !== i) { state.gallery.i = next; renderGallery(); }
}

document.getElementById("gPrev").onclick = () => stepGallery(-1);
document.getElementById("gNext").onclick = () => stepGallery(1);
document.getElementById("mClose").onclick = () => document.getElementById("modal").classList.remove("show");
document.getElementById("modal").addEventListener("click", e => {
  if (e.target.id === "modal") e.currentTarget.classList.remove("show");
});
document.addEventListener("keydown", e => {
  if (!document.getElementById("modal").classList.contains("show")) return;
  if (e.key === "ArrowLeft") stepGallery(-1);
  if (e.key === "ArrowRight") stepGallery(1);
  if (e.key === "Escape") document.getElementById("modal").classList.remove("show");
});
document.getElementById("mDownload").onclick = async () => {
  if (!modalPost) return;
  const post = modalPost;
  document.getElementById("modal").classList.remove("show");
  await runPost(post, null);
};

/* ---------------- downloads ---------------- */
const jobs = new Map();

function jobEnsure(post, creator, count) {
  let job = jobs.get(post.id);
  if (job) return job;
  const n = count ?? (post.attachments || []).length;
  const el = document.createElement("div");
  el.className = "job active";
  el.innerHTML = `
    <div class="job-head">
      <div>
        <div class="job-title">${esc(post.title)}</div>
        <div class="job-sub">${esc(creator)} · ${n} archivos</div>
      </div>
      <span class="chip">…</span>
    </div>
    <div class="job-bar"><i></i></div>
    <div class="job-files"></div>
    <div class="job-links"></div>
    <div class="job-actions"></div>`;
  document.getElementById("jobs").prepend(el);
  job = { el, state: "active", bar: el.querySelector(".job-bar i"), chip: el.querySelector(".chip"), files: el.querySelector(".job-files") };
  jobs.set(post.id, job);
  document.getElementById("jobsEmpty").hidden = true;
  return job;
}

function jobFiles(job, results) {
  job.files.innerHTML = results.map(r => {
    let cls = "", label = "";
    if (r.status === "downloaded") {
      if (r.source === "preview") { cls = "warn"; label = "preview"; }
      else if (r.source === "full") { cls = "ok"; label = "HD"; }
      else { cls = "ok"; label = "descargado"; }
    } else if (r.status === "duplicate") { cls = "ok"; label = "duplicado"; }
    else if (r.status === "skipped") { label = "ya estaba"; }
    else if (r.status === "preview-only") { cls = "warn"; label = "solo preview"; }
    else if (r.status === "error") { cls = "err"; label = r.error || "error"; }
    else { label = r.status; }
    return `<div class="job-file">
      <span class="jf-name">${esc(r.name)}</span>
      <span class="jf-badge ${cls}">${esc(label)}</span>
      <span>${r.bytes ? fmtBytes(r.bytes) : ""}</span>
    </div>`;
  }).join("");
}

function jobLinks(job, links) {
  const host = job.el.querySelector(".job-links");
  if (!host) return;
  if (!Array.isArray(links) || !links.length) { host.innerHTML = ""; return; }
  host.innerHTML = links.map(l => {
    const cls = l.kind === "direct" ? "ok" : (l.kind === "cloud" ? "warn" : "");
    const label = l.kind === "direct" ? "directo" : (l.kind === "cloud" ? "manual" : "otro");
    return `<div class="job-link" data-url="${esc(l.url)}">
      <span class="jl-host ${cls}">${esc(l.host)}</span>
      <span class="jl-url">${esc(l.url)}</span>
      <span class="chip ${cls}">${label}</span>
    </div>`;
  }).join("");
  host.querySelectorAll(".job-link").forEach(r => {
    r.onclick = () => App().OpenURL(r.dataset.url);
  });
}

function jobDone(job, stateName, label) {
  job.state = stateName;
  job.el.classList.remove("active");
  job.el.classList.add(stateName === "done" ? "done" : (stateName === "fail" ? "fail" : ""));
  job.chip.className = "chip " + (stateName === "done" ? "ok" : (stateName === "fail" ? "warn" : "warn"));
  job.chip.textContent = label;
  job.bar.style.width = "100%";
}

function updateStats() {
  let active = 0, done = 0, fail = 0;
  jobs.forEach(j => {
    if (j.state === "active") active++;
    else if (j.state === "fail") fail++;
    else done++;
  });
  document.getElementById("statActive").textContent = active;
  document.getElementById("statDone").textContent = done;
  document.getElementById("statFail").textContent = fail;
  document.getElementById("dlSubtitle").textContent = `${jobs.size} posts`;
}

async function runPost(post, paths, quiet) {
  const service = state.service, user = state.user, creator = state.creator || user;
  const job = jobEnsure(post, creator, Array.isArray(paths) ? paths.length : null);
  job.state = "active";
  job.el.classList.add("active");
  job.chip.className = "chip";
  job.chip.textContent = "…";
  updateStats();

  const call = allow => paths
    ? App().DownloadFiles(service, user, creator, post.id, paths, allow)
    : App().DownloadPost(service, user, creator, post.id, allow);

  const what = Array.isArray(paths) ? `${paths.length} archivos · ${post.title}` : post.title;
  if (!quiet) notify(t("notice.start") + what, "", 1600);

  try {
    let res = await call(true);
    jobFiles(job, res);
    const skipped = res.filter(r => r.status === "skipped" && r.origPath);
    if (skipped.length) {
      const ask = state.lang === "es"
        ? `Ya tienes ${skipped.length} archivo(s) de este post.\n¿Descargar de nuevo?`
        : `You already have ${skipped.length} file(s) from this post.\nDownload again?`;
      if (confirm(ask)) {
        const again = await App().DownloadFilesForce(service, user, creator, post.id, skipped.map(r => r.origPath), true);
        const byPath = new Map(again.map(r => [r.origPath, r]));
        res = res.map(r => byPath.get(r.origPath) || r);
        jobFiles(job, res);
      }
    }
    try {
      const links = await App().PostLinks(service, user, post.id);
      jobLinks(job, links);
    } catch (e) { console.error("links:", e); }
    const failed = res.some(r => r.status === "error");
    const folder = res.find(r => r.path)?.path?.replace(/[\\/][^\\/]+$/, "");
    if (folder) {
      const actions = job.el.querySelector(".job-actions");
      actions.innerHTML = `<button class="btn ghost">Abrir carpeta</button>`;
      actions.querySelector("button").onclick = () => App().OpenFolder(folder);
    }
    if (failed) {
      jobDone(job, "fail", state.lang === "es" ? "con error" : "failed");
      if (!quiet) notify(t("notice.fail") + post.title, "err", 3200);
    } else {
      jobDone(job, "done", state.lang === "es" ? "completado" : "completed");
      if (!quiet) notify(t("notice.done") + post.title, "ok", 2200);
    }
  } catch (e) {
    jobDone(job, "fail", "error");
    if (!quiet) notify(t("notice.fail") + post.title, "err", 3200);
    toast("Error: " + e, "err");
  }
  updateStats();
}

async function downloadPosts(posts, quiet) {
  if (posts.length > 3) {
    quiet = true;
    showView("downloads");
    notify(t("notice.start") + `${posts.length} posts`, "", 1600);
  }
  for (const p of posts) await runPost(p, null, quiet);
  if (quiet) notify(t("notice.done") + `${posts.length} posts`, "ok", 2500);
  document.getElementById("idxCount").textContent = await App().IndexCount();
}

// Downloads the creator's whole archive, page by page, regardless of the
// current page or filter.
async function downloadAll() {
  if (state.query) return downloadSearchResults();
  const service = state.service, user = state.user;
  const total = state.total;
  const msg = state.lang === "es"
    ? (total > 0 ? `Se descargarán ${total} posts de este creador. ¿Continuar?` : "Se descargará todo el archivo de este creador. ¿Continuar?")
    : (total > 0 ? `This will download ${total} posts from this creator. Continue?` : "The whole creator archive will be downloaded. Continue?");
  if (!confirm(msg)) return;

  showView("downloads");
  notify(t("notice.start") + (total > 0 ? `${total} posts` : "archivo completo"), "", 1600);

  let offset = 0;
  let done = 0;
  while (true) {
    const page = await App().ListPosts(service, user, offset, "");
    if (!page || !page.length) break;
    for (const p of page) {
      await runPost(p, null, true);
      done++;
    }
    offset += page.length;
    if (page.length < 50 || offset > 50000) break;
  }
  notify(t("notice.done") + `${done} posts`, "ok", 2500);
  document.getElementById("idxCount").textContent = await App().IndexCount();
}

// Collects every post matching the current search across all result pages.
async function collectSearchResults(query) {
  const service = state.service, user = state.user;
  let offset = 0;
  const out = [];
  const seen = new Set();
  while (true) {
    const page = await App().ListPosts(service, user, offset, query);
    if (!page || !page.length) break;
    for (const p of filterMatches(page, query)) {
      if (!seen.has(p.id)) {
        seen.add(p.id);
        out.push(p);
      }
    }
    offset += page.length;
    if (page.length < 50 || offset > 10000) break;
  }
  return out;
}

async function downloadSearchResults() {
  const query = state.query;
  if (!query) return;
  notify(t("notice.searching"), "", 1500);
  const results = await collectSearchResults(query);
  if (!results.length) {
    notify(t("notice.noResults"), "err", 2600);
    return;
  }
  const msg = state.lang === "es"
    ? `Se descargarán ${results.length} resultados de "${query}", incluidas las páginas que no has abierto. ¿Continuar?`
    : `${results.length} results for "${query}" will be downloaded, including pages you have not opened. Continue?`;
  if (!confirm(msg)) return;

  showView("downloads");
  notify(t("notice.start") + `${results.length} posts`, "", 1600);
  for (const p of results) await runPost(p, null, true);
  notify(t("notice.done") + `${results.length} posts`, "ok", 2500);
  document.getElementById("idxCount").textContent = await App().IndexCount();
}

document.getElementById("selectAllBtn").onclick = () => {  const visible = state.posts;
  if (!visible.length) return;
  const all = visible.every(p => state.selected.has(p.id));
  for (const p of visible) {
    if (all) {
      state.selected.delete(p.id);
      state.selectedPosts.delete(p.id);
    } else {
      state.selected.add(p.id);
      state.selectedPosts.set(p.id, p);
    }
  }
  renderPosts();
  updateSelectionUI();
};

document.getElementById("dlBtn").onclick = () => {
  if (state.selected.size > 0) downloadPosts([...state.selectedPosts.values()]);
  else downloadAll();
};



document.getElementById("clearDone").onclick = () => {
  jobs.forEach((j, k) => {
    if (j.state !== "active") { j.el.remove(); jobs.delete(k); }
  });
  updateStats();
  document.getElementById("jobsEmpty").hidden = jobs.size > 0;
};

/* ---------------- input ---------------- */
async function submitInput() {
  const raw = document.getElementById("creatorInput").value.trim();
  if (!raw) return;
  const info = await App().ParseInput(raw);
  if (info.kind === "creator") {
    await loadCreator(info.service, info.user, "", null);
  } else if (info.kind === "post") {
    await loadCreator(info.service, info.user, "", info.post);
  } else {
    showHome();
    await searchCreators(info.query || raw);
  }
}

const input = document.getElementById("creatorInput");
input.addEventListener("keydown", e => { if (e.key === "Enter") submitInput(); });
input.addEventListener("input", () => { document.getElementById("clearInput").hidden = !input.value; });
document.getElementById("clearInput").onclick = () => { showHome(); input.focus(); };

/* ---------------- creator post search ---------------- */
let searchTimer = null;
document.getElementById("postSearch").addEventListener("input", e => {
  clearTimeout(searchTimer);
  searchTimer = setTimeout(() => {
    state.query = e.target.value.trim();
    state.page = 1;
    state.done = false;
    loadPage(1);
  }, 450);
});

/* ---------------- layout ---------------- */
document.getElementById("layoutGrid").onclick = () => {
  document.getElementById("grid").hidden = false;
  document.getElementById("list").hidden = true;
  document.getElementById("layoutGrid").classList.add("on");
  document.getElementById("layoutList").classList.remove("on");
};
document.getElementById("layoutList").onclick = () => {
  document.getElementById("grid").hidden = true;
  document.getElementById("list").hidden = false;
  document.getElementById("layoutList").classList.add("on");
  document.getElementById("layoutGrid").classList.remove("on");
};
document.getElementById("refreshBtn").onclick = () => { state.page = 1; state.done = false; loadPage(1); };

/* ---------------- live progress ---------------- */
window.runtime?.EventsOn?.("download:progress", p => {
  const job = jobs.get(p.postId);
  if (!job) return;
  const pct = p.total > 0 ? Math.min(99, Math.round((p.written / p.total) * 100)) : 0;
  job.bar.style.width = pct + "%";
  const sub = job.el.querySelector(".job-sub");
  if (sub) sub.textContent = `${p.name} · ${fmtBytes(p.written)}${p.total > 0 ? " / " + fmtBytes(p.total) : ""}`;
});

window.runtime?.EventsOn?.("index:verified", r => {
  if (r && (r.fixed > 0 || r.missing > 0)) {
    toast(`Índice: ${r.checked} revisados · ${r.fixed} reubicados · ${r.missing} faltantes`);
  }
});

/* ---------------- settings ---------------- */
function setSwitch(id, on) { document.getElementById(id).classList.toggle("on", !!on); }

async function loadConfig() {
  state.config = await App().GetConfig();
  const c = state.config;
  document.getElementById("cfgDest").value = c.destRoot || "";
  setSwitch("cfgWebP", c.webp);
  document.getElementById("cfgQuality").value = c.quality;
  document.getElementById("cfgQualityVal").textContent = c.quality;
  document.getElementById("cfgMaxSide").value = c.maxSide;
  document.getElementById("cfgPreviewQuality").value = c.previewQuality || 99;
  document.getElementById("cfgMethod").value = c.method;
  document.getElementById("cfgFilter").value = c.filterStrength;
  document.getElementById("cfgSharp").value = c.sharpness;
  setSwitch("cfgSharpYUV", c.sharpYUV);
  setSwitch("cfgKeep", c.keepOriginal);
  setSwitch("cfgRemember", c.remember);
  setSwitch("cfgUpscale", c.upscale);
  document.getElementById("cfgUpscaleTo").value = c.upscaleTo;
  document.getElementById("cfgRate").value = c.ratePerSecond;
  document.getElementById("cfgConcurrency").value = c.concurrency;
  state.lang = c.lang || "es";
  state.theme = c.theme || "dark";
  applyTheme();
  document.getElementById("lang-es").classList.toggle("on", state.lang === "es");
  document.getElementById("lang-en").classList.toggle("on", state.lang === "en");
  applyI18n();
}

document.getElementById("saveCfg").onclick = async () => {
  const c = {
    ...state.config,
    destRoot: document.getElementById("cfgDest").value.trim(),
    webp: document.getElementById("cfgWebP").classList.contains("on"),
    quality: Number(document.getElementById("cfgQuality").value),
    maxSide: Number(document.getElementById("cfgMaxSide").value),
    previewQuality: Number(document.getElementById("cfgPreviewQuality").value),
    method: Number(document.getElementById("cfgMethod").value),
    filterStrength: Number(document.getElementById("cfgFilter").value),
    sharpness: Number(document.getElementById("cfgSharp").value),
    sharpYUV: document.getElementById("cfgSharpYUV").classList.contains("on"),
    keepOriginal: document.getElementById("cfgKeep").classList.contains("on"),
    remember: document.getElementById("cfgRemember").classList.contains("on"),
    upscale: document.getElementById("cfgUpscale").classList.contains("on"),
    upscaleTo: Number(document.getElementById("cfgUpscaleTo").value),
    ratePerSecond: Number(document.getElementById("cfgRate").value),
    concurrency: Number(document.getElementById("cfgConcurrency").value),
    lang: state.lang,
    theme: state.theme,
  };
  await App().SaveConfig(c);
  state.config = c;
  document.getElementById("saveState").textContent = state.lang === "es" ? "Guardado ✓" : "Saved ✓";
  setTimeout(() => { document.getElementById("saveState").textContent = ""; }, 1800);
};

document.getElementById("pickFolder").onclick = async () => {
  const current = document.getElementById("cfgDest").value.trim();
  const picked = await App().PickFolder(current);
  if (picked) document.getElementById("cfgDest").value = picked;
};

document.getElementById("cfgQuality").addEventListener("input", e => {
  document.getElementById("cfgQualityVal").textContent = e.target.value;
});

// Settings apply immediately: no need to press "Save".
let autoSaveTimer = null;
function autoSave() {
  clearTimeout(autoSaveTimer);
  autoSaveTimer = setTimeout(() => document.getElementById("saveCfg").click(), 400);
}
document.querySelectorAll("#view-settings .switch, #view-settings input").forEach(el => {
  el.addEventListener("change", autoSave);
  el.addEventListener("input", autoSave);
});

/* ---------------- index manager ---------------- */
async function loadIndexSummary() {
  const host = document.getElementById("idxList");
  if (!host) return;
  try {
    const groups = await App().IndexSummary();
    if (!groups || !groups.length) {
      host.innerHTML = `<p class="note">—</p>`;
      return;
    }
    host.innerHTML = groups.map(g => `
      <div class="idx-row">
        <div>
          <div class="iname">${esc(g.label)}</div>
          <div class="isub">${g.count.toLocaleString("es")} ${t("idx.records")} · ${fmtBytes(g.bytes)}${g.missing ? " · " + g.missing + " " + t("idx.missing") : ""}</div>
        </div>
        <div class="spacer"></div>
        <button class="btn ghost" data-s="${esc(g.service)}" data-u="${esc(g.user)}">${t("idx.clear")}</button>
      </div>`).join("");
    host.querySelectorAll(".idx-row button").forEach(b => {
      b.onclick = async () => {
        if (!confirm(t("idx.confirmGroup"))) return;
        await App().ClearIndexGroup(b.dataset.s, b.dataset.u);
        await loadIndexSummary();
        document.getElementById("idxCount").textContent = await App().IndexCount();
      };
    });
  } catch (e) {
    host.innerHTML = `<p class="note">${esc(String(e))}</p>`;
  }
}

document.getElementById("idxRefresh").onclick = loadIndexSummary;
document.getElementById("idxClearAll").onclick = async () => {
  if (!confirm(t("idx.confirmAll"))) return;
  await App().ClearIndex();
  await loadIndexSummary();
  document.getElementById("idxCount").textContent = await App().IndexCount();
};

/* ---------------- theme & lang ---------------- */
document.getElementById("themeBtn").onclick = () => {
  state.theme = state.theme === "dark" ? "light" : "dark";
  applyTheme();
  App().SaveConfig({ ...state.config, theme: state.theme });
};
document.getElementById("lang-es").onclick = () => {
  state.lang = "es"; applyI18n(); App().SaveConfig({ ...state.config, lang: "es" });
};
document.getElementById("lang-en").onclick = () => {
  state.lang = "en"; applyI18n(); App().SaveConfig({ ...state.config, lang: "en" });
};

/* ---------------- boot ---------------- */
window.addEventListener("DOMContentLoaded", async () => {
  try {
    document.querySelectorAll(".switch").forEach(s => {
      s.addEventListener("click", () => s.classList.toggle("on"));
    });
    await loadConfig();
    renderPills();
    document.getElementById("idxCount").textContent = await App().IndexCount();
    const enc = await App().EncoderPath();
    if (!enc) {
      const w = document.getElementById("webpWarn");
      w.hidden = false;
      w.textContent = state.lang === "es"
        ? "cwebp.exe no encontrado: la conversión WebP no se aplicará."
        : "cwebp.exe not found: WebP conversion will be skipped.";
    }
    App().VerifyIndex();
  } catch (e) {
    console.error(e);
  }
});
