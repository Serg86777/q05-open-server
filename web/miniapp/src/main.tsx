import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { MaxUI } from '@maxhub/max-ui';
import '@maxhub/max-ui/dist/styles.css';
import { App } from './App';
import { webApp } from './platform';

const platform = webApp?.platform === 'ios' ? 'ios' : 'android';
try {
  webApp?.ready?.();
  webApp?.expand?.();
} catch {
  /* desktop / broken bridge must not blank the app */
}
const root = document.getElementById('root');
if (root) {
  createRoot(root).render(
    <StrictMode>
      <MaxUI platform={platform} resetBody>
        <App />
      </MaxUI>
    </StrictMode>,
  );
}
