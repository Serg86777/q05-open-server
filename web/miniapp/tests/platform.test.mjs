import assert from 'node:assert/strict';
import test from 'node:test';

const cases = [
  ['Telegram button', '?platform=telegram', 'telegram'],
  ['Telegram legacy link', '#tgWebAppData=signed', 'telegram'],
  ['MAX button', '#WebAppData=signed', 'max'],
];

for (const [name, launch, host] of cases) {
  test(name, async (t) => {
    const tg = host === 'telegram';
    globalThis.location = new URL('https://example.test/app/' + launch);
    globalThis.window = { WebApp: { initData: '', initDataManager: {} }, matchMedia: () => ({ matches: false }) };
    const sdk = { initData: host + '-data' };
    const scripts = [];
    globalThis.document = {
      createElement: () => ({}),
      head: { appendChild(script) {
        scripts.push(script.src);
        if (tg) window.Telegram = { WebApp: sdk };
        else window.WebApp = sdk;
        script.onload();
      } },
    };
    t.after(() => {
      delete globalThis.window;
      delete globalThis.document;
      delete globalThis.location;
    });
    const platform = await import('../src/platform.ts?case=' + encodeURIComponent(name));
    await platform.loadWebApp();
    assert.deepEqual(scripts, [tg ? 'https://telegram.org/js/telegram-web-app.js' : 'https://st.max.ru/js/max-web-app.js']);
    assert.equal(platform.webApp, sdk);
    assert.equal(platform.appPlatform, tg ? 'telegram' : 'max');
    assert.equal(platform.isMessenger, true);
    const fetch = t.mock.method(globalThis, 'fetch', async () => new Response());
    await platform.appFetch('/app/auth', { method: 'POST', body: platform.webApp.initData });
    const [, request] = fetch.mock.calls[0].arguments;
    assert.equal(request.headers.get('X-Q05-Platform'), tg ? 'telegram' : null);
    assert.equal(request.body, sdk.initData);
  });
}

test('web platform skips messenger SDK and sets header', async (t) => {
  globalThis.location = new URL('https://example.test/app/');
  globalThis.window = {
    matchMedia: () => ({ matches: false }),
    navigator: { standalone: false },
  };
  const scripts = [];
  globalThis.document = {
    createElement: () => ({}),
    head: { appendChild(script) { scripts.push(script.src); script.onload?.(); } },
  };
  t.after(() => {
    delete globalThis.window;
    delete globalThis.document;
    delete globalThis.location;
  });
  const platform = await import('../src/platform.ts?case=web');
  await platform.loadWebApp();
  assert.deepEqual(scripts, []);
  assert.equal(platform.appPlatform, 'web');
  assert.equal(platform.isMessenger, false);
  assert.equal(platform.isPWA(), false);
  const fetch = t.mock.method(globalThis, 'fetch', async () => new Response());
  await platform.appFetch('/app/api/cars');
  const [, request] = fetch.mock.calls[0].arguments;
  assert.equal(request.headers.get('X-Q05-Platform'), 'web');
});

test('isPWA detects standalone display mode', async (t) => {
  globalThis.location = new URL('https://example.test/app/?pwa=1');
  globalThis.window = {
    matchMedia: (q) => ({ matches: String(q).includes('standalone') }),
    navigator: {},
  };
  globalThis.document = { createElement: () => ({}), head: { appendChild() {} } };
  t.after(() => {
    delete globalThis.window;
    delete globalThis.document;
    delete globalThis.location;
  });
  const platform = await import('../src/platform.ts?case=pwa');
  assert.equal(platform.isPWA(), true);
});
