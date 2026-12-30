// The window's start, loaded last: app.js, the plugins' pages and the
// scripts after app.js are all there, so the first page shown has its
// code (the Usage page's is a plugin's, run after app.js).
// the plugins' pages wired up (kernel.js), before the first is shown
magpie.start();
navHides(); // the pages built-in plugins switched off have, from boot.js
// The window opens on the page the reader last left, as a Mac app comes back
// as it was (molvqingtai, lc on Discord): a page asked for (?view=, a link
// from the tray or a reload) first, then the one kept; a page gateway mode
// leaves out, or one there is no longer, gives way to the first page. In
// gateway mode that is Providers, Agents too while it stays (no agents here).
// the pages the window can open on besides the first (Agents)
const OPEN_VIEWS = ["providers", "plugins", "settings", ...magpie.pages()];
const early = window.earlyPress?.();
const earlyView = !early || early.hidden ? "" : early.id === "prefs" ? "settings" : early.dataset.view || "";
function keptView() {
  const asked = earlyView || params.get("view");
  if (OPEN_VIEWS.includes(asked)) return asked;
  let v = "";
  try { v = localStorage.getItem("sparrow.lastView") || ""; } catch { /* none kept */ }
  if (navMine().includes(v)) v = "";
  startWant = asked || v;
  return OPEN_VIEWS.includes(v) ? v : "";
}
var startWant;
const firstView = mode === "window" ? keptView() || "providers" : "";
var startView = firstView || "providers";
if (mode === "window") show(firstView).then(() => view === "plugins" && params.has("q") && window.pluginQuery?.(params.get("q")));
load();
if (early?.id === "find" && early.getClientRects().length) early.click();
