function maxBridge(): MaxWebApp | undefined {
  const app = window.WebApp;
  // MAX SDK owns window.WebApp and exposes initDataManager; Telegram uses window.Telegram.WebApp.
  if (app && ('initDataManager' in app || typeof (app as { initData?: unknown }).initData === 'string')) {
    return app;
  }
  return undefined;
}

const max = maxBridge();
const tg = window.Telegram?.WebApp;
export const telegram = !max && Boolean(tg?.initData);
export const webApp = telegram ? tg : max ?? window.WebApp;

export function appFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  if (telegram) headers.set('X-Q05-Platform', 'telegram');
  return fetch(input, { ...init, headers });
}
