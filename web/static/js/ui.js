// Top-bar bits: the clock and the theme menu.
import { $, esc } from "./util.js";

export function clock(el, { timezone, label, format }, onTick) {
  const opts = { hour: "2-digit", minute: "2-digit", hour12: format === "12h" };
  if (timezone) opts.timeZone = timezone;
  const fmt = new Intl.DateTimeFormat("en-GB", opts);
  const fmt24 = new Intl.DateTimeFormat("en-GB", { ...opts, hour12: false });
  const tick = () => {
    const now = new Date();
    el.innerHTML = esc(fmt.format(now)) + (label ? ` <span class="tz">${esc(label)}</span>` : "");
    const [h, m] = fmt24.format(now).split(":").map(Number);
    onTick?.((h + m / 60) / 24);
  };
  tick();
  setInterval(tick, 20000);
}

export function themeMenu(btn, menu) {
  const T = window.BezelTheme;
  if (!T || !btn || !menu) return;
  const item = (id, name, note) => `<button role="menuitemradio" data-theme-pick="${id}" aria-checked="false">
      <span class="swatch ${id === "auto" ? "auto" : ""}" ${id === "auto" ? "" : `data-theme="${id}"`}></span>${esc(name)}${note ? `<small>${esc(note)}</small>` : ""}</button>`;
  menu.innerHTML =
    item("auto", "Auto", "follows device") +
    `<h6>Dark</h6>` + T.THEMES.dark.map(([id, n]) => item(id, n)).join("") +
    `<h6>Light</h6>` + T.THEMES.light.map(([id, n]) => item(id, n)).join("");

  const sync = () => menu.querySelectorAll("[data-theme-pick]").forEach(b => b.setAttribute("aria-checked", b.dataset.themePick === T.choice()));
  const open = on => { menu.hidden = !on; btn.setAttribute("aria-expanded", on); if (on) { sync(); menu.querySelector('[aria-checked="true"]')?.focus(); } };
  btn.addEventListener("click", e => { e.stopPropagation(); open(menu.hidden); });
  menu.addEventListener("click", e => {
    const b = e.target.closest("[data-theme-pick]");
    if (b) { T.set(b.dataset.themePick); sync(); }
  });
  document.addEventListener("click", e => { if (!menu.hidden && !menu.contains(e.target)) open(false); });
  document.addEventListener("keydown", e => {
    if (menu.hidden) return;
    if (e.key === "Escape") { open(false); btn.focus(); e.stopPropagation(); }
    const items = [...menu.querySelectorAll("[data-theme-pick]")], i = items.indexOf(document.activeElement);
    if (e.key === "ArrowDown") { items[(i + 1) % items.length].focus(); e.preventDefault(); }
    if (e.key === "ArrowUp") { items[(i - 1 + items.length) % items.length].focus(); e.preventDefault(); }
  }, true);
  return { cycle() { const all = ["auto", ...T.THEMES.dark.map(t => t[0]), ...T.THEMES.light.map(t => t[0])]; T.set(all[(all.indexOf(T.choice()) + 1) % all.length]); } };
}
