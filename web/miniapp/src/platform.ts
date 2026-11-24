export type AppPlatform = 'max' | 'telegram' | 'web';

function isTelegramLaunch(): boolean {
  const query = new URLSearchParams(location.search);
  for (const params of [new URLSearchParams(location.hash.slice(1)), query]) {
    if (params.has('tgWebAppData') || params.has('tgWebAppPlatform')) return true;
    if (params.has('WebAppData') || params.has('WebAppPlatform')) return false;
  }
  return query.get('platform') === 'telegram' || Boolean(window.Telegram?.WebApp);
}

function isMaxLaunch(): boolean {
  const query = new URLSearchParams(location.search);
  for (const params of [new URLSearchParams(location.hash.slice(1)), query]) {
    if (params.has('WebAppData') || params.has('WebAppPlatform')) return true;
  }
  if (query.get('platform') === 'max') return true;
  // Injected MAX bridge (even before initData arrives) must not fall through to web.
  return Boolean(window.WebApp?.initDataManager) || typeof window.WebApp?.initData === 'string';
}

function detectPlatform(): AppPlatform {
  if (isTelegramLaunch()) return 'telegram';
  if (isMaxLaunch()) return 'max';
  return 'web';
}

export let appPlatform: AppPlatform = detectPlatform();
export let isMessenger = appPlatform !== 'web';

const bridge = () => (appPlatform === 'telegram' ? window.Telegram?.WebApp : window.WebApp);
export let webApp = isMessenger ? bridge() : undefined;

export function isPWA(): boolean {
  if (typeof window === 'undefined') return false;
  const modes = ['standalone', 'fullscreen', 'minimal-ui'] as const;
  for (const mode of modes) {
    try {
      if (window.matchMedia(`(display-mode: ${mode})`).matches) return true;
    } catch {
      /* ignore */
    }
  }
  return (window.navigator as Navigator & { standalone?: boolean }).standalone === true;
}

export async function loadWebApp(): Promise<void> {
  if (appPlatform === 'web') {
    webApp = undefined;
    return;
  }
  if (webApp?.initData) return;
  await new Promise<void>((resolve) => {
    const script = document.createElement('script');
    script.src =
      appPlatform === 'telegram'
        ? 'https://telegram.org/js/telegram-web-app.js'
        : 'https://st.max.ru/js/max-web-app.js';
    script.onload = script.onerror = () => resolve();
    document.head.appendChild(script);
  });
  webApp = bridge();
  // Re-check after SDK load in case the host filled initData.
  if (appPlatform === 'max' && !webApp && window.Telegram?.WebApp?.initData) {
    appPlatform = 'telegram';
    isMessenger = true;
    webApp = window.Telegram.WebApp;
  }
}

type WebProofProvider = () => Promise<{ challenge: string; sig: string } | null>;

let webProof: WebProofProvider | null = null;

export function setWebProofProvider(provider: WebProofProvider | null) {
  webProof = provider;
}

export async function appFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers);
  if (appPlatform === 'telegram') headers.set('X-Q05-Platform', 'telegram');
  else if (appPlatform === 'web') {
    headers.set('X-Q05-Platform', 'web');
    if (webProof) {
      const proof = await webProof();
      if (proof) {
        headers.set('X-Q05-Web-Challenge', proof.challenge);
        headers.set('X-Q05-Web-Sig', proof.sig);
      }
    }
  }
  return fetch(input, { ...init, headers, credentials: init.credentials ?? 'same-origin' });
}
