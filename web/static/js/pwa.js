// Makes Bezel installable: registers the service worker and shows an
// Install button where the browser supports it (or a hint on iPhone/iPad).
export function pwa(btn, tip) {
  if ("serviceWorker" in navigator) {
    addEventListener("load", () => navigator.serviceWorker.register("/sw.js", { scope: "/" }).catch(() => {}));
  }
  const standalone = matchMedia("(display-mode: standalone)").matches || navigator.standalone;
  if (standalone || !btn) return;

  let deferred = null;
  addEventListener("beforeinstallprompt", e => { e.preventDefault(); deferred = e; btn.hidden = false; });
  addEventListener("appinstalled", () => { btn.hidden = true; deferred = null; });

  const ios = /iphone|ipad|ipod/i.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  if (ios) btn.hidden = false;

  btn.addEventListener("click", async () => {
    if (deferred) {
      deferred.prompt();
      await deferred.userChoice.catch(() => {});
      deferred = null; btn.hidden = true;
    } else if (ios && tip) {
      tip.hidden = !tip.hidden;
      if (!tip.hidden) setTimeout(() => (tip.hidden = true), 6000);
    }
  });
}
