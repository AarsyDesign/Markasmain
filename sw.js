// Service worker Markas Main: shell + aset statis saja.
// State game, API, dan data user tidak pernah di-cache.
const CACHE = "markas-main-shell-v3";
const SHELL = ["/", "/manifest.webmanifest", "/logo-markas-main-192.png", "/logo-markas-main.png", "/atlas.png", "/skill-icons.webp"];
const NEVER_CACHE = ["/state", "/events", "/input", "/join", "/rejoin", "/social", "/replay", "/health", "/room", "/match", "/username", "/api/", "/chat", "/ping", "/command", "/upgrade", "/report", "/mapdata"];

self.addEventListener("install", (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener("activate", (e) => {
  e.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (e) => {
  const url = new URL(e.request.url);
  if (url.origin !== self.location.origin) return;
  if (e.request.method !== "GET" || NEVER_CACHE.some((p) => url.pathname.startsWith(p))) return;
  if (e.request.mode === "navigate" || url.pathname.endsWith(".html")) {
    // HTML network-first supaya update langsung terasa; cache hanya cadangan offline.
    e.respondWith(fetch(e.request).then((r) => {
      if (r.ok) {
        const copy = r.clone();
        caches.open(CACHE).then((c) => c.put(e.request, copy));
      }
      return r;
    }).catch(() => caches.match(e.request).then((hit) => hit || caches.match("/"))));
    return;
  }
  e.respondWith(caches.match(e.request).then((hit) => hit || fetch(e.request).then((r) => {
    if (r.ok && /\.(png|jpg|webp|ico|webmanifest)$/.test(url.pathname)) {
      const copy = r.clone();
      caches.open(CACHE).then((c) => c.put(e.request, copy));
    }
    return r;
  })));
});
