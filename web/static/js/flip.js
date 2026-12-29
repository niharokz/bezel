// Turns the dial over like a pocket watch: the crown, the key f, or a swipe
// across the middle, which it follows. Only the instrument turns; what is
// written beside it fades.
import { $, reduced } from "./util.js";

// Turns the dial over: by swipe, by key and with a small tilt at the first visit.
export function createFlip({ links, apps, onSide, onRest }) {
  let side = "links", busy = false, held = 0;
  const el = s => (s === "links" ? links : apps), inst = s => $(".instrument", el(s));
  const other = () => (side === "links" ? "apps" : "links");
  const pose = (dx, deg) => `translateX(${dx}px) perspective(1400px) rotateY(${deg}deg)`;

  function show(s) {
    side = s;
    links.hidden = s !== "links"; apps.hidden = s !== "apps";
    onSide(s);
  }
  const rest = () => [links, apps].forEach(x => { x.classList.remove("turning", "unwired"); $(".instrument", x).style.transform = ""; });
  const middle = s => { const r = inst(s).getBoundingClientRect(); return r.left + r.width / 2; };

  // from: how far it is turned already, in degrees; it goes on the same way.
  async function turn(from = 0) {
    if (busy) return;
    if (reduced()) { rest(); show(other()); return; }
    busy = true;
    const way = from < 0 ? -1 : 1, out = inst(side);
    try {
      el(side).classList.add("turning", "unwired");
      await out.animate([{ transform: pose(0, from) }, { transform: pose(0, 90 * way) }],
        { duration: 260 * (1 - Math.abs(from) / 90) + 1, easing: "ease-in" }).finished;
      out.style.transform = "";
      const x = middle(side);
      show(other());
      const into = inst(side);
      el(side).classList.add("turning", "unwired");
      const dx = x - middle(side); // the two dials may stand at different places
      requestAnimationFrame(() => el(side).classList.remove("turning"));
      await into.animate([{ transform: pose(dx, -90 * way) }, { transform: pose(0, 0) }],
        { duration: 420, easing: "cubic-bezier(.2,.8,.2,1)" }).finished;
    } finally {
      rest(); busy = false; onRest(side); // lines are measured when the dial stands still
    }
  }

  const angle = dx => Math.max(-85, Math.min(85, dx / inst(side).clientWidth * 150));
  return {
    get side() { return side; },
    show, turn: () => turn(),
    move(dx) {
      if (busy || reduced()) return;
      el(side).classList.add("unwired");
      held = Math.abs(dx) < 6 ? 0 : angle(dx);
      inst(side).style.transform = held ? pose(0, held) : "";
    },
    end(dx) {
      if (busy) return;
      const a = dx ? angle(dx) : 0, i = inst(side);
      held = 0;
      if (Math.abs(a) > 38) { i.style.transform = ""; turn(a); return; }
      i.style.transform = "";
      el(side).classList.remove("unwired");
      if (a && !reduced()) i.animate([{ transform: pose(0, a) }, { transform: pose(0, 0) }], { duration: 300, easing: "ease-out" });
    },
    // the first visit: a small tilt shows that there is another side
    hello() {
      try { if (localStorage.getItem("bezel-turned")) return; localStorage.setItem("bezel-turned", "1"); } catch { return; }
      if (reduced()) return;
      setTimeout(() => { if (!busy) inst(side).animate([{ transform: pose(0, 0) }, { transform: pose(0, 32), offset: .45 }, { transform: pose(0, 0) }], { duration: 1300, easing: "ease-in-out" }); }, 1200);
    },
  };
}
