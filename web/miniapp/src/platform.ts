function isTelegramLaunch(): boolean {
  const query = new URLSearchParams(location.search);
  for (const params of [new URLSearchParams(location.hash.slice(1)), query]) {
    if (params.has('tgWebAppData') || params.has('tgWebAppPlatform')) return true;
    if (params.has('WebAppData') || params.has('WebAppPlatform')) return false;
  }
  return query.get('platform') === 'telegram' || Boolean(window.Telegram?.WebApp?.initData);
}

const telegram = isTelegramLaunch();
const bridge = () => telegram ? window.Telegram?.WebApp : window.WebApp;
export let webApp = bridge();

export async function loadWebApp(): Promise<void> {
  if (webApp?.initData) return;
  await new Promise<void>((resolve) => {
    const script = document.createElement('script');
    script.src = telegram
      ? 'https://telegram.org/js/telegram-web-app.js'
      : 'https://st.max.ru/js/max-web-app.js';
    script.onload = script.onerror = () => resolve();
    document.head.appendChild(script);
  });
  webApp = bridge();
}

export function appFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  if (telegram) headers.set('X-Q05-Platform', 'telegram');
  return fetch(input, { ...init, headers });
}
