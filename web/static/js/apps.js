// The apps side: what each app does, and, after a login, the map of the
// data it reads and writes. Turn to an app to see its data; press a piece of
// data to see every app that uses it. With apps_live a member also sees if an
// app is up, its version and where its code is.
import { $, $$, esc, mod } from "./util.js";
import { createDial } from "./dial.js";

const WORD = { reads: "reads", writes: "writes", both: "reads + writes" };
const COUNT = { writes: n => n === 1 ? "writes" : "write", both: n => n === 1 ? "reads + writes" : "read + write", reads: n => n === 1 ? "reads" : "read" };

const STATE = { up: ["ok", "up"], starting: ["warn", "starting"], sick: ["bad", "not healthy"], down: ["bad", "down"], unknown: ["", "not known"] };

// The other side of the dial: the apps, their state and the data they share.
export function createApps({ data, active, flip, onTurn }) {
  const apps = data.apps, map = data.map, inst = $("#appInst"), body = $("#appsBody"), panel = $("#panel"), mid = $("#appMid"), wires = $("#wires");
  const uses = i => new Map((map?.uses[i] || []).map(u => [u.data, u]));
  const names = new Map((map?.data || []).flatMap(g => g.items).map(d => [d.id, d.name]));
  let live = apps.map(a => a.live); // undefined for a visitor, and for an app that is not in the file
  let picked = null; // the piece of data that was pressed
  body.classList.toggle("mapped", !!map);
  inst.classList.toggle("few", apps.length <= 14);

  if (map) {
    panel.style.setProperty("--rows", names.size + map.data.length * .9 + 1 + (live.some(Boolean) ? 1.6 : 0));
    panel.innerHTML = (live.some(Boolean) ? `<div class="live"></div>` : "") + map.data.map(g => `<h2>${esc(g.title)}</h2><div class="datas">${g.items.map(d =>
      `<button class="data" data-id="${esc(d.id)}" aria-pressed="false"><b>${esc(d.name)}</b><span></span></button>`).join("")}</div>`).join("") +
      `<p class="key"><i class="reads"></i>reads<i class="writes"></i>writes<i class="both"></i>reads + writes</p>`;
    panel.addEventListener("click", e => {
      const b = e.target.closest(".data");
      if (b) { picked = picked === b.dataset.id ? null : b.dataset.id; paint(); onTurn(); }
    });
  }

  const dial = createDial({
    inst, stage: $("#appsSide"), dial: $("#appDial"), face: $("#appFace"),
    stops: apps.map(a => ({ label: a.name, name: a.name, group: -1 })), groups: [], rings: [],
    active, flip, onTurn,
    onSelect: () => { picked = null; paint(); if (active()) remember(); },
  });
  const remember = () => history.replaceState(null, "", "#apps/" + encodeURIComponent(apps[dial.sel].name));

  // One line: up or not, the versions, the pages. Empty when nothing is known of the app.
  function liveLine(l) {
    if (!l) return "";
    const [cls, word] = STATE[l.state] || [], out = [];
    if (word) out.push(`<b class="${cls}"><i></i>${word}</b>`);
    if (l.version) out.push(`<span>${l.phone ? "server " : "version "}${esc(l.version)}</span>`);
    if (l.phone) out.push(`<span>phone app ${esc(l.phone)}</span>`);
    return `<p>${out.join("")}</p>` + (l.links ? `<p>${l.links.map(k => `<a href="${esc(k.url)}" target="_blank" rel="noopener">${esc(k.name)}</a>`).join("")}</p>` : "");
  }

  function paint() {
    const a = apps[dial.sel], mine = uses(dial.sel);
    apps.forEach((_, i) => {
      const how = picked && uses(i).get(picked)?.how, el = dial.stopEl(i);
      el.classList.remove("reads", "writes", "both", "dim");
      if (picked) el.classList.add(how || "dim");
      el.classList.toggle("trouble", !picked && ["sick", "down"].includes(live[i]?.state));
    });
    if (picked) {
      const n = { writes: 0, both: 0, reads: 0 };
      apps.forEach((_, i) => { const u = uses(i).get(picked); if (u) n[u.how]++; });
      mid.innerHTML = `<b>${esc(names.get(picked))}</b>` + Object.keys(n).filter(k => n[k]).map(k => `<em class="${k}">${n[k]} ${COUNT[k](n[k])}</em>`).join("");
    } else {
      mid.innerHTML = `<b>${esc(a.name)}</b><span>${esc(a.short)}</span>` + (map ? `<em>${mine.size} ${mine.size === 1 ? "connection" : "connections"}</em>` : "");
    }
    if (map) {
      const line = picked ? "" : liveLine(live[dial.sel]), box = $(".live", panel);
      if (box && box.dataset.line !== line) { box.innerHTML = line; box.dataset.line = line; } // a link that has the focus keeps it
      $$(".data", panel).forEach(b => {
        const u = picked ? null : mine.get(b.dataset.id), on = b.dataset.id === picked;
        b.className = "data " + (u ? u.how : on ? "on" : "");
        b.setAttribute("aria-pressed", on);
        b.lastElementChild.textContent = u ? WORD[u.how] + (u.note ? " · " + u.note : "") : "";
      });
    } else {
      panel.innerHTML = `<h1>${esc(a.name)}</h1>${a.short ? `<h2>${esc(a.short)}</h2>` : ""}<p>${esc(a.what)}</p>` +
        (live[dial.sel] ? `<div class="live">${liveLine(live[dial.sel])}</div>` : "") +
        (a.source && !live[dial.sel]?.links ? `<a href="${esc(a.source)}" target="_blank" rel="noopener">The source code is public</a>` : "");
    }
    wire();
  }

  // Lines from the needle to what is lit. Beside the dial they swing over,
  // under it they run down between the two columns.
  function wire() {
    if (!map || !body.clientWidth || body.offsetParent === null) return;
    const o = body.getBoundingClientRect(), n = dial.needle().getBoundingClientRect();
    const down = getComputedStyle(inst).getPropertyValue("--p").trim() === "180deg";
    const x0 = (down ? n.left + n.width / 2 : n.right) - o.left, y0 = (down ? n.bottom : n.top + n.height / 2) - o.top;
    wires.setAttribute("viewBox", `0 0 ${o.width} ${o.height}`);
    wires.innerHTML = $$(".data", panel).filter(b => b.className.trim() !== "data").map(b => {
      const r = b.getBoundingClientRect(), y = r.top + r.height / 2 - o.top, left = r.right - o.left < x0;
      const x = (down && left ? r.right : r.left) - o.left, k = (x - x0) / 2;
      const d = down ? `M${x0} ${y0}V${y - 8}Q${x0} ${y} ${x0 + (left ? -8 : 8)} ${y}H${x}` : `M${x0} ${y0}C${x0 + k} ${y0} ${x - k} ${y} ${x} ${y}`;
      return `<path class="${b.className.replace("data", "").trim()}" d="${d}"/>`;
    }).join("");
  }
  new ResizeObserver(wire).observe(body);
  $("#appsSide").addEventListener("scroll", wire, { passive: true }); // the dial stays while the list moves (phone on its side)

  return {
    wire,
    // fresh numbers; without a connection nobody knows what is up
    update(next, offline) {
      live = apps.map((a, i) => {
        const l = next ? next[i]?.live : live[i];
        return l && offline && l.state ? { ...l, state: "unknown" } : l;
      });
      if (live.some(Boolean)) paint();
    },
    shown() { paint(); remember(); },
    start(name) { const i = apps.findIndex(a => a.name === name); dial.select(i > 0 ? i : 0); },
    key(e) {
      const k = e.key;
      if (k === "ArrowRight" || k === "ArrowDown") dial.select(dial.sel + 1);
      else if (k === "ArrowLeft" || k === "ArrowUp") dial.select(dial.sel - 1);
      else if (k === "Home") dial.select(0);
      else if (k === "Escape") { picked = null; paint(); }
      else if (/^[a-z0-9]$/i.test(k)) {
        for (let j = 1; j <= apps.length; j++) {
          const i = mod(dial.sel + j, apps.length);
          if (apps[i].name.toLowerCase().startsWith(k.toLowerCase())) { dial.select(i); return true; }
        }
        return false;
      } else return false;
      return true;
    },
  };
}
