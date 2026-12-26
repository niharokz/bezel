// The dial: geometry, drawing and turning (click, scroll, drag, swipe).
// It knows nothing about what a stop means; app.js decides that.
import { $$, esc, mod, reduced } from "./util.js";

// All geometry is in viewBox units: the face is 640 wide, centred on 0,0.
const R = { rim: 300, pip: 286, tickOut: 270, tickIn: 263, tickMajor: 256, label: 224, arc: 184, arcText: 191 };
const RING_R = [170, 162, 154];

const P = (deg, r) => { const a = (deg - 90) * Math.PI / 180; return [+(Math.cos(a) * r).toFixed(1), +(Math.sin(a) * r).toFixed(1)]; };
const arcPath = (a0, a1, r) => { const [x0, y0] = P(a0, r), [x1, y1] = P(a1, r); return `M${x0} ${y0} A${r} ${r} 0 ${a1 - a0 > 180 ? 1 : 0} 1 ${x1} ${y1}`; };

/**
 * stops:  [{label, group, core, check}]  (group: index into groups, -1 for the core stop)
 * groups: [{title}]
 * rings:  [{key, pct}]
 * onSelect(i), onTurn() — callbacks
 * active() — false while the other side of the dial is up
 * flip — {move(dx), end(dx)}: a swipe across the middle turns the dial over
 */
export function createDial({ inst, dial, face, stage, stops, groups, rings, onSelect, onTurn, active = () => true, flip }) {
  const N = stops.length, STEP = 360 / N;
  let sel = 0, turn = 0, near = 0;

  // ---- drawing --------------------------------------------------------
  let ticks = "";
  for (let d = 0; d < 360; d += 5) {
    const major = d % 30 === 0, [x0, y0] = P(d, R.tickOut), [x1, y1] = P(d, major ? R.tickMajor : R.tickIn);
    ticks += `<line class="tick ${major ? "major" : ""}" x1="${x0}" y1="${y0}" x2="${x1}" y2="${y1}"/>`;
  }
  let arcs = "", defs = "";
  groups.forEach((g, gi) => {
    const ix = stops.map((s, i) => s.group === gi ? i : -1).filter(i => i >= 0);
    if (!ix.length) return;
    const a0 = ix[0] * STEP - STEP * .35, a1 = ix[ix.length - 1] * STEP + STEP * .35;
    arcs += `<path class="arc ${gi === 0 ? "g0" : ""}" d="${arcPath(a0, a1, R.arc)}"/>`;
    if (g.title) {
      defs += `<path id="gp${gi}" d="${arcPath(a0, a1, R.arcText)}"/>`;
      arcs += `<text class="arcl"><textPath href="#gp${gi}" startOffset="50%" text-anchor="middle">${esc(g.title)}</textPath></text>`;
    }
  });
  const stopSvg = stops.map((s, i) => {
    const a = i * STEP, [px, py] = P(a, R.pip), [lx, ly] = P(a, R.label), [hx, hy] = P(a, (R.pip + R.label) / 2);
    return `<g class="stop ${s.core ? "core" : ""} ${s.watched ? "check" : ""}" data-i="${i}" role="option" aria-label="${esc(s.name || s.label)}">
      <circle class="hit" cx="${hx}" cy="${hy}" r="40"/>
      <circle class="pip" cx="${px}" cy="${py}"/>
      <g class="up"><text x="${lx}" y="${ly}">${esc(s.label)}</text></g>
    </g>`;
  }).join("");
  dial.innerHTML = `<defs>${defs}</defs>${ticks}${arcs}${stopSvg}`;

  face.innerHTML = `
    <circle class="rim" r="${R.rim}"/>
    <g class="point"><path class="needle" d="M-6 ${-R.rim - 13} L6 ${-R.rim - 13} L0 ${-R.rim - 2}Z"/></g>
    <circle class="sun" r="3.5"><title>Time of day</title></circle>
    <line class="sweep" x1="0" y1="${-R.arc}" x2="0" y2="${-R.rim}"/>
    <g transform="rotate(-90)">${rings.slice(0, 3).map((r, i) => `
      <circle class="vtrack" r="${RING_R[i]}"/>
      <circle class="vval r${i}" data-ring="${i}" r="${RING_R[i]}" pathLength="100" stroke-dasharray="0 100"><title>${esc(r.key)}</title></circle>`).join("")}
    </g>`;
  const sunEl = face.querySelector(".sun"), sweepEl = face.querySelector(".sweep");
  const stopEls = $$(".stop", dial);

  function setRings(list) {
    face.querySelectorAll(".vval").forEach(c => {
      const r = list[+c.dataset.ring];
      if (r) c.setAttribute("stroke-dasharray", `${Math.max(0, Math.min(100, r.pct))} 100`);
    });
  }
  setTimeout(() => setRings(rings), 400);

  // Text keeps a readable size in real pixels, whatever the dial's size.
  function fit() {
    const px = inst.clientWidth, k = px / 640;
    inst.classList.toggle("small", px < 480);
    inst.classList.toggle("tiny", px < 360);
    inst.classList.toggle("compact", px < 330);
    dial.style.setProperty("--lf", (Math.max(12, px * .021) / k).toFixed(1));
    dial.style.setProperty("--af", (Math.max(10, px * .016) / k).toFixed(1));
  }
  fit();
  new ResizeObserver(fit).observe(inst);

  // ---- turning --------------------------------------------------------
  const setTurn = deg => { turn = deg; inst.style.setProperty("--t", deg + "deg"); };

  function mark(center) {
    stopEls.forEach(g => {
      const i = +g.dataset.i, d = Math.min(mod(i - center, N), mod(center - i, N));
      g.classList.toggle("sel", d === 0);
      g.classList.toggle("d1", d === 1);
      g.classList.toggle("d2", d === 2);
      g.classList.toggle("far", d > 2);
      g.setAttribute("aria-selected", d === 0);
    });
  }

  function select(i, { spin = true } = {}) {
    i = mod(i, N);
    if (spin) setTurn(turn + (mod(-i * STEP - turn + 180, 360) - 180)); // shortest way round
    sel = near = i;
    mark(i);
    onSelect(i);
  }

  let dragging = false, dragged = false, a0 = 0, t0 = 0, sx = 0, sy = 0, swipe = false, turning = false, wheelAt = 0;
  const centre = () => { const r = inst.getBoundingClientRect(); return [r.left + r.width / 2, r.top + r.height / 2, r.width]; };
  const angle = e => { const [cx, cy] = centre(); return Math.atan2(e.clientY - cy, e.clientX - cx) * 180 / Math.PI; };

  dial.addEventListener("click", e => {
    const g = e.target.closest(".stop");
    if (g && !dragged) { select(+g.dataset.i); onTurn(); }
  });

  addEventListener("wheel", e => {
    if (!active() || e.target.closest(".menu,.panel")) return;
    const d = Math.abs(e.deltaY) > Math.abs(e.deltaX) ? e.deltaY : e.deltaX, now = Date.now();
    if (Math.abs(d) < 3 || now - wheelAt < 150) return;
    wheelAt = now; select(sel + (d > 0 ? 1 : -1)); onTurn();
  }, { passive: true });

  stage.addEventListener("pointerdown", e => {
    if (!active() || !e.isPrimary || e.target.closest("a,button,input")) return;
    const [cx, cy, w] = centre(), dist = Math.hypot(e.clientX - cx, e.clientY - cy);
    sx = e.clientX; sy = e.clientY;
    if (flip && dist < w * .3) { turning = true; return; }          // middle: turn it over like a watch
    if (dist < w * .3 || dist > w * .52) { swipe = true; return; } // middle or readout: swipe to step
    dragging = true; dragged = false; a0 = angle(e); t0 = turn;     // ring: turn it like a knob
  });
  addEventListener("pointermove", e => {
    if (turning) { flip.move(e.clientX - sx); return; }
    if (!dragging) return;
    const d = mod(angle(e) - a0 + 180, 360) - 180;
    if (!dragged && Math.abs(d) > 4) { dragged = true; inst.classList.add("dragging"); }
    if (dragged) { setTurn(t0 + d); const n = mod(Math.round(-turn / STEP), N); if (n !== near) { near = n; mark(n); } }
  });
  addEventListener("pointerup", e => {
    if (turning) { turning = false; flip.end(e.clientX - sx); return; }
    if (swipe) {
      swipe = false;
      const dx = e.clientX - sx, dy = e.clientY - sy;
      if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(dy) * 1.5) { select(sel + (dx < 0 ? 1 : -1)); onTurn(); }
      return;
    }
    if (!dragging) return;
    dragging = false;
    if (dragged) {
      inst.classList.remove("dragging");
      setTurn(Math.round(turn / STEP) * STEP);
      select(near, { spin: false }); onTurn();
      setTimeout(() => (dragged = false), 0);
    }
  });
  addEventListener("pointercancel", () => { if (turning) flip.end(0); dragging = swipe = turning = false; inst.classList.remove("dragging"); });

  return {
    select,
    get sel() { return sel; },
    get count() { return N; },
    setRings,
    stopEl: i => stopEls[i],
    needle: () => face.querySelector(".needle"),
    sweep() { sweepEl.classList.remove("go"); void sweepEl.getBBox(); if (!reduced()) sweepEl.classList.add("go"); },
    sun(fraction) { const [x, y] = P(fraction * 360, R.rim); sunEl.setAttribute("cx", x); sunEl.setAttribute("cy", y); },
  };
}
