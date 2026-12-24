/* Bezel theme loader. Runs before the page paints (a plain, blocking
 * script in <head>) so there is never a flash of the wrong theme.
 * <html data-themes='{"default":"auto","dark":"nimory","light":"paper"}'>
 * carries the defaults from config.yml; a visitor's pick is remembered. */
(function () {
  var THEMES = {
    dark:  [["nimory", "Nimory"], ["amoled", "AMOLED"], ["midnight", "Midnight"], ["ember", "Ember"], ["nord", "Nord"]],
    light: [["paper", "Paper"], ["gold", "Gold"], ["frost", "Frost"]]
  };
  var names = THEMES.dark.concat(THEMES.light).map(function (t) { return t[0]; });
  var html = document.documentElement;
  var cfg = {};
  try { cfg = JSON.parse(html.getAttribute("data-themes") || "{}"); } catch (e) {}
  var def = cfg["default"] || "auto", dark = cfg.dark || "nimory", light = cfg.light || "paper";
  var mq = window.matchMedia("(prefers-color-scheme: light)");

  function stored() { try { return localStorage.getItem("bezel-theme"); } catch (e) { return null; } }
  function choice() { var s = stored(); return s && (s === "auto" || names.indexOf(s) >= 0) ? s : def; }
  function resolve(c) { return c === "auto" ? (mq.matches ? light : dark) : c; }
  function apply() {
    var c = choice();
    html.setAttribute("data-theme", resolve(c));
    html.setAttribute("data-theme-choice", c);
    var meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
      var bg = getComputedStyle(html).getPropertyValue("--bg").trim();
      if (bg) meta.setAttribute("content", bg);
    }
  }
  window.BezelTheme = {
    THEMES: THEMES,
    choice: choice,
    set: function (c) {
      try { localStorage.setItem("bezel-theme", c); } catch (e) {}
      apply();
      document.dispatchEvent(new CustomEvent("bezel:theme"));
    }
  };
  apply();
  if (mq.addEventListener) mq.addEventListener("change", function () { if (choice() === "auto") apply(); });
})();
