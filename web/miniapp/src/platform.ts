export const telegram = Boolean(window.Telegram?.WebApp?.initData);
export const webApp = telegram ? window.Telegram?.WebApp : window.WebApp;

export function appFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  if (telegram) headers.set('X-Q05-Platform', 'telegram');
  return fetch(input, { ...init, headers });
}
