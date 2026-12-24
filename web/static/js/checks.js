// Checks a link straight from the visitor's browser. A no-cors request gets
// an opaque reply, which still proves the site answered; a network error or
// a 6 s timeout means it didn't. Some sites block this (a strict
// Cross-Origin-Resource-Policy); app.js then falls back to the server's probe.
export async function probe(url) {
  const t0 = performance.now(), ctl = new AbortController(), to = setTimeout(() => ctl.abort(), 6000);
  try {
    await fetch(url + (url.includes("?") ? "&" : "?") + "_=" + Date.now(), { mode: "no-cors", cache: "no-store", signal: ctl.signal });
    return { ok: true, ms: Math.round(performance.now() - t0) };
  } catch {
    return { ok: false };
  } finally {
    clearTimeout(to);
  }
}
