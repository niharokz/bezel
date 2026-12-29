// The readout: what the stop under the needle says.
import { $, esc, ICON } from "./util.js";

const host = url => url.replace(/^(https?:\/\/|mailto:)/, "").replace(/\/$/, "");

// The text in the middle of the dial, always small enough for the ring.
export function createReadout(root, inst) {
  const nameEl = $("#name", root), whatEl = $("#what", root), metaEl = $("#meta", root);
  const specsEl = $("#specs", root), actionsEl = $("#actions", root);
  let timer;

  function setMeta(kind, text) {
    metaEl.className = "meta " + (kind || "");
    metaEl.lastElementChild.textContent = text;
  }

  // Everything inside scales from one font size (--rf). Measure at the
  // design size, then shrink until every line sits inside the innermost
  // ring — each line is checked against the circle at its own height, so
  // short lines near the top and bottom don't waste room. When the readout
  // sits beside or below the dial (phones), it isn't fitted.
  function fit() {
    if (getComputedStyle(root).position === "static") { root.style.removeProperty("--rf"); return; }
    if (!inst.clientWidth) return; // the other side is up
    const px = inst.clientWidth, base = px * .0175;
    root.style.setProperty("--rf", base + "px");
    const c = inst.getBoundingClientRect(), cx = c.left + c.width / 2, cy = c.top + c.height / 2;
    const radius = px * ((inst.dataset.rings > 0 ? 147 : 172) / 640);
    let worst = 0;
    const far = r => { if (r.width && r.height) worst = Math.max(worst, ...[[r.left, r.top], [r.right, r.top], [r.left, r.bottom], [r.right, r.bottom]].map(([x, y]) => Math.hypot(x - cx, y - cy))); };
    const text = el => { const rg = document.createRange(); rg.selectNodeContents(el); return rg.getBoundingClientRect(); };
    root.querySelectorAll(".rlogo, .actions").forEach(el => far(el.getBoundingClientRect()));
    root.querySelectorAll(".name, .what:not([hidden]), .meta span, .specs .sys > span").forEach(el => far(text(el)));
    const dts = root.querySelectorAll(".specs dt"), dds = root.querySelectorAll(".specs dd");
    dts.forEach((dt, i) => { const a = dt.getBoundingClientRect(), b = dds[i].getBoundingClientRect(); far({ left: a.left, right: b.right, top: Math.min(a.top, b.top), bottom: Math.max(a.bottom, b.bottom), width: 1, height: 1 }); });
    const s = worst ? Math.min(1, radius / worst) : 1;
    root.style.setProperty("--rf", Math.max(7, base * s).toFixed(2) + "px");
  }
  new ResizeObserver(() => fit()).observe(inst);

  function paintCore(stop, data, sites, offline) {
    root.classList.add("core");
    nameEl.textContent = data.server.name;
    whatEl.textContent = data.server.tagline || "";
    whatEl.hidden = !data.server.tagline || getComputedStyle(root).position !== "static";

    const done = sites.every(s => s.result), up = sites.filter(s => s.result?.ok).length;
    const parts = [];
    if (data.docker) parts.push(`${data.docker.running}/${data.docker.total} running`);
    let kind = "ok";
    if (sites.length) {
      if (!done) { parts.push("checking sites"); kind = "wait"; }
      else { parts.push(`${up}/${sites.length} up`); if (up < sites.length) kind = "bad"; }
    }
    if (data.docker && data.docker.running < data.docker.total && kind === "ok") kind = "warn";
    if (offline) { setMeta("warn", `offline · last update ${data.updated || "?"}`); }
    else setMeta(parts.length ? kind : "", parts.join(" · ") || (data.updated ? `updated ${data.updated}` : ""));

    const lines = (data.lines || []).map(l =>
      `<span><span class="full">${esc(l.value)}</span><span class="short">${esc(l.short || l.value)}</span></span>`).join("");
    const rows = (data.rows || []).map(r => {
      const dot = r.ring >= 0 ? `r${r.ring}` : (r.state || "");
      return `<dt><i class="${dot}"></i>${esc(r.label)}</dt><dd>${esc(r.value)}</dd>`;
    }).join("");
    specsEl.innerHTML = (lines ? `<div class="sys">${lines}</div>` : "") + (rows ? `<dl>${rows}</dl>` : "");
    specsEl.hidden = !lines && !rows;
    actionsEl.innerHTML = "";
  }

  function paintLink(stop) {
    root.classList.remove("core");
    nameEl.textContent = stop.name;
    whatEl.textContent = stop.what || "";
    whatEl.hidden = !stop.what;
    specsEl.hidden = true;
    const h = host(stop.url), r = stop.result;
    if (!stop.watched) setMeta("", h);
    else if (!r) setMeta("wait", h);
    else if (r.ok) setMeta("ok", h + (r.ms ? ` · ${r.ms} ms` : " · up"));
    else setMeta("bad", h + " · no answer");
    const ext = stop.url.startsWith("mailto:") ? "" : ' target="_blank" rel="noopener"';
    actionsEl.innerHTML = `<a class="btn" href="${esc(stop.url)}"${ext}>Open</a>` +
      (stop.watched ? `<button class="ibtn ${r === null ? "spin" : ""}" data-act="recheck" aria-label="Check again" title="Check again">${ICON.refresh}</button>` : "");
  }

  return {
    // paint now (for live updates) or with a short fade (when turning)
    show(stop, data, sites, offline, animate) {
      const draw = () => {
        if (stop.core) paintCore(stop, data, sites, offline); else paintLink(stop);
        fit();
      };
      clearTimeout(timer);
      if (!animate) { draw(); return; }
      [nameEl, whatEl].forEach(e => e.classList.add("out"));
      timer = setTimeout(() => { draw(); [nameEl, whatEl].forEach(e => e.classList.remove("out")); }, 170);
    },
    fit,
  };
}
