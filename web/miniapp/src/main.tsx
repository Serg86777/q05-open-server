import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { MaxUI } from '@maxhub/max-ui';
import '@maxhub/max-ui/dist/styles.css';
import { App } from './App';
import { appPlatform, isMessenger, isPWA, loadWebApp, webApp } from './platform';
import { setupPWA } from './pwa';

async function start() {
  await loadWebApp();
  const platform = webApp?.platform === 'ios' ? 'ios' : 'android';
  try {
    webApp?.ready?.();
    webApp?.expand?.();
  } catch {
    /* desktop / broken bridge must not blank the app */
  }
  if (appPlatform === 'web') {
    if (isPWA()) {
      const orientation = screen.orientation as ScreenOrientation &
        { lock?: (type: 'portrait-primary') => Promise<void> };
      void orientation?.lock?.('portrait-primary').catch(() => {
        // Some browsers only honor the orientation declared in the manifest.
      });
    }
    try {
      await setupPWA();
    } catch {
      /* installability still works with a failed update on some browsers */
    }
  }
  const root = document.getElementById('root');
  if (root) {
    createRoot(root).render(
      <StrictMode>
        <MaxUI platform={platform} resetBody={isMessenger}>
          <App />
        </MaxUI>
      </StrictMode>,
    );
  }
}

void start();
