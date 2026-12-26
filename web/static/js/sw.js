// Bezel service worker. Makes the app installable and lets it open offline
// with the last numbers it saw. __VERSION__ is filled in by the server, so a
// new release replaces the old cache.
const CACHE = "bezel-__VERSION__";
const V = "?v=__VERSION__";
const SHELL = [
  "/static/css/themes.css" + V, "/static/css/bezel.css" + V,
  "/static/js/theme.js" + V, "/static/js/app.js" + V, "/static/js/util.js" + V,
  "/static/js/dial.js" + V, "/static/js/readout.js" + V, "/static/js/checks.js" + V,
  "/static/js/ui.js" + V, "/static/js/apps.js" + V, "/static/js/flip.js" + V, "/static/js/pwa.js" + V,
  "/icons/icon-192.png" + V, "/icons/icon-512.png" + V, "/manifest.webmanifest",
];

self.addEventListener("install", e => {
  e.waitUntil(caches.open(CACHE).then(c => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", e => {
  e.waitUntil(caches.keys()
    .then(keys => Promise.all(keys.filter(k => k.startsWith("bezel-") && k !== CACHE).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});

self.addEventListener("fetch", e => {
  const req = e.request, url = new URL(req.url);
  if (req.method !== "GET" || url.origin !== location.origin) return; // never touch link checks
  if (url.pathname === "/login" || url.pathname === "/logout") return;

  if (req.mode === "navigate") {
    e.respondWith(fetch(req).then(res => {
      if (res.ok && !res.redirected && url.pathname === "/") caches.open(CACHE).then(c => c.put("/", res.clone()));
      return res;
    }).catch(() => caches.match("/").then(r => r || new Response("Offline", { status: 503 }))));
    return;
  }

  if (url.pathname === "/api/status") {
    e.respondWith(fetch(req).then(res => {
      if (res.ok) caches.open(CACHE).then(c => c.put("/api/status", res.clone()));
      return res;
    }).catch(() => caches.match("/api/status").then(r => {
      if (!r) return new Response('{"error":"offline"}', { status: 503, headers: { "Content-Type": "application/json" } });
      const h = new Headers(r.headers); h.set("X-Bezel-Offline", "1");
      return r.blob().then(b => new Response(b, { status: 200, headers: h }));
    })));
    return;
  }

  if (url.pathname.startsWith("/static/") || url.pathname.startsWith("/icons/")) {
    e.respondWith(caches.match(req).then(hit => hit || fetch(req).then(res => {
      if (res.ok) caches.open(CACHE).then(c => c.put(req, res.clone()));
      return res;
    })));
  }
});
