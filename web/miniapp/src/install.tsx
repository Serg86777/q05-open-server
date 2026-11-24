import { useEffect, useState } from 'react';
import { Button, Typography } from '@maxhub/max-ui';

type BeforeInstallPromptEvent = Event & {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
};

function isIOS(): boolean {
  const ua = navigator.userAgent;
  return /iPad|iPhone|iPod/.test(ua) || (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
}

export function InstallGate() {
  const [deferred, setDeferred] = useState<BeforeInstallPromptEvent | null>(null);
  const [busy, setBusy] = useState(false);
  const ios = isIOS();

  useEffect(() => {
    const onPrompt = (event: Event) => {
      event.preventDefault();
      setDeferred(event as BeforeInstallPromptEvent);
    };
    window.addEventListener('beforeinstallprompt', onPrompt);
    return () => window.removeEventListener('beforeinstallprompt', onPrompt);
  }, []);

  async function install() {
    if (!deferred || busy) return;
    setBusy(true);
    try {
      await deferred.prompt();
      await deferred.userChoice;
      setDeferred(null);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="flex min-h-dvh flex-col justify-center gap-4 px-4 py-8">
      <Typography.Text variant="title">Q05</Typography.Text>
      <Typography.Text variant="body">
        Установите приложение на устройство. Регистрация и привязка автомобиля доступны только в установленном приложении.
      </Typography.Text>
      {!ios && deferred && (
        <Button size="large" disabled={busy} onClick={() => void install()}>
          {busy ? 'Установка…' : 'Установить'}
        </Button>
      )}
      {!ios && !deferred && (
        <Typography.Text variant="body" color="secondary">
          Откройте меню браузера ⋮ и выберите «Установить приложение» или «Добавить на главный экран».
        </Typography.Text>
      )}
      {ios && (
        <Typography.Text variant="body" color="secondary">
          В Safari нажмите «Поделиться», затем «На экран „Домой“». После установки откройте ярлык Q05.
        </Typography.Text>
      )}
    </div>
  );
}
