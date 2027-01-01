// Sidebar page visibility picker (usefor.go): lets the user directly tick
// which optional pages stay in the sidebar; unticked pages wait under
// More features (at the sidebar's foot, behind the dots at the end of the
// header's tabs, or in a phone's More). The server says which pages are
// hidden (useForHidden), app.js leaves them out (navHides, setPanelTab),
// and this module draws the picker and the way back.

const PAGES = [
  { id: "routing", title: "Routing", say: "Each request as the gateway routes it, the accounts it weighed and what each answered, and your routing groups" },
  { id: "groups", title: "Routing groups", say: "Several models agents pick as one: each request goes to the right one, and to the next when one fails" },
  { id: "gateway", title: "Gateway", say: "The gateway's state and keys, how to connect a client, its models and recent calls" },
  { id: "usage", title: "Usage", say: "Your allowances, what was spent and on what, each request, and what filled the context window" },
];
const BASE = ["providers", "plugins"];
const BASE_TITLES = { providers: "Providers", plugins: "Plugins" };
let asked = false, moreOpen = false, readAt = 0, backTold = new Set();

// the settings as last read, with server-computed hidden/back pages
const said = () => ({ ...prefs, ...state?.settings, useForHidden: prefs?.useForHidden ?? window.bootPrefs?.useForHidden, useForBack: prefs?.useForBack ?? window.bootPrefs?.useForBack });
const navTab = (v) => $("#nav")?.querySelector(`:scope > button[data-view="${v}"]`);
const pageName = (v) => {
  const b = navTab(v);
  const label = (b?.querySelector(":scope > span[data-t]") || b?.querySelector(":scope > span"))?.textContent;
  if (label) return label;
  const p = PAGES.find((x) => x.id === v);
  return t(p ? p.title : BASE_TITLES[v] || v);
};
const shownPagesOf = (s) => {
  if (!s?.useForChosen) return PAGES.map((p) => p.id);
  const hidden = new Set(s.useForHidden || []);
  return PAGES.map((p) => p.id).filter((id) => !hidden.has(id));
};
const pageBuiltinOff = (id) => featuresOff.has(id) || (id === "groups" && featuresOff.has("routing"));

async function post(path, body) {
  const s = await writingPrefs(api(path, body));
  prefs = s;
  if (state) state.settings = { ...state.settings, useFor: s.useFor, useForChosen: s.useForChosen, useForShown: s.useForShown, useForHintOff: s.useForHintOff };
  window.bootPrefs = { ...window.bootPrefs, useForAsk: false, useForHidden: s.useForHidden, useForBack: s.useForBack };
  self.useForSet(s);
  useForDrawn();
  hint(false);
  if ($("#view-agents .guide")) renderAgents();
  return s;
}

// ---------- the sheet ----------

// which pages currently have active data (shown as a green note on their card)
async function inUse() {
  const why = {};
  let s = said();
  if (!s.builtins) s = await api("settings").catch(() => ({}));
  const b = (id) => (s.builtins || []).find((f) => f.id === id && f.on && f.inUse > 0);
  const use = (f) => f && t(f.use, { n: f.inUse });
  why.routing = use(b("routing"));
  why.groups = use(b("groups"));
  why.gateway = use(b("gateway"));
  why.usage = use(b("warmups")) || use(b("rotation"));
  return why;
}

window.useForSheet = async function (from) {
  const s = said();
  const why = await inUse();
  const on = new Set(shownPagesOf(s));
  let answered = false;
  const ed = el("div", "editor uf-sheet");
  const head = el("div", "ehead");
  const titleId = "ufSheetTitle";
  const heading = el("b", "", t("Choose which pages to show"));
  heading.id = titleId;
  head.append(heading);
  ed.append(head);
  ed.append(el("p", "uf-sub", t("Tick the pages to keep in the sidebar; the rest move under “More features”. This only changes what shows: it turns nothing on or off.")));
  const base = el("div", "uf-base");
  base.append(el("span", "uf-base-h", t("Always shown:")));
  for (const id of BASE) {
    const chip = el("span", "uf-chip");
    const ic = navTab(id)?.querySelector(".nav-ic")?.cloneNode(true);
    if (ic) chip.append(ic);
    chip.append(el("span", "", pageName(id)));
    base.append(chip);
  }
  ed.append(base);

  const list = el("div", "uf-goals");
  list.setAttribute("role", "group");
  list.setAttribute("aria-labelledby", titleId);

  const redrawAll = [];
  let toggleAll;
  const syncToggleAll = () => {
    if (!toggleAll) return;
    toggleAll.textContent = on.size === PAGES.length ? t("Clear all") : t("Select all");
  };

  for (const p of PAGES) {
    const r = el("label", "uf-goal");
    r.dataset.page = p.id;
    const tick = el("span", "uf-tick");
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.className = "uf-check";
    cb.checked = on.has(p.id);
    const mark = el("span", "uf-mark");
    mark.setAttribute("aria-hidden", "true");
    tick.append(cb, mark);

    const words = el("span", "uf-words");
    const titleRow = el("span", "uf-title");
    const ic = navTab(p.id)?.querySelector(".nav-ic")?.cloneNode(true);
    if (ic) titleRow.append(ic);
    titleRow.append(el("b", "", pageName(p.id)));
    words.append(titleRow, el("span", "uf-say", t(p.say)));
    if (why[p.id]) words.append(el("span", "uf-why", t("In use · {why}", { why: why[p.id] })));
    if (pageBuiltinOff(p.id)) words.append(el("span", "uf-off-note", t("Off in Plugins › Built-in")));
    r.append(tick, words);

    const draw = () => {
      const x = on.has(p.id);
      cb.checked = x;
      r.classList.toggle("on", x);
      mark.replaceChildren(...(x ? [svg(CHECK, 11, 2.1)] : []));
    };
    cb.onchange = () => {
      cb.checked ? on.add(p.id) : on.delete(p.id);
      draw();
      syncToggleAll();
    };
    draw();
    redrawAll.push(draw);
    list.append(r);
  }
  ed.append(list);

  const bar = el("div", "bar");
  toggleAll = el("button", "text", "");
  const cancel = el("button", "text", t("Cancel"));
  const ok = el("button", "text primary", t("Done"));
  toggleAll.type = cancel.type = ok.type = "button";
  syncToggleAll();

  toggleAll.onclick = () => {
    if (on.size === PAGES.length) on.clear();
    else for (const p of PAGES) on.add(p.id);
    for (const draw of redrawAll) draw();
    syncToggleAll();
  };
  cancel.onclick = () => {
    if (confirmAsk === ed) closeConfirmAsk();
  };

  const send = async (pages, b) => {
    answered = true;
    toggleAll.disabled = cancel.disabled = ok.disabled = true;
    b.classList.add("busy");
    try {
      await post("usefor", { pages });
      if (confirmAsk === ed) closeConfirmAsk();
    } catch (err) {
      answered = false;
      statusErr(err);
    }
    toggleAll.disabled = cancel.disabled = ok.disabled = false;
    b.classList.remove("busy");
  };
  ok.onclick = () => {
    const picked = on.size === PAGES.length ? ["all"] : PAGES.map((p) => p.id).filter((id) => on.has(id));
    send(picked, ok);
  };
  bar.append(toggleAll, el("span", "grow"), cancel, ok);
  ed.append(bar);

  confirmAsk = ed;
  openModal(ed);
  ok.focus(NO_SCROLL);
  const seen = new MutationObserver(() => {
    if (ed.isConnected && !$("#modal").hidden && !$("#modal").classList.contains("out")) return;
    seen.disconnect();
    if (!answered && from === "new") post("usefor/hint", {}).catch(() => {});
  });
  seen.observe($("#modal"), { attributes: true, childList: true, subtree: true });
};

// ---------- the offer on the Agents page, to a user from before ----------

function hint(show) {
  const page = $("#view-agents");
  let h = page?.querySelector(":scope > .uf-hint");
  if (!show) return h?.remove();
  if (h || !page) return;
  h = el("div", "uf-hint");
  h.setAttribute("role", "note");
  const go = el("button", "text primary", t("Try it")), x = el("button", "uf-x");
  go.type = x.type = "button";
  x.title = t("Not now");
  x.setAttribute("aria-label", x.title);
  x.append(svg("M4.5 4.5l7 7M11.5 4.5l-7 7", 12, 1.6));
  go.onclick = () => window.useForSheet("before");
  x.onclick = () => { h.remove(); post("usefor/hint", {}).catch(statusErr); };
  h.append(el("span", "uf-hint-t", t("sparrow can now show only the pages you use.")), go, x);
  page.prepend(h);
}

// ---------- More features: the pages left out ----------

const left = () => [...$("#nav").querySelectorAll(":scope > button[data-view]")].map((b) => b.dataset.view)
  .filter((v) => useForOff.has(v) && !featureHides(navTab(v)) && !gatewayHides(v) && !navMine().includes(v));
const UNDER = { groups: "routing" };

async function keep(pages) {
  const was = useForOff;
  useForOff = new Set([...was].filter((v) => !pages.includes(v)));
  redraw();
  try {
    await post("usefor/show", { pages });
  } catch (err) {
    useForOff = was;
    redraw();
    throw err;
  }
}
function redraw() {
  navHides();
  navSubsAt = "";
  navSubs();
  useForDrawn();
}
async function bring(v) {
  try {
    await keep([v, ...(!sideNav() && useForOff.has(UNDER[v]) ? [UNDER[v]] : [])]);
    show(v);
  } catch (err) {
    statusErr(err);
  }
}
self.useForKeep = keep;
self.useForLeft = left;
self.useForBring = bring;

function more() {
  const off = left();
  foot(sideNav() ? off : []);
  strip(sideNav() || phoneWeb() ? [] : off.filter((v) => !UNDER[v] || off.includes(UNDER[v])));
  self.phoneMore?.();
  watch.takeRecords();
}

let footSaid = "";
function foot(off) {
  const nav = $("#nav");
  let box = document.querySelector(".uf-more");
  if (!off.length) return box?.remove();
  if (!box) {
    footSaid = "";
    box = el("div", "uf-more");
    const h = el("button", "uf-more-h");
    h.type = "button";
    h.onclick = () => { moreOpen = !moreOpen; more(); };
    box.append(h, el("div", "uf-more-list"));
  }
  if (box.previousElementSibling !== nav) nav.after(box);
  const names = off.map(pageName), now = JSON.stringify([t("More features"), names, moreOpen, gatewayMode]);
  if (now === footSaid) return;
  footSaid = now;
  const h = box.firstElementChild, list = box.lastElementChild;
  h.replaceChildren(el("span", "", t("More features")), el("em", "", String(off.length)), svg("M6 4.5 9.5 8 6 11.5", 10, 1.6));
  h.setAttribute("aria-expanded", String(moreOpen));
  list.hidden = !moreOpen;
  const rows = off.map((v, i) => {
    const r = el("div", "uf-more-row"), ic = navTab(v).querySelector(".nav-ic")?.cloneNode(true);
    r.dataset.view = v;
    const open = el("button", "text", t("Open"));
    open.type = "button";
    open.onclick = () => bring(v);
    r.append(...(ic ? [ic] : []), el("span", "uf-more-n page-name", names[i]), open);
    return r;
  });
  list.replaceChildren(...rows, ...adjust());
}
function adjust() {
  if (gatewayMode) return [];
  const b = el("button", "uf-more-adjust", t("Choose pages to show…"));
  b.type = "button";
  b.onclick = () => window.useForSheet();
  return [b];
}

function strip(off) {
  const nav = $("#nav");
  let b = nav.querySelector(":scope > .uf-strip");
  if (!off.length) {
    if (!b) return;
    if (b.classList.contains("open")) closeProtoMenu();
    b.remove();
  } else {
    const made = !b;
    if (made) {
      b = el("button", "uf-strip");
      b.type = "button";
      menuOpener(b);
      b.append(svg(DOTS, 14, 2));
      b.onclick = () => b.classList.contains("open") ? closeProtoMenu() : stripMenu(b);
    }
    b.title = t("More features");
    b.setAttribute("aria-label", b.title);
    b.off = off;
    if (nav.lastElementChild !== b) nav.append(b);
    if (!made) return;
  }
  fitTop();
  slide(nav, "nav");
}
function stripMenu(b) {
  const items = b.off.map((v) => ({ v, name: pageName(v), literalName: true }));
  if (!gatewayMode) items.push({ v: "", name: "Choose pages to show…" });
  openProtoMenu(b, items, null, (v) => v ? bring(v) : window.useForSheet(), "More features", "uf-menu", "right");
  const box = document.querySelector(".uf-menu");
  box.setAttribute("aria-label", t("More features"));
  [...box.querySelectorAll(".pm-item")].forEach((r, i) => {
    r.setAttribute("role", "menuitem");
    r.removeAttribute("aria-checked");
    const v = items[i].v;
    if (!v) {
      const gap = el("div", "uf-gap");
      gap.setAttribute("role", "separator");
      return r.before(gap);
    }
    r.dataset.view = v;
    r.querySelector(".pm-name").classList.add("page-name");
    const ic = navTab(v).querySelector(".nav-ic")?.cloneNode(true);
    if (ic) r.querySelector(".pm-words").before(ic);
  });
}

const watch = new MutationObserver(more);
if (mode === "window") {
  watch.observe($("#nav"), { childList: true, subtree: true, attributes: true, attributeFilter: ["hidden"] });
  watch.observe($("#side .side-scroll"), { childList: true });
  matchMedia(PHONE_NAV).addEventListener?.("change", more);
}

// ---------- Settings › General ----------

window.useForRowDraw = function () {
  const row = $("#useForRow");
  if (!row) return;
  row.hidden = mode !== "window" || gatewayMode;
  if (row.hidden) return;
  const shown = shownPagesOf(said());
  const words = shown.length === PAGES.length
    ? t("Everything")
    : shown.length
      ? shown.map((id) => pageName(id)).join(" · ")
      : t("Core pages only");
  let sub = row.querySelector(".sub");
  if (!sub) row.querySelector(".who").append(sub = el("div", "sub"));
  sub.textContent = words;
  if (row.querySelector("button")) return;
  const b = el("button", "text", t("Change"));
  b.type = "button";
  b.onclick = () => window.useForSheet();
  row.append(b);
};

// ---------- Get started ----------

self.useForSource = () => null;
self.useForSteps = function (list, n, first) {
  list.dataset.uf = "";
  return !!(first && useForOff.has("routing") && useForOff.has("groups"));
};

// ---------- after each load ----------

self.useForCame = function (list) {
  if (mode !== "window") return;
  const back = list.filter((f) => f.on && featuresOff.has(f.id)).flatMap((f) => f.pages || []);
  if (!back.some((v) => useForOff.has(v))) return;
  useForOff = new Set([...useForOff].filter((v) => !back.includes(v)));
  navSubsAt = "";
  api("settings").then(self.useForSet, () => {});
};

self.useForSet = function (s) {
  const off = new Set(s?.useForHidden || []);
  if (off.size === useForOff.size && [...off].every((v) => useForOff.has(v))) return;
  useForOff = off;
  if (mode === "panel") {
    for (const b of $("#ptabs").querySelectorAll("button")) b.classList.toggle("uf-off", useForOff.has(USEFOR_TABS[b.dataset.ptab]));
    setPanelTab(panelTab);
  }
  if (mode === "window") redraw();
};

function backOnce() {
  const back = (said().useForBack || []).filter((v) => !backTold.has(v));
  if (!back.length || !$("#modal").hidden) return;
  for (const v of back) backTold.add(v);
  const v = back[0], open = el("button", "text", t("Open"));
  open.type = "button";
  open.onclick = () => show(v);
  status(t("You use {page} now, so it is shown again.", { page: pageName(v) }), "ok", 8000, open);
  post("usefor/show", { pages: back }).catch(() => {});
}

self.useForDrawn = function () {
  more();
  if (view === "settings") (window.renderNavPages || window.useForRowDraw)();
};

let seen;
self.useForLoad = async function (again) {
  const st = state?.settings, now = st ? JSON.stringify([st.useFor, st.useForShown, st.useForChosen]) : "";
  if (seen !== undefined && now !== seen && view !== "settings") api("settings").then(self.useForSet, () => {});
  seen = now;
  if (mode !== "window") return;
  more();
  if (gatewayMode) return;
  const s = state?.settings || {};
  if (window.bootPrefs?.useForAsk && !s.useForChosen && !s.useForHintOff) {
    const set = ((state.served || 0) > 0 || anySparrowModels()) || state.agents.some((a) => a.wired);
    if (!set && !asked && $("#modal").hidden) {
      asked = true;
      window.useForSheet("new");
    } else hint(set);
  } else hint(false);
  if (!s.useForChosen) return;
  const card = $("#view-agents .guide");
  if (card && !card.querySelector(".guide-steps[data-uf]")) renderAgents();
  if (again && performance.now() - readAt > 60_000) {
    readAt = performance.now();
    try { self.useForSet(prefs = await api("settings")); } catch { return; }
  }
  backOnce();
};

const st = document.createElement("style");
st.textContent = `
.uf-sheet { grid-template-columns: minmax(0, 1fr); }
.modal .editor.framed.uf-sheet > .ebody { grid-template-columns: minmax(0, 1fr); grid-auto-rows: max-content; align-items: start; gap: 10px; padding-top: 12px; padding-bottom: 14px; }
.uf-sheet .ehead b { font-size: 14px; letter-spacing: -.01em; }
.uf-sheet .uf-sub { margin: 0; font-size: 12.5px; line-height: 1.5; color: var(--fg-2); }
.uf-base { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; margin: 0 0 4px; font-size: 12px; color: var(--muted); }
.uf-chip { display: inline-flex; align-items: center; gap: 5px; padding: 3px 9px; border-radius: 999px; background: var(--pill); color: var(--fg-2); font-size: 11.5px; line-height: 1.35; }
.uf-chip .nav-ic { width: 13px; height: 13px; flex: none; color: var(--muted); }
.uf-goals { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(250px, 100%), 1fr)); gap: 8px; }
.uf-goal { position: relative; display: flex; align-items: flex-start; align-self: stretch; gap: 10px; width: 100%; min-width: 0; min-height: 44px; padding: 10px 12px; border-radius: 10px; text-align: left; cursor: pointer; user-select: none; background: var(--card-2); box-shadow: inset 0 0 0 1px var(--line); transition: box-shadow .15s ease, background-color .15s ease; }
.modal .editor label.uf-goal { text-align: left; color: var(--fg); }
.uf-goal.on { box-shadow: inset 0 0 0 1px var(--accent); background: var(--accent-soft); }
@supports (color: color-mix(in srgb, red 50%, blue)) {
  .uf-goal.on { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 45%, transparent); }
}
.uf-goal:has(> .uf-tick > .uf-check:focus-visible) { outline: 2px solid var(--accent); outline-offset: 2px; }
.uf-tick { position: relative; flex: none; display: grid; place-items: center; width: 16px; height: 16px; margin-top: 2px; border-radius: 5px; background: var(--card); box-shadow: inset 0 0 0 1px var(--faint); color: var(--accent-fg); transition: background-color .15s ease, box-shadow .15s ease; }
.uf-check { position: absolute; inset: 0; width: 100%; height: 100%; margin: 0; opacity: 0; cursor: pointer; }
.uf-mark { display: grid; place-items: center; width: 100%; height: 100%; pointer-events: none; }
.uf-goal.on .uf-tick { background: var(--accent); box-shadow: none; }
.uf-words { flex: 1; display: flex; flex-direction: column; gap: 3px; min-width: 0; }
.uf-title { display: flex; align-items: center; gap: 6px; min-width: 0; }
.uf-title .nav-ic { width: 15px; height: 15px; flex: none; color: var(--muted); transition: color .15s ease; }
.uf-goal.on .uf-title .nav-ic { color: var(--accent); }
.uf-words b { font-size: 13px; line-height: 1.38; font-weight: calc(600 + var(--ui-shift, 0)); color: var(--fg); }
.uf-say { font-size: 11.5px; line-height: 1.45; color: var(--muted); }
.uf-why { display: flex; align-items: flex-start; gap: 6px; margin-top: 3px; font-size: 11.5px; line-height: 1.4; font-weight: calc(500 + var(--ui-shift, 0)); color: var(--green); }
.uf-why::before { content: ""; flex: none; width: 5px; height: 5px; margin-top: 5.5px; border-radius: 50%; background: currentColor; }
.uf-off-note { margin-top: 2px; font-size: 11px; line-height: 1.4; color: var(--faint); }
@media (hover: hover) and (pointer: fine) {
  .uf-goal:hover { background: var(--pill); }
  .uf-goal:hover .uf-tick { box-shadow: inset 0 0 0 1px var(--muted); }
  .uf-goal.on:hover { background: var(--sel); }
  .uf-goal.on:hover .uf-tick { box-shadow: none; }
}
@supports (color: color-mix(in srgb, red 50%, blue)) {
  @media (hover: hover) and (pointer: fine) {
    .uf-goal.on:hover { box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--accent) 60%, transparent); }
  }
}
.modal .editor.framed.uf-sheet > .bar { min-height: 48px; padding: 8px 18px; gap: 8px; flex-wrap: wrap; justify-content: flex-end; }
.uf-sheet .bar .text { padding: calc(5px + var(--trim, 0px)) 11px; }
.uf-hint { display: flex; align-items: center; gap: 10px; margin: 0 0 12px; padding: 8px 8px 8px 14px; border-radius: 10px; background: var(--card); box-shadow: inset 0 0 0 1px var(--line); }
.uf-hint-t { flex: 1; min-width: 0; color: var(--fg-2); }
.uf-x { display: grid; place-items: center; width: 24px; height: 24px; border-radius: 6px; color: var(--faint); }
@media (hover: hover) and (pointer: fine) { .uf-x:hover { color: var(--fg-2); background: var(--pill-hover); } }
.uf-more { margin: 6px 0 0; }
.uf-more-h { display: flex; align-items: center; gap: 6px; width: 100%; padding: 4px 10px; font-size: 12px; color: var(--muted); }
.uf-more-h em { font-style: normal; color: var(--faint); font-variant-numeric: tabular-nums; }
.uf-more-h svg { transition: transform .2s cubic-bezier(.23, 1, .32, 1); }
.uf-more-h[aria-expanded="true"] svg { transform: rotate(90deg); }
.uf-more-row { display: flex; align-items: center; gap: 8px; padding: 2px 4px 2px 10px; color: var(--muted); }
.uf-more-row .nav-ic { flex: none; opacity: .7; }
.uf-more-n { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.uf-more-row .text { padding: 2px 6px; font-size: 12px; }
.top #nav > .uf-strip { display: grid; place-items: center; flex: none; order: 1; width: 26px; padding: 0; }
.uf-strip svg { box-sizing: content-box; padding: 5px 6px; border-radius: 6px; }
.top #nav > .uf-strip.open { color: var(--fg-2); }
.uf-strip.open svg { background: var(--pill); }
.top.packed #nav > .uf-strip { position: sticky; right: -2px; z-index: 2; border-radius: 0; background: var(--ground); }
.pop.proto-menu.uf-menu { width: max-content; min-width: 190px; max-width: min(300px, calc(100vw - 16px)); }
.uf-menu .pm-item { align-items: center; }
.uf-menu .nav-ic { display: block; flex: none; width: 16px; height: 16px; color: var(--muted); }
.uf-menu .uf-gap { margin: 4px 8px; border-top: .5px solid var(--line); }
.uf-more-adjust { display: block; padding: 4px 10px; font-size: 12px; color: var(--accent); text-align: left; }
@media (prefers-reduced-motion: reduce) { .uf-more-h svg { transition: none; } }
`;
document.head.append(st);
