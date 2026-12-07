import { useEffect, useState } from 'react';
import { Button } from '@maxhub/max-ui';
import { appFetch, isPWA } from './platform';

type PushStatus = { public_key: string; enabled: boolean };
const headers = { 'Content-Type': 'application/json' };

function supported() {
  return isPWA() && 'Notification' in window && 'PushManager' in window && 'serviceWorker' in navigator;
}

async function checked(response: Response) {
  if (!response.ok) throw new Error(await response.text() || 'Не удалось сохранить настройку.');
  return response;
}

function keyBytes(value: string) {
  const base64 = value.replaceAll('-', '+').replaceAll('_', '/').padEnd(Math.ceil(value.length / 4) * 4, '=');
  return Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
}

export function PushSettings() {
  const [status, setStatus] = useState<PushStatus>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState('');
  useEffect(() => {
    let alive = true;
    if (supported()) {
      void appFetch('/app/api/push').then(checked).then((r) => r.json()).then((data: PushStatus) => {
        if (alive) setStatus(data);
      }).catch(() => { if (alive) setNotice('Настройки уведомлений недоступны.'); });
    }
    return () => { alive = false; };
  }, []);

  async function toggle() {
    if (!status || busy) return;
    setBusy(true);
    setNotice('');
    try {
      if (!status.enabled) {
        if (await Notification.requestPermission() !== 'granted') {
          throw new Error('Разрешите уведомления для Q05 в настройках телефона.');
        }
        const worker = await navigator.serviceWorker.ready;
        const sub = await worker.pushManager.getSubscription() ??
          await worker.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(status.public_key) });
        await checked(await appFetch('/app/api/push', { method: 'POST', headers, body: JSON.stringify(sub.toJSON()) }));
      } else {
        await checked(await appFetch('/app/api/push', { method: 'DELETE' }));
        setStatus({ ...status, enabled: false });
        const worker = await navigator.serviceWorker.getRegistration('/app/');
        const sub = await worker?.pushManager.getSubscription();
        await sub?.unsubscribe();
      }
      setStatus({ ...status, enabled: !status.enabled });
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'Не удалось изменить уведомления.');
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="account-block">
      <strong>Уведомления</strong>
      {supported() ? (
        <Button stretched disabled={!status || busy} onClick={() => void toggle()}>
          {status?.enabled ? 'Отключить пуш-уведомления' : 'Разрешить пуш-уведомления'}
        </Button>
      ) : <p>Откройте Q05 с домашнего экрана на телефоне с поддержкой Web Push.</p>}
      <p>Уведомления о прогреве пока недоступны: проверяем, какие события присылает машина.</p>
      <label><input type="checkbox" disabled /> Прогрев завершился по таймеру</label>
      <label><input type="checkbox" disabled /> Прогрев начался по расписанию</label>
      {notice && <p role="status">{notice}</p>}
    </section>
  );
}

export async function watchOnline(carID: string) {
  if (!supported() || Notification.permission !== 'granted') {
    throw new Error('Сначала разрешите пуш-уведомления в аккаунте.');
  }
  const response = await checked(await appFetch('/app/api/push/online', {
    method: 'POST', headers, body: JSON.stringify({ car_id: carID }),
  }));
  const state = await response.json() as { already_online?: boolean };
  return state.already_online ? 'Машина уже в сети.' : 'Уведомим, когда машина появится в сети. Запрос действует 24 часа.';
}
