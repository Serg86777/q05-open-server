import { webApp } from './platform';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { MaxUI } from '@maxhub/max-ui';
import '@maxhub/max-ui/dist/styles.css';
import { App } from './App';

const platform = webApp?.platform === 'ios' ? 'ios' : 'android';
webApp?.ready?.();
webApp?.expand?.();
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
