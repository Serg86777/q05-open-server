/* Q05 mini-app service worker — installability + network-first updates */
const CACHE = 'q05-shell-v3';

self.addEventListener('install', (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((key) => key !== CACHE).map((key) => caches.delete(key))),
    ).then(() => self.clients.claim()),
  );
});

self.addEventListener('message', (event) => {
  if (event.data === 'skipWaiting') self.skipWaiting();
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (event.request.method !== 'GET' || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith('/app/api/') || url.pathname.startsWith('/app/web/') || url.pathname === '/app/auth') {
    return;
  }
  if (!url.pathname.startsWith('/app')) return;

  // HTML / navigation: always network, never serve a stale shell.
  const accept = event.request.headers.get('accept') || '';
  if (event.request.mode === 'navigate' || url.pathname === '/app/' || url.pathname === '/app/index.html' || accept.includes('text/html')) {
    event.respondWith(fetch(event.request).catch(() => caches.match('/app/')));
    return;
  }

  // Assets: network-first, cache only as offline fallback.
  event.respondWith(
    fetch(event.request)
      .then((res) => {
        if (res.ok) {
          const copy = res.clone();
          void caches.open(CACHE).then((cache) => cache.put(event.request, copy));
        }
        return res;
      })
      .catch(() => caches.match(event.request)),
  );
});

self.addEventListener('push', (event) => {
  let message;
  try { message = event.data?.json(); } catch { return; }
  if (!message || typeof message.title !== 'string') return;
  event.waitUntil(self.registration.showNotification(message.title, {
    body: message.body,
    icon: '/app/icon-192.png',
  }));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  event.waitUntil((async () => {
    const windows = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    const view = windows.find((client) => new URL(client.url).pathname.startsWith('/app/'));
    if (view) await view.focus();
    else await self.clients.openWindow('/app/');
  })());
});
