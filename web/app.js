"use strict";

const $ = (id) => document.getElementById(id);
const el = (tag, cls, text) => {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text != null) e.textContent = text;
  return e;
};
const svg = (paths) => {
  const t = document.createElement("template");
  t.innerHTML = `<svg viewBox="0 0 24 24" aria-hidden="true">${paths}</svg>`;
  return t.content.firstChild;
};

const ICON = {
  folder: '<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5h3.6a2 2 0 0 1 1.4.6L12 7h6.5A2.5 2.5 0 0 1 21 9.5v8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z"/>',
  file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="9" cy="9" r="1.8"/><path d="m21 15-4.5-4.5L6 21"/>',
  video: '<rect x="2.5" y="5" width="14" height="14" rx="2.5"/><path d="m16.5 10 5-3v10l-5-3"/>',
  audio: '<path d="M9 18V5l11-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="17" cy="16" r="3"/>',
  archive: '<rect x="3" y="3" width="18" height="5" rx="1.5"/><path d="M5 8v11a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8M10 12h4"/>',
  code: '<path d="m8 8-4 4 4 4M16 8l4 4-4 4M13.5 5l-3 14"/>',
  doc: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5M9 13h6M9 17h6"/>',
  download: '<path d="M12 4v11m0 0-4.5-4.5M12 15l4.5-4.5M5 20h14"/>',
  zip: '<rect x="3" y="3" width="18" height="5" rx="1.5"/><path d="M5 8v11a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8M12 11v6m0 0-2.5-2.5M12 17l2.5-2.5"/>',
  home: '<path d="M3 10.5 12 3l9 7.5V19a2 2 0 0 1-2 2h-4v-6h-6v6H5a2 2 0 0 1-2-2z"/>',
  chevron: '<path d="m9 6 6 6-6 6"/>',
};

const KINDS = {
  image: "jpg jpeg png gif webp avif svg bmp ico tif tiff heic raw cr2 nef psd",
  video: "mp4 mkv mov avi webm m4v wmv flv mpg mpeg ts",
  audio: "mp3 flac wav ogg opus m4a aac wma aiff",
  archive: "zip tar gz tgz bz2 xz zst 7z rar iso dmg deb rpm apk",
  code: "js ts jsx tsx go py rs c h cpp hpp java kt swift rb php sh bash zsh json yaml yml toml xml html css scss sql lua ini conf",
  doc: "txt md rtf doc docx odt xls xlsx ods csv ppt pptx odp epub",
  pdf: "pdf",
};
const EXT_KIND = {};
for (const [k, list] of Object.entries(KINDS)) for (const x of list.split(" ")) EXT_KIND[x] = k;
const kindOf = (e) => {
  if (e.dir) return "folder";
  const i = e.name.lastIndexOf(".");
  return (i > 0 && EXT_KIND[e.name.slice(i + 1).toLowerCase()]) || "file";
};

const state = {
  path: "/",
  entries: [],
  visible: [],
  sel: new Set(),
  anchor: -1,
  sort: { key: "name", dir: 1 },
  filter: "",
  seq: 0,
};

// ---------- helpers ----------
const enc = (p) => p.split("/").map(encodeURIComponent).join("/");
const join = (base, name) => (base === "/" ? "" : base) + "/" + name;
const parent = (p) => p.slice(0, p.lastIndexOf("/")) || "/";

function fmtSize(n) {
  if (n < 1024) return n + " B";
  const u = ["KB", "MB", "GB", "TB", "PB"];
  let i = -1;
  do { n /= 1024; i++; } while (n >= 1024 && i < u.length - 1);
  return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + u[i];
}
const dtf = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });
const fmtDate = (s) => {
  const d = new Date(s);
  return d.getFullYear() > 1971 ? dtf.format(d) : "—";
};

function hashPath() {
  try {
    const segs = location.hash.replace(/^#/, "").split("/").filter(Boolean).map(decodeURIComponent);
    return "/" + segs.join("/");
  } catch {
    return "/";
  }
}
const go = (p) => { location.hash = enc(p === "/" ? "/" : p); };

function toast(msg) {
  const t = el("div", "toast", msg);
  document.body.append(t);
  setTimeout(() => t.remove(), 3500);
}

// ---------- data ----------
async function load() {
  const seq = ++state.seq;
  const want = hashPath();
  const slow = setTimeout(() => $("card").classList.add("loading"), 150);
  try {
    const res = await fetch("/api/list?path=" + encodeURIComponent(want));
    if (seq !== state.seq) return;
    if (!res.ok) {
      toast(res.status === 404 ? "Folder not found" : "Could not open folder");
      if (want !== "/") go(parent(want));
      return;
    }
    const data = await res.json();
    if (seq !== state.seq) return;
    state.path = data.path;
    state.entries = data.entries || [];
    state.sel.clear();
    state.anchor = -1;
    state.filter = "";
    $("filter").value = "";
    render();
    window.scrollTo({ top: 0 });
  } catch {
    if (seq === state.seq) toast("Network error");
  } finally {
    clearTimeout(slow);
    if (seq === state.seq) $("card").classList.remove("loading");
  }
}

// ---------- rendering ----------
const coll = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
function sorted() {
  const { key, dir } = state.sort;
  const f = state.filter.toLowerCase();
  return state.entries
    .filter((e) => !f || e.name.toLowerCase().includes(f))
    .sort((a, b) => {
      if (a.dir !== b.dir) return a.dir ? -1 : 1;
      let r = 0;
      if (key === "size") r = a.size - b.size;
      else if (key === "mod") r = Date.parse(a.mod) - Date.parse(b.mod);
      return (r || coll.compare(a.name, b.name)) * dir;
    });
}

function renderCrumbs() {
  const nav = $("crumbs");
  const home = el("a", "home");
  home.href = "#/";
  home.title = "All shares";
  home.append(svg(ICON.home));
  nav.replaceChildren(home);
  let acc = "";
  for (const seg of state.path.split("/").filter(Boolean)) {
    acc += "/" + seg;
    nav.append(svg(ICON.chevron));
    nav.lastChild.classList.add("sep");
    const a = el("a", null, seg);
    a.href = "#" + enc(acc);
    nav.append(a);
  }
}

function row(e, idx) {
  const p = join(state.path, e.name);
  const tr = el("tr");
  tr.dataset.idx = idx;

  const c0 = el("td", "chk");
  const cb = el("input");
  cb.type = "checkbox";
  cb.setAttribute("aria-label", "Select " + e.name);
  c0.append(cb);

  const c1 = el("td", "name");
  const a = el("a", "entry");
  const kind = kindOf(e);
  const ico = el("span", "ico k-" + kind + (e.dir ? " folder" : ""));
  ico.append(svg(ICON[kind] || ICON.file));
  a.append(ico, el("span", "nm", e.name));
  a.title = e.name;
  if (e.dir) {
    a.href = "#" + enc(p);
  } else {
    a.href = "/dl" + enc(p);
    a.setAttribute("download", e.name);
  }
  c1.append(a);

  const c2 = el("td", "size", e.dir ? "—" : fmtSize(e.size));
  const c3 = el("td", "date", fmtDate(e.mod));

  const c4 = el("td", "act");
  const dl = el("a", "iconbtn");
  if (e.dir) {
    dl.href = "/zip?path=" + encodeURIComponent(p);
    dl.title = "Download folder as ZIP";
    dl.append(svg(ICON.zip));
  } else {
    dl.href = "/dl" + enc(p);
    dl.setAttribute("download", e.name);
    dl.title = "Download";
    dl.append(svg(ICON.download));
  }
  c4.append(dl);

  tr.append(c0, c1, c2, c3, c4);
  return tr;
}

function render() {
  document.title = state.path === "/" ? $("title").textContent : state.path.split("/").pop() + " · " + $("title").textContent;
  renderCrumbs();

  const atRoot = state.path === "/";
  const zipdir = $("zipdir");
  zipdir.hidden = atRoot || state.entries.length === 0;
  zipdir.href = "/zip?path=" + encodeURIComponent(state.path);

  for (const b of document.querySelectorAll("th button[data-sort]")) {
    if (b.dataset.sort === state.sort.key) b.dataset.dir = state.sort.dir;
    else delete b.dataset.dir;
  }

  state.visible = sorted();
  $("rows").replaceChildren(...state.visible.map(row));

  const empty = $("empty");
  empty.hidden = state.visible.length > 0;
  empty.textContent = state.entries.length ? "No items match “" + state.filter + "”" : "This folder is empty";

  const nd = state.entries.filter((e) => e.dir).length;
  const nf = state.entries.length - nd;
  const total = state.entries.reduce((s, e) => s + (e.dir ? 0 : e.size), 0);
  const parts = [];
  if (nd) parts.push(nd + (nd === 1 ? " folder" : " folders"));
  if (nf) parts.push(nf + (nf === 1 ? " file" : " files") + " · " + fmtSize(total));
  $("stats").textContent = parts.join(", ");

  syncSelection();
}

function syncSelection() {
  const rows = $("rows").children;
  for (let i = 0; i < rows.length; i++) {
    const on = state.sel.has(state.visible[i].name);
    rows[i].classList.toggle("sel", on);
    rows[i].querySelector("input").checked = on;
  }
  const visSel = state.visible.filter((e) => state.sel.has(e.name)).length;
  const all = $("all");
  all.checked = visSel > 0 && visSel === state.visible.length;
  all.indeterminate = visSel > 0 && visSel < state.visible.length;

  const n = state.sel.size;
  $("selbar").hidden = n === 0;
  if (!n) return;
  const chosen = state.entries.filter((e) => state.sel.has(e.name));
  const files = chosen.filter((e) => !e.dir);
  const bytes = files.reduce((s, e) => s + e.size, 0);
  const sc = $("selcount");
  sc.replaceChildren(n + " selected");
  if (files.length) sc.append(el("small", null, (files.length < n ? "≥ " : "") + fmtSize(bytes)));
  $("seldl-label").textContent = n === 1 && files.length === 1 ? "Download" : "Download ZIP";
}

// ---------- actions ----------
function toggle(idx, shift) {
  const name = state.visible[idx].name;
  const on = !state.sel.has(name);
  if (shift && state.anchor >= 0) {
    const [a, b] = [Math.min(state.anchor, idx), Math.max(state.anchor, idx)];
    for (let i = a; i <= b; i++) on ? state.sel.add(state.visible[i].name) : state.sel.delete(state.visible[i].name);
  } else {
    on ? state.sel.add(name) : state.sel.delete(name);
  }
  state.anchor = idx;
  syncSelection();
}

function selectAll(on) {
  for (const e of state.visible) on ? state.sel.add(e.name) : state.sel.delete(e.name);
  syncSelection();
}

function downloadSelection() {
  const names = [...state.sel];
  if (!names.length) return;
  const only = state.entries.find((e) => e.name === names[0]);
  if (names.length === 1 && only && !only.dir) {
    const a = el("a");
    a.href = "/dl" + enc(join(state.path, only.name));
    a.download = only.name;
    a.click();
    return;
  }
  // POST so large selections don't hit URL length limits; the response is an
  // attachment, so the browser downloads it and stays on this page.
  const form = $("zipform");
  form.replaceChildren();
  const add = (k, v) => {
    const i = el("input");
    i.type = "hidden";
    i.name = k;
    i.value = v;
    form.append(i);
  };
  add("path", state.path);
  for (const n of names) add("name", n);
  form.submit();
}

// ---------- events ----------
$("rows").addEventListener("click", (ev) => {
  const tr = ev.target.closest("tr");
  if (!tr) return;
  if (ev.target.closest("a")) return; // links navigate / download
  if (window.getSelection()?.toString()) return;
  toggle(+tr.dataset.idx, ev.shiftKey);
});
$("rows").addEventListener("mousedown", (ev) => { if (ev.shiftKey) ev.preventDefault(); });

$("all").addEventListener("change", (ev) => selectAll(ev.target.checked));

document.querySelector("thead").addEventListener("click", (ev) => {
  const b = ev.target.closest("button[data-sort]");
  if (!b) return;
  const key = b.dataset.sort;
  state.sort = { key, dir: state.sort.key === key ? -state.sort.dir : key === "name" ? 1 : -1 };
  state.anchor = -1;
  render();
});

$("filter").addEventListener("input", (ev) => {
  state.filter = ev.target.value.trim();
  state.anchor = -1;
  render();
});

$("seldl").addEventListener("click", downloadSelection);
$("selclear").addEventListener("click", () => { state.sel.clear(); syncSelection(); });

$("theme").addEventListener("click", () => {
  const root = document.documentElement;
  const dark = root.dataset.theme ? root.dataset.theme === "dark" : matchMedia("(prefers-color-scheme: dark)").matches;
  root.dataset.theme = dark ? "light" : "dark";
  try { localStorage.setItem("theme", root.dataset.theme); } catch {}
});

document.addEventListener("keydown", (ev) => {
  const typing = ev.target.matches("input[type=search], input[type=text], textarea");
  if (ev.key === "/" && !typing) {
    ev.preventDefault();
    $("filter").focus();
  } else if (ev.key === "Escape") {
    if (typing && ev.target.value) {
      ev.target.value = "";
      ev.target.dispatchEvent(new Event("input"));
    } else if (state.sel.size) {
      state.sel.clear();
      syncSelection();
    } else if (typing) {
      ev.target.blur();
    }
  } else if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === "a" && !typing) {
    ev.preventDefault();
    selectAll(true);
  } else if (ev.key === "Backspace" && !typing && state.path !== "/") {
    ev.preventDefault();
    go(parent(state.path));
  }
});

window.addEventListener("hashchange", load);

fetch("/api/config")
  .then((r) => r.json())
  .then((c) => {
    if (c.title) {
      $("title").textContent = c.title;
      document.title = state.path === "/" ? c.title : state.path.split("/").pop() + " · " + c.title;
    }
  })
  .catch(() => {});

load();
