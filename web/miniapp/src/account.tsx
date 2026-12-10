import { PushSettings } from './push';
import { useEffect, useRef, useState, type PointerEvent } from 'react';
import { createPortal } from 'react-dom';
import { Button, Typography } from '@maxhub/max-ui';
import { overlayRoot } from './menu';
import { appFetch, appPlatform, webApp } from './platform';
import { bioSupported, clearBiometrics, registerBiometrics } from './webauthn';

export type AccountCar = { car_id: string; model: string; title?: string; role?: string };

const titleChar = /^[\p{Script=Cyrillic}A-Za-z0-9]$/u;

export function titleOK(value: string) {
  const chars = [...value];
  return chars.length >= 1 && chars.length <= 10 && chars.every((char) => titleChar.test(char));
}

function keepTitle(value: string) {
  return [...value].filter((char) => titleChar.test(char)).slice(0, 10).join('');
}

function shownCar(car: AccountCar) {
  if (car.title) return car.title;
  return car.model ? car.model.toUpperCase() : 'Автомобиль';
}

const skips = [
  { sec: 0, label: 'каждый вход' },
  { sec: 3600, label: '1 час' },
  { sec: 43200, label: '12 часов' },
  { sec: 86400, label: 'сутки' },
  { sec: 259200, label: '3 суток' },
  { sec: 604800, label: 'неделя' },
];

export function deviceID() {
  const key = 'q05-device';
  const saved = localStorage.getItem(key) ?? '';
  if (/^[A-Za-z0-9_-]{8,64}$/.test(saved)) return saved;
  const next = crypto.randomUUID().replace(/-/g, '');
  localStorage.setItem(key, next);
  return next;
}

export function accountHeaders(): HeadersInit {
  const headers: Record<string, string> = { 'X-Q05-Device': deviceID() };
  const grant = localStorage.getItem('q05-grant');
  if (grant) headers['X-Q05-Grant'] = grant;
  return headers;
}

export function buzz(kind: 'key' | 'ok' | 'bad') {
  const haptic = webApp?.HapticFeedback;
  try {
    if (kind === 'ok') haptic?.notificationOccurred?.('success');
    else if (kind === 'bad') haptic?.notificationOccurred?.('error');
    else haptic?.impactOccurred('light');
  } catch {
    /* desktop has no haptics */
  }
}

export function LockGate({
  name,
  id,
  lockFor,
  bio,
  onSubmit,
  onBio,
}: {
  name: string;
  id: string;
  lockFor: number;
  bio?: boolean;
  onSubmit: (pin: string) => Promise<{ ok: boolean; lock_for: number }>;
  onBio?: () => Promise<{ ok: boolean; lock_for: number }>;
}) {
  const [digits, setDigits] = useState('');
  const [until, setUntil] = useState(0);
  const [now, setNow] = useState(() => Date.now());
  const [shake, setShake] = useState(false);
  const [busy, setBusy] = useState(false);
  const triedBio = useRef(false);
  const showBio = Boolean(bio && onBio && bioSupported());

  useEffect(() => {
    if (lockFor > 0) setUntil(Date.now() + lockFor * 1000);
  }, [lockFor]);

  useEffect(() => {
    if (until <= Date.now()) return;
    const timer = window.setInterval(() => setNow(Date.now()), 250);
    return () => window.clearInterval(timer);
  }, [until]);

  const left = Math.max(0, Math.ceil((until - now) / 1000));

  async function submit(pin: string) {
    setBusy(true);
    try {
      const result = await onSubmit(pin);
      if (result.ok) {
        buzz('ok');
        return;
      }
      buzz('bad');
      setDigits('');
      setShake(true);
      window.setTimeout(() => setShake(false), 420);
      if (result.lock_for > 0) setUntil(Date.now() + result.lock_for * 1000);
    } finally {
      setBusy(false);
    }
  }

  async function runBio() {
    if (!onBio || left > 0 || busy) return;
    setBusy(true);
    try {
      const result = await onBio();
      if (result.ok) {
        buzz('ok');
        return;
      }
      buzz('bad');
      if (result.lock_for > 0) setUntil(Date.now() + result.lock_for * 1000);
    } finally {
      setBusy(false);
    }
  }

  useEffect(() => {
    if (!showBio || triedBio.current || left > 0) return;
    triedBio.current = true;
    void runBio();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [showBio, left]);

  function press(digit: string) {
    if (left > 0 || busy || digits.length >= 4) return;
    const next = digits + digit;
    setDigits(next);
    buzz('key');
    if (next.length === 4) void submit(next);
  }

  return (
    <PinScreen
      title={name || 'Аккаунт'}
      hint={`ID ${id}`}
      digits={digits}
      shake={shake}
      wait={left > 0 ? `Повтор через ${formatWait(left)}` : ''}
      bioLabel={showBio && left <= 0 ? 'Face ID / отпечаток' : ''}
      onBio={showBio ? () => void runBio() : undefined}
      onDigit={press}
      onBack={() => setDigits((value) => value.slice(0, -1))}
    />
  );
}

export function AccountSheet({
  name,
  id,
  cars,
  pinOn,
  skip,
  bio,
  preview,
  canAddCar = false,
  onClose,
  onAddCar,
  onChanged,
  onRemove,
  onRename,
}: {
  name: string;
  id: string;
  cars: AccountCar[];
  pinOn: boolean;
  skip: number;
  bio?: boolean;
  preview: boolean;
  canAddCar?: boolean;
  onClose: () => void;
  onAddCar?: () => void;
  onChanged: (next?: { pinOn?: boolean; skip?: number; bio?: boolean }) => void;
  onRemove: (carID: string) => void;
  onRename: (carID: string, title: string) => void;
}) {
  const [listOpen, setListOpen] = useState(false);
  const [picked, setPicked] = useState(cars[0]?.car_id ?? '');
  const [confirm, setConfirm] = useState(false);
  const [setting, setSetting] = useState(false);
  const [digits, setDigits] = useState('');
  const [notice, setNotice] = useState('');
  const [shareQR, setShareQR] = useState<{ car: string; png: string }>();
  const [sharing, setSharing] = useState(false);
  const [draft, setDraft] = useState('');
  const [bioOn, setBioOn] = useState(Boolean(bio));
  const [bioBusy, setBioBusy] = useState(false);
  const [bioPin, setBioPin] = useState(false);
  const [bioDigits, setBioDigits] = useState('');
  const [bioShake, setBioShake] = useState(false);
  const current = cars.find((car) => car.car_id === picked) ?? cars[0];
  async function share(revoke = false) {
    if (!current || sharing) return;
    if (revoke && !window.confirm('Отозвать общий доступ и аннулировать QR?')) return;
    const car = current.car_id;
    setSharing(true);
    setShareQR(undefined);
    setNotice('');
    try {
      const response = await appFetch('/app/api/account/share', {
        method: revoke ? 'DELETE' : 'POST',
        headers: { ...accountHeaders(), 'Content-Type': 'application/json' },
        body: JSON.stringify({ car_id: car }),
      });
      if (!response.ok) throw new Error(await response.text());
      if (revoke) {
        setNotice('Общий доступ отозван.');
      } else {
        const data = await response.json() as { qr: string };
        setShareQR({ car, png: data.qr });
      }
    } catch (error) {
      setNotice(error instanceof Error ? error.message : 'Не удалось изменить доступ.');
    } finally {
      setSharing(false);
    }
  }
  const canBio = appPlatform === 'web' && bioSupported() && pinOn;

  useEffect(() => {
    setBioOn(Boolean(bio));
  }, [bio]);

  useEffect(() => {
    if (!cars.some((car) => car.car_id === picked)) setPicked(cars[0]?.car_id ?? '');
  }, [cars, picked]);

  useEffect(() => {
    setDraft(current?.title ?? '');
  }, [current?.car_id, current?.title]);

  async function savePin(pin: string) {
    if (preview) {
      buzz('ok');
      setSetting(false);
      setDigits('');
      setNotice('Пароль сохранён');
      onChanged({ pinOn: true });
      return;
    }
    const res = await appFetch('/app/api/account/pin', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...accountHeaders() },
      body: JSON.stringify({ pin }),
    });
    if (!res.ok) {
      buzz('bad');
      setNotice('Пароль не сохранился');
      setDigits('');
      return;
    }
    buzz('ok');
    setSetting(false);
    setDigits('');
    setNotice('Пароль сохранён');
    onChanged();
  }

  function press(digit: string) {
    if (digits.length >= 4) return;
    const next = digits + digit;
    setDigits(next);
    buzz('key');
    if (next.length === 4) void savePin(next);
  }

  async function enableBio(pin?: string) {
    setBioBusy(true);
    setNotice('');
    try {
      const result = await registerBiometrics(pin);
      if (!result.ok) {
        buzz('bad');
        setNotice(result.error || 'Не удалось включить биометрию');
        return false;
      }
      buzz('ok');
      setBioOn(true);
      setBioPin(false);
      setBioDigits('');
      onChanged({ bio: true });
      setNotice('Биометрия включена');
      return true;
    } catch {
      buzz('bad');
      setNotice('Не удалось включить биометрию');
      return false;
    } finally {
      setBioBusy(false);
    }
  }

  function pressBioPin(digit: string) {
    if (bioBusy || bioDigits.length >= 4) return;
    const next = bioDigits + digit;
    setBioDigits(next);
    buzz('key');
    if (next.length === 4) {
      // Keep the keypad tap as the user gesture for WebAuthn.
      void enableBio(next).then((ok) => {
        if (!ok) {
          setBioDigits('');
          setBioShake(true);
          window.setTimeout(() => setBioShake(false), 420);
        }
      });
    }
  }

  async function patch(body: { enabled?: boolean; skip?: number }) {
    if (preview) {
      onChanged({ pinOn: body.enabled, skip: body.skip });
      return;
    }
    const res = await appFetch('/app/api/account/settings', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...accountHeaders() },
      body: JSON.stringify(body),
    });
    if (!res.ok) {
      setNotice('Сначала задайте пароль');
      return;
    }
    onChanged();
  }

  async function rename() {
    if (!current || !titleOK(draft)) {
      setNotice('Только буквы и цифры, до 10');
      return;
    }
    if (!preview) {
      const res = await appFetch('/app/api/account/rename', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', ...accountHeaders() },
        body: JSON.stringify({ car_id: current.car_id, name: draft }),
      });
      if (!res.ok) {
        setNotice('Имя не сохранилось');
        return;
      }
    }
    onRename(current.car_id, draft);
    setNotice('Имя сохранено');
  }

  async function remove() {
    if (!current) return;
    if (!preview) {
      const res = await appFetch('/app/api/account/release', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', ...accountHeaders() },
        body: JSON.stringify({ car_id: current.car_id }),
      });
      if (!res.ok) {
        setNotice('Машину не удалось убрать');
        setConfirm(false);
        return;
      }
    }
    onRemove(current.car_id);
    setConfirm(false);
    setNotice('Машина убрана из списка');
  }

  return createPortal(
    <div className="sheet-back" onPointerDown={(event) => event.target === event.currentTarget && onClose()}>
    <div className="sheet account" role="dialog" aria-label="Аккаунт" onPointerDown={(event: PointerEvent) => event.stopPropagation()}>
      <div className="journal-head">
        <Typography.Text variant="title">Аккаунт</Typography.Text>
        <Button variant="secondary" onClick={onClose}>
          Закрыть
        </Button>
      </div>
      <div className="journal-body account-body">
        <section className="account-block">
          <b className="account-name">{name || 'Без имени'}</b>
          <span className="account-meta">ID {id}</span>
        </section>
        <section className="account-block">
          <h3>Автомобиль</h3>
          <div className={listOpen ? 'car-drop open' : 'car-drop'}>
            <button type="button" className="car-pick on" aria-expanded={listOpen} onClick={() => setListOpen((open) => !open)}>
              <b>{current ? shownCar(current) : 'Нет машин'}</b>
              <i className="chev" aria-hidden="true" />
            </button>
            {listOpen && (
              <div className="car-list">
                {cars.map((car) => (
                  <button
                    key={car.car_id}
                    type="button"
                    className={car.car_id === current?.car_id ? 'car-pick on' : 'car-pick'}
                    onClick={() => {
                      setPicked(car.car_id);
                      setListOpen(false);
                      setConfirm(false);
                    }}
                  >
                    <b>{shownCar(car)}</b>
                  </button>
                ))}
              </div>
            )}
          </div>
          {current && (
            <label className="name-field">
              <span>Имя на экране</span>
              <div className="name-row">
                <input
                  value={draft}
                  maxLength={10}
                  autoCapitalize="off"
                  autoCorrect="off"
                  spellCheck={false}
                  aria-label="Имя автомобиля"
                  placeholder="Буквы и цифры"
                  onChange={(event) => {
                    setDraft(keepTitle(event.target.value));
                    setNotice('');
                  }}
                />
                <Button variant="secondary" disabled={!titleOK(draft)} onClick={() => void rename()}>
                  Сохранить
                </Button>
              </div>
            </label>
          )}
          {canAddCar && onAddCar && (
            <Button stretched onClick={onAddCar}>
              Добавить автомобиль
            </Button>
          )}
          {canAddCar && current?.role === 'owner' && !preview && (
            <>
              <Button stretched disabled={sharing} onClick={() => void share()}>
                Поделиться доступом
              </Button>
              {shareQR?.car === current.car_id && (
                <div className="share-qr">
                  <img src={`data:image/png;base64,${shareQR.png}`} alt="QR для общего доступа" />
                  <p>На втором телефоне откройте «Добавить автомобиль». QR действует 5 минут и используется один раз.</p>
                </div>
              )}
              <Button stretched variant="secondary" disabled={sharing} onClick={() => void share(true)}>
                Отозвать общий доступ
              </Button>
            </>
          )}
          {current && !confirm && (
            <Button stretched variant="secondary" onClick={() => setConfirm(true)}>
              Удалить машину
            </Button>
          )}
          {confirm && current && (
            <div className="warn">
              <p>Машина пропадёт из списка. Управление ею в приложении закроется, вернуть её можно только новым кодом с экрана.</p>
              <div className="warn-row">
                <Button stretched variant="secondary" onClick={() => setConfirm(false)}>
                  Отмена
                </Button>
                <Button stretched onClick={() => void remove()}>
                  Удалить
                </Button>
              </div>
            </div>
          )}
        </section>
        {canAddCar && !preview && <PushSettings />}
        <section className="account-block">
          <h3>Пароль</h3>
          <Button
            stretched
            onClick={() => {
              setSetting(true);
              setDigits('');
              setNotice('');
            }}
          >
            Задать пароль
          </Button>
          <button type="button" className={pinOn ? 'pin-switch on' : 'pin-switch'} onClick={() => void patch({ enabled: !pinOn })}>
            <b>Запрашивать пароль</b>
            <i />
          </button>
          <span className="account-meta">Не запрашивать на этом устройстве</span>
          <div className="chips account-chips">
            {skips.map((item) => (
              <button key={item.sec} type="button" className={skip === item.sec ? 'on' : ''} onClick={() => void patch({ skip: item.sec })}>
                {item.label}
              </button>
            ))}
          </div>
          {canBio && (
            <>
              <button
                type="button"
                className={bioOn ? 'pin-switch on' : 'pin-switch'}
                disabled={bioBusy}
                onClick={() => {
                  void (async () => {
                    if (bioOn) {
                      setBioBusy(true);
                      try {
                        await clearBiometrics();
                        setBioOn(false);
                        onChanged({ bio: false });
                        setNotice('Биометрия выключена');
                      } finally {
                        setBioBusy(false);
                      }
                      return;
                    }
                    // WebAuthn needs a fresh user gesture. Prompt() breaks it on iOS/Android.
                    if (!localStorage.getItem('q05-grant')) {
                      setBioPin(true);
                      setBioDigits('');
                      setNotice('');
                      return;
                    }
                    await enableBio();
                  })();
                }}
              >
                <b>Face ID / отпечаток</b>
                <i />
              </button>
              <span className="account-meta">Вход без ввода пароля на этом устройстве</span>
            </>
          )}
        </section>
        {notice && <p className="notice">{notice}</p>}
      </div>
      {setting && (
        <PinScreen
          title="Новый пароль"
          hint="4 цифры, подтверждение не нужно"
          digits={digits}
          shake={false}
          onDigit={press}
          onBack={() => setDigits((value) => value.slice(0, -1))}
          onClose={() => {
            setSetting(false);
            setDigits('');
          }}
        />
      )}
      {bioPin && (
        <PinScreen
          title="Биометрия"
          hint="Введите пароль, затем подтвердите Face ID / отпечаток"
          digits={bioDigits}
          shake={bioShake}
          onDigit={pressBioPin}
          onBack={() => setBioDigits((value) => value.slice(0, -1))}
          onClose={() => {
            setBioPin(false);
            setBioDigits('');
          }}
        />
      )}
    </div>
    </div>,
    overlayRoot(),
  );
}

function PinScreen({
  title,
  hint,
  digits,
  shake,
  wait,
  bioLabel,
  onBio,
  onDigit,
  onBack,
  onClose,
}: {
  title: string;
  hint: string;
  digits: string;
  shake: boolean;
  wait?: string;
  bioLabel?: string;
  onBio?: () => void;
  onDigit: (digit: string) => void;
  onBack: () => void;
  onClose?: () => void;
}) {
  return createPortal(
    <div className="pin-screen" role="dialog" aria-label={title}>
      <div className="pin-screen-inner">
        <div className="pin-top">
          {onClose ? (
            <button type="button" className="pin-back" onClick={onClose}>
              Назад
            </button>
          ) : (
            <span className="pin-back" />
          )}
          <Typography.Text variant="title">{title}</Typography.Text>
          <Typography.Text variant="body" color="secondary">
            {hint}
          </Typography.Text>
          <div className={shake ? 'gate-dots shake' : 'gate-dots'} aria-label="Пароль">
            {[0, 1, 2, 3].map((index) => (
              <i key={index} className={index < digits.length ? 'on' : ''} />
            ))}
          </div>
          {wait && <p className="gate-wait">{wait}</p>}
          {!wait && bioLabel && onBio && (
            <button type="button" className="pin-bio" onClick={onBio}>
              {bioLabel}
            </button>
          )}
        </div>
        {!wait && <Keypad onDigit={onDigit} onBack={onBack} />}
      </div>
    </div>,
    overlayRoot(),
  );
}

function Keypad({ onDigit, onBack }: { onDigit: (digit: string) => void; onBack: () => void }) {
  const keys = ['1', '2', '3', '4', '5', '6', '7', '8', '9', '', '0', 'del'];
  return (
    <div className="pad">
      {keys.map((key) =>
        key === '' ? (
          <span key="gap" />
        ) : (
          <button key={key} type="button" aria-label={key === 'del' ? 'Стереть' : key} onClick={() => (key === 'del' ? onBack() : onDigit(key))}>
            {key === 'del' ? '⌫' : key}
          </button>
        ),
      )}
    </div>
  );
}

function formatWait(total: number) {
  const min = Math.floor(total / 60);
  const sec = total % 60;
  return `${min}:${sec.toString().padStart(2, '0')}`;
}
