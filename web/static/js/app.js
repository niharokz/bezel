// Bezel — wires the dial, the readout and live data together.
import { $, mod } from "./util.js";
import { createDial } from "./dial.js";
import { createReadout } from "./readout.js";
import { probe } from "./checks.js";
import { clock, themeMenu } from "./ui.js";
import { pwa } from "./pwa.js";
import { createApps } from "./apps.js";
import { createFlip } from "./flip.js";

let data = JSON.parse(document.body.dataset.bezel);
let offline = false;

// ---- stops: the server itself first, then each group's links ----------
const stops = [{ label: data.server.name, name: data.server.name, core: true, group: -1 }];
data.groups.forEach((g, gi) => g.links.forEach(l => stops.push({
  ...l, group: gi,
  watched: l.check === "browser" || !!l.server, // has a status dot
  result: undefined,
})));
const sites = () => stops.filter(s => s.watched);

const inst = $("#inst"), readoutEl = $("#readout");
inst.dataset.rings = data.rings.length;
const readout = createReadout(readoutEl, inst);

// ---- the other side: apps, when config.yml has them ----------------------
const flip = data.apps ? createFlip({ links: $("#linksSide"), apps: $("#appsSide"), onSide, onRest: s => { if (s === "apps") apps.wire(); } }) : null;
const onLinks = () => !flip || flip.side === "links";

const dial = createDial({
  inst, stage: $(".stage"), dial: $("#dial"), face: $("#face"),
  stops, groups: data.groups, rings: data.rings, active: onLinks, flip,
  onSelect: i => {
    readout.show(stops[i], data, sites(), offline, true);
    if (onLinks()) history.replaceState(null, "", i ? "#" + encodeURIComponent(stops[i].label) : location.pathname + location.search);
  },
  onTurn: () => $("#hint")?.classList.add("gone"),
});

const repaint = () => {
  readout.show(stops[dial.sel], data, sites(), offline, false);
  // the crown glows when something on this side wants a look
  const trouble = offline || sites().some(s => s.result && !s.result.ok) || (data.rows || []).some(r => r.state === "warn" || r.state === "bad");
  $("#appsSide .crown")?.classList.toggle("glow", trouble);
};

const hideHint = () => $("#hint")?.classList.add("gone");
const apps = data.apps ? createApps({ data, active: () => !onLinks(), flip, onTurn: hideHint }) : null;
function onSide(side) {
  hideHint();
  if (side === "apps") apps.shown(); else { dial.select(dial.sel); readout.fit(); }
}

// ---- checks: the browser asks each site itself; the server's own probe
// (from inside the network) counts too, for sites that block browsers ----
async function check(stop) {
  const el = dial.stopEl(stops.indexOf(stop));
  stop.result = null;
  el.classList.remove("ok", "bad"); el.classList.add("checking");
  if (stops[dial.sel] === stop) repaint();
  let r = stop.check === "browser" ? await probe(stop.url) : { ok: false };
  if (!r.ok && stop.server === "up") r = { ok: true, via: "server" };
  stop.result = r;
  el.classList.remove("checking"); el.classList.add(r.ok ? "ok" : "bad");
  if (stops[dial.sel] === stop || stops[dial.sel].core || flip) repaint();
}
function checkAll() {
  dial.sweep();
  sites().forEach((s, k) => setTimeout(() => check(s), k * 80));
}

$("#actions").addEventListener("click", e => {
  if (e.target.closest('[data-act="recheck"]')) check(stops[dial.sel]);
});

// ---- live data ---------------------------------------------------------
async function refresh() {
  try {
    const r = await fetch("/api/status", { cache: "no-store" });
    if (r.status === 401) { location.href = "/login"; return; }
    if (!r.ok) throw new Error(r.status);
    const next = await r.json();
    offline = r.headers.get("X-Bezel-Offline") === "1";
    if (!!next.map !== !!data.map) { location.reload(); return; } // logged in or out elsewhere
    next.footer = data.footer; // keep the quote steady while the page is open
    data = next;
    const byLabel = new Map(next.groups.flatMap(g => g.links).map(l => [l.label, l]));
    stops.forEach(s => { if (!s.core && byLabel.has(s.label)) s.server = byLabel.get(s.label).server; });
    dial.setRings(next.rings);
    if (flip) apps.update(next.apps, offline);
  } catch {
    offline = true;
    if (flip) apps.update(null, true);
  }
  $("#offline").hidden = !offline;
  if (stops[dial.sel].core || flip) repaint();
}
setInterval(refresh, Math.max(5, data.refresh || 30) * 1000);
addEventListener("visibilitychange", () => { if (!document.hidden) refresh(); });
addEventListener("online", refresh);
addEventListener("offline", () => { offline = true; $("#offline").hidden = false; repaint(); });

// ---- keyboard ----------------------------------------------------------
const menu = themeMenu($("#themeBtn"), $("#themeMenu"));
addEventListener("keydown", e => {
  if (e.metaKey || e.ctrlKey || e.altKey || e.target.closest("input,.menu")) return;
  const k = e.key, hide = hideHint;
  if (k === "f" && flip) { flip.turn(); return; }
  if (!onLinks()) { if (k === "t") menu?.cycle(); else if (apps.key(e)) { hide(); e.preventDefault(); } return; }
  if (k === "ArrowRight" || k === "ArrowDown") { dial.select(dial.sel + 1); hide(); e.preventDefault(); }
  else if (k === "ArrowLeft" || k === "ArrowUp") { dial.select(dial.sel - 1); hide(); e.preventDefault(); }
  else if (k === "Enter" && !e.target.closest("a,button")) { const a = $("#actions a"); a ? a.click() : checkAll(); }
  else if (k === "Escape" || k === "Home") dial.select(0);
  else if (k === "c") stops[dial.sel].watched ? check(stops[dial.sel]) : checkAll();
  else if (k === "t") menu?.cycle();
  else if (/^[a-z0-9.]$/i.test(k)) { // jump to the next stop starting with that letter
    for (let j = 1; j <= stops.length; j++) {
      const i = mod(dial.sel + j, stops.length);
      if (stops[i].label.toLowerCase().startsWith(k.toLowerCase())) { dial.select(i); break; }
    }
  }
});

// ---- boot --------------------------------------------------------------
$("#quote").textContent = data.footer || "";
$("#hint").hidden = !data.ui.hint;
clock($("#time"), { timezone: data.ui.timezone, label: data.ui.tzLabel, format: data.ui.clock }, f => dial.sun(f));
document.addEventListener("bezel:theme", () => readout.fit());
pwa($("#installBtn"), $("#iosTip"));

const wanted = location.hash.startsWith("#apps/") ? decodeURIComponent(location.hash.slice(6)) : ""; // before select() changes it
const start = stops.findIndex(s => s.label === decodeURIComponent(location.hash.slice(1)));
dial.select(start > 0 ? start : 0);
if (flip) {
  // A visitor first reads what runs here; after a login the links come first.
  apps.start(wanted);
  if (wanted || (start < 1 && !data.map)) flip.show("apps");
  document.querySelectorAll("[data-flip]").forEach(b => b.addEventListener("click", () => flip.turn()));
  flip.hello();
}
setTimeout(checkAll, 500);

// Locking clears the offline copy, so nothing private stays on a shared device.
document.querySelector('form[action="/logout"]')?.addEventListener("submit", () => {
  if (window.caches) caches.keys().then(ks => ks.filter(k => k.startsWith("bezel-")).forEach(k => caches.delete(k)));
});
