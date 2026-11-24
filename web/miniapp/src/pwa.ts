/** Register SW and keep the installed PWA on the latest build. */
export async function setupPWA(): Promise<void> {
  if (!('serviceWorker' in navigator)) return;

  let refreshing = false;
  navigator.serviceWorker.addEventListener('controllerchange', () => {
    if (refreshing) return;
    refreshing = true;
    location.reload();
  });

  const registration = await navigator.serviceWorker.register('/app/sw.js', { scope: '/app/' });

  const askUpdate = () => {
    void registration.update().catch(() => {
      /* offline / transient */
    });
  };

  askUpdate();
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') askUpdate();
  });
  window.addEventListener('focus', askUpdate);
  // Browsers often check SW only once a day; poke hourly while the app stays open.
  window.setInterval(askUpdate, 60 * 60 * 1000);

  if (registration.waiting) {
    registration.waiting.postMessage('skipWaiting');
  }
  registration.addEventListener('updatefound', () => {
    const worker = registration.installing;
    if (!worker) return;
    worker.addEventListener('statechange', () => {
      if (worker.state === 'installed' && navigator.serviceWorker.controller) {
        worker.postMessage('skipWaiting');
      }
    });
  });
}
