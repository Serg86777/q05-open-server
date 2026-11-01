import { useCallback, useEffect, useRef, useState, type PointerEvent, type ReactNode, type TransitionEvent } from 'react';
import { createPortal } from 'react-dom';
import { Button, CellList, CellSimple, Flex, Panel, Spinner, Typography } from '@maxhub/max-ui';
import { PlaceMap } from './map';
import { Drawer, Journal, overlayRoot } from './menu';
import { AccountSheet, LockGate, accountHeaders, deviceID } from './account';
import { ScheduleSheet, SeatControls, sameSeats, seatLevels, type AirTask, type SeatLevels } from './climate';
import './app.css';

type Command = { code: string; label: string };

type Sides = {
  driver?: number | boolean | null;
  passenger?: number | boolean | null;
  rear_left?: number | boolean | null;
  rear_right?: number | boolean | null;
};

type Tyres = {
  fl?: number | null;
  fr?: number | null;
  rl?: number | null;
  rr?: number | null;
};

type Car = {
  car_id: string;
  model: string;
  title?: string;
  online: boolean;
  phase: 'online' | 'waiting' | 'stale';
  updated_at?: string;
  vin?: string;
  soc?: number;
  range_km?: number;
  odometer_km?: number;
  outside_c?: number;
  cabin_c?: number;
  climate_set?: number;
  climate_fan?: number;
  climate_on?: boolean;
  defrost?: boolean;
  seat_heat_driver?: number;
  seat_heat_passenger?: number;
  seat_vent_driver?: number;
  seat_vent_passenger?: number;
  trunk_open?: boolean;
  hood_open?: boolean;
  locked?: boolean;
  low_beam?: boolean;
  high_beam?: boolean;
  power_off?: boolean;
  aux_v?: number;
  pack_v?: number;
  lat?: number;
  lng?: number;
  gps_ok?: boolean;
  charging?: boolean;
  charge_kind?: string;
  charge_kw?: number;
  charge_min?: number;
  doors?: Sides;
  windows?: Sides;
  tyres_kpa?: Tyres;
  commands: Command[];
};

type Phase = 'loading' | 'outside' | 'ready' | 'expired' | 'denied' | 'locked';
type Side = 'open' | 'close' | 'vent' | null;

const preview =
  import.meta.env.DEV && new URLSearchParams(window.location.search).get('preview') === '1';

export function App() {
  const initData = window.WebApp?.initData ?? '';
  const [phase, setPhase] = useState<Phase>(initData || preview ? 'loading' : 'outside');
  const [name, setName] = useState('');
  const [userID, setUserID] = useState('');
  const [pinOn, setPinOn] = useState(false);
  const [skip, setSkip] = useState(0);
  const [lockFor, setLockFor] = useState(0);
  const [accountOpen, setAccountOpen] = useState(false);
  const [until, setUntil] = useState('');
  const [cars, setCars] = useState<Car[]>([]);
  const [selected, setSelected] = useState('');
  const [details, setDetails] = useState(false);
  const [mapOpen, setMapOpen] = useState(false);
  const [mapZoom, setMapZoom] = useState(17);
  const [draft, setDraft] = useState<number | null>(null);
  const [fan, setFan] = useState<number | null>(null);
  const [minutes, setMinutes] = useState(10);
  const [defrost, setDefrost] = useState<boolean | null>(null);
  const [purifier, setPurifier] = useState(false);
  const [schedule, setSchedule] = useState(false);
  const [seatDraft, setSeatDraft] = useState<SeatLevels | null>(null);
  const [sending, setSending] = useState(false);
  const [toasts, pushToast] = useToasts();
  const [menuOpen, setMenuOpen] = useState(false);
  const [journal, setJournal] = useState<'commands' | 'people' | 'trips' | 'charges' | null>(null);
  const previewLock = preview && new URLSearchParams(window.location.search).get('lock') === '1';
  const overlay = menuOpen || accountOpen || details || mapOpen || journal != null || schedule;

  useEffect(() => {
    if (!overlay) return;
    const root = document.documentElement;
    const body = document.body;
    const y = window.scrollY;
    root.classList.add('overlay-lock');
    body.style.position = 'fixed';
    body.style.top = `-${y}px`;
    body.style.left = '0';
    body.style.right = '0';
    body.style.width = '100%';
    const allowed = '.journal-body, .drawer, .sheet.details, .place-live';
    const blockTouch = (event: TouchEvent) => {
      const target = event.target instanceof Element ? event.target : null;
      if (target?.closest(allowed)) return;
      event.preventDefault();
    };
    const blockWheel = (event: WheelEvent) => {
      const target = event.target instanceof Element ? event.target : null;
      if (target?.closest(allowed) || target?.closest('.place-live')) return;
      event.preventDefault();
    };
    document.addEventListener('touchmove', blockTouch, { passive: false });
    document.addEventListener('wheel', blockWheel, { passive: false });
    return () => {
      document.removeEventListener('touchmove', blockTouch);
      document.removeEventListener('wheel', blockWheel);
      root.classList.remove('overlay-lock');
      body.style.position = '';
      body.style.top = '';
      body.style.left = '';
      body.style.right = '';
      body.style.width = '';
      window.scrollTo(0, y);
    };
  }, [overlay]);
  const previewFails = useRef(0);
  const previewStep = useRef(0);

  const load = useCallback(async () => {
      if (preview) {
        setName('Павел');
        setUserID('42');
        setPinOn(previewLock);
        setUntil(
          new Date(Date.now() + 10 * 60_000).toLocaleTimeString('ru-RU', {
            hour: '2-digit',
            minute: '2-digit',
          }),
        );
        setCars([sampleCar]);
        setSelected(sampleCar.car_id);
        setPhase(previewLock ? 'locked' : 'ready');
        return;
      }
      if (!initData) {
        setPhase('outside');
        return;
      }
      setPhase('loading');
      try {
        const auth = await fetch('/app/auth', {
          method: 'POST',
          credentials: 'same-origin',
          headers: { 'Content-Type': 'text/plain;charset=UTF-8' },
          body: initData,
        });
        const session = (await auth.json().catch(() => ({}))) as {
          name?: string;
          expires?: number;
          error?: string;
        };
        if (auth.status === 401 && session.error === 'expired') {
          setPhase('expired');
          return;
        }
        if (!auth.ok) {
          setPhase('denied');
          return;
        }
        setName(session.name ?? '');
        if (session.expires) {
          setUntil(
            new Date(session.expires * 1000).toLocaleTimeString('ru-RU', {
              hour: '2-digit',
              minute: '2-digit',
            }),
          );
        }
        const accountRes = await fetch('/app/api/account', { credentials: 'same-origin', headers: accountHeaders() });
        if (accountRes.status === 401) {
          setPhase('expired');
          return;
        }
        if (accountRes.ok) {
          const account = (await accountRes.json()) as {
            id?: string;
            name?: string;
            pin_on?: boolean;
            skip?: number;
            lock_for?: number;
            unlocked?: boolean;
          };
          setUserID(account.id ?? '');
          if (account.name) setName(account.name);
          setPinOn(Boolean(account.pin_on));
          setSkip(account.skip ?? 0);
          setLockFor(account.lock_for ?? 0);
          if (account.pin_on && !account.unlocked) {
            setPhase('locked');
            return;
          }
        }
        const list = await fetch('/app/api/cars', { credentials: 'same-origin' });
        if (list.status === 401) {
          setPhase('expired');
          return;
        }
        if (!list.ok) {
          setPhase('denied');
          return;
        }
        const body = (await list.json()) as { cars?: Car[] };
        const next = body.cars ?? [];
        setCars(next);
        setSelected((cur) => {
          if (next.some((car) => car.car_id === cur)) return cur;
          return (next.find((car) => car.online) ?? next[0])?.car_id ?? '';
        });
        setPhase('ready');
      } catch {
        setPhase('denied');
      }
  }, [initData, previewLock]);

  const askCar = useCallback((carID: string) => {
    if (preview || !carID) return;
    void fetch('/app/api/refresh', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ car_id: carID }),
    }).catch(() => {
      /* the list keeps the last report until the car answers */
    });
  }, []);

  async function reloadAccount() {
    if (preview) return;
    const res = await fetch('/app/api/account', { credentials: 'same-origin', headers: accountHeaders() });
    if (!res.ok) return;
    const account = (await res.json()) as { id?: string; name?: string; pin_on?: boolean; skip?: number };
    setUserID(account.id ?? '');
    if (account.name) setName(account.name);
    setPinOn(Boolean(account.pin_on));
    setSkip(account.skip ?? 0);
  }

  async function submitPin(pin: string) {
    if (preview) {
      if (pin === '1234') {
        previewFails.current = 0;
        previewStep.current = 0;
        setPhase('ready');
        return { ok: true, lock_for: 0 };
      }
      previewFails.current += 1;
      if (previewFails.current >= 3) {
        const lock = 30 * 2 ** previewStep.current;
        previewStep.current += 1;
        previewFails.current = 0;
        return { ok: false, lock_for: lock };
      }
      return { ok: false, lock_for: 0 };
    }
    const res = await fetch('/app/api/account/unlock', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json', ...accountHeaders() },
      body: JSON.stringify({ pin, device: deviceID() }),
    });
    const body = (await res.json().catch(() => ({}))) as { ok?: boolean; grant?: string; lock_for?: number };
    if (body.ok) {
      if (body.grant) localStorage.setItem('q05-grant', body.grant);
      else localStorage.removeItem('q05-grant');
      setPhase('ready');
      await refreshCars();
      return { ok: true, lock_for: 0 };
    }
    return { ok: false, lock_for: body.lock_for ?? 0 };
  }

  const refreshCars = useCallback(async () => {
    if (preview) return;
    const list = await fetch('/app/api/cars', { credentials: 'same-origin' });
    if (list.status === 401) {
      setPhase('expired');
      return;
    }
    if (!list.ok) return;
    const body = (await list.json()) as { cars?: Car[] };
    const next = body.cars ?? [];
    setCars(next);
    setSelected((cur) => {
      if (next.some((car) => car.car_id === cur)) return cur;
      return (next.find((car) => car.online) ?? next[0])?.car_id ?? '';
    });
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (phase !== 'ready' || preview) return;
    let alive = true;
    let busy = false;
    async function tick() {
      if (!alive || busy || document.hidden) return;
      busy = true;
      try {
        await refreshCars();
      } catch {
        /* keep the last state until the next tick */
      } finally {
        busy = false;
      }
    }
    const timer = window.setInterval(() => void tick(), 1000);
    function onVisible() {
      if (document.hidden) return;
      void tick();
      askCar(selected);
    }
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      alive = false;
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [phase, refreshCars, askCar, selected]);

  useEffect(() => {
    if (phase !== 'ready' || !selected) return;
    askCar(selected);
  }, [phase, selected, askCar]);

  const car = cars.find((item) => item.car_id === selected) ?? cars[0];

  async function send(
    command: Command,
    air?: { celsius: number; fan: number; minutes: number; defrost: boolean; purifier: boolean },
    extra?: {
      seat?: { left_heat: number; right_heat: number; left_vent: number; right_vent: number; mode: 'heat' | 'vent' };
      reserve?: { task_id: string; time: string; weeks: string; celsius: number; active: boolean };
    },
  ) {
    if (!car) return false;
    setSending(true);
    try {
      const res = await fetch('/app/api/command', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ car_id: car.car_id, code: command.code, air, seat: extra?.seat, reserve: extra?.reserve }),
      });
      if (res.status === 401) {
        setPhase('expired');
        return false;
      }
      if (!res.ok) {
        pushToast(false, (await res.text()).trim() || 'Не удалось отправить');
        return false;
      }
      pushToast(true, air ? `Климат ${formatDegrees(air.celsius)}°` : command.label || 'Команда отправлена');
      tap('medium');
      return true;
    } catch {
      pushToast(false, 'Не удалось отправить');
      return false;
    } finally {
      setSending(false);
    }
  }

  const openWindow = car && find(car, 'OpenWindow');
  const ventWindow = car && find(car, 'WindowSlit');
  const closeWindow = car && find(car, 'CloseWindow');
  const search = car && find(car, 'RemoteSearchCar');
  const openTrunk = car && find(car, 'OpenTrunk');
  const closeTrunk = car && find(car, 'CloseTrunk');
  const unlock = car && find(car, 'UnlockDoor');
  const lock = car && find(car, 'LockDoor');
  const airOn = car && find(car, 'OpenAir');
  const airOff = car && find(car, 'CloseAir');
  const reported = shownSetpoint(car?.climate_set);
  const setpoint = draft ?? reported ?? 23;
  const fanLevel = fan ?? (typeof car?.climate_fan === 'number' ? car.climate_fan : 1);
  const defrostOn = defrost ?? Boolean(car?.defrost);
  const glass = windowState(car?.windows);
  const trunk = flagState(car?.trunk_open, 'открыт', 'закрыт');
  const lockSide: Side = car?.locked === true ? 'close' : car?.locked === false ? 'open' : null;
  const climate = flagState(car?.climate_on, 'включён', 'выключен');
  const point = typeof car?.lat === 'number' && typeof car?.lng === 'number';

  useEffect(() => {
    setDraft(null);
    setFan(null);
    setDefrost(null);
    setSeatDraft(null);
    setSchedule(false);
    setDetails(false);
    setMapOpen(false);
  }, [car?.car_id]);

  useEffect(() => {
    if (draft != null && reported != null && Math.abs(draft - reported) < 0.01) setDraft(null);
  }, [draft, reported]);

  const reportedSeats = seatLevels(car);
  const seats = seatDraft ?? reportedSeats;
  useEffect(() => {
    if (seatDraft && sameSeats(seatDraft, reportedSeats)) setSeatDraft(null);
  }, [seatDraft, reportedSeats]);

  function airBody(celsius: number, nextFan = fanLevel, nextDefrost = defrostOn, nextPurifier = purifier, nextMinutes = minutes) {
    return { celsius, fan: nextFan, minutes: nextMinutes, defrost: nextDefrost, purifier: nextPurifier };
  }

  function applyTemp(next: number) {
    if (!airOn || sending) return;
    const value = Math.min(32, Math.max(17.5, roundHalf(next)));
    setDraft(value);
    void send(airOn, airBody(value));
  }

  function applyFan(next: number) {
    const value = Math.min(8, Math.max(1, next));
    setFan(value);
    if (car?.climate_on && airOn && !sending) void send(airOn, airBody(setpoint, value));
  }

  function applyMinutes(value: number) {
    setMinutes(value);
    if (car?.climate_on && airOn && !sending) void send(airOn, airBody(setpoint, fanLevel, defrostOn, purifier, value));
  }

  function applyDefrost(next: boolean) {
    setDefrost(next);
    if (car?.climate_on && airOn && !sending) void send(airOn, airBody(setpoint, fanLevel, next));
  }

  function applyPurifier(next: boolean) {
    setPurifier(next);
    if (car?.climate_on && airOn && !sending) void send(airOn, airBody(setpoint, fanLevel, defrostOn, next));
  }

  function applySeats(next: SeatLevels, label: string, mode: 'heat' | 'vent') {
    setSeatDraft(next);
    void send(
      { code: 'SeatHeating', label },
      undefined,
      {
        seat: {
          left_heat: next.driverHeat,
          right_heat: next.passengerHeat,
          left_vent: next.driverVent,
          right_vent: next.passengerVent,
          mode,
        },
      },
    );
  }

  function applyPlan(task: AirTask) {
    void send(
      { code: 'ReserveOpenAir', label: task.active ? `Климат ${task.time}, ${task.celsius}°` : `Расписание ${task.time} выключено` },
      undefined,
      { reserve: { task_id: task.id, time: task.time, weeks: task.weeks, celsius: task.celsius, active: task.active } },
    );
  }

  return (
    <Panel mode="secondary" className="shell">
      {phase === 'loading' && (
        <Flex justify="center">
          <Spinner size={24} appearance="themed" />
        </Flex>
      )}
      {phase === 'outside' && (
        <Typography.Text variant="body">Открой приложение кнопкой бота в MAX.</Typography.Text>
      )}
      {phase === 'expired' && (
        <Typography.Text variant="body">
          Вход действует 10 минут. Закрой приложение и открой его снова.
        </Typography.Text>
      )}
      {phase === 'denied' && <Typography.Text variant="body">Не удалось подтвердить вход.</Typography.Text>}
      {phase === 'locked' && (
        <LockGate name={name || 'Павел'} id={userID || '42'} lockFor={lockFor} onSubmit={submitPin} />
      )}
      {phase === 'ready' && cars.length === 0 && (
        <div className="screen">
          <header className="who">
            <div className="who-row">
              <button type="button" className="menu-btn" aria-label="Меню" onClick={() => setMenuOpen(true)} />
              <div>
                <Typography.Text variant="title">{name || 'Панель'}</Typography.Text>
                <Typography.Text variant="body" color="secondary">
                  ID {userID || '—'}
                </Typography.Text>
              </div>
            </div>
          </header>
          <Typography.Text variant="body" color="secondary">
            Пока нет привязанных автомобилей. Отсканируй код на экране машины.
          </Typography.Text>
        </div>
      )}
      {phase === 'ready' && car && (
        <div className="screen">
          <header className="who">
            <div className="who-row">
              <button type="button" className="menu-btn" aria-label="Меню" onClick={() => setMenuOpen(true)} />
              <div>
                <Typography.Text variant="title">{name || 'Панель'}</Typography.Text>
                <Typography.Text variant="body" color="secondary">
                  {until ? `Вход до ${until}` : 'Сессия открыта'}
                </Typography.Text>
              </div>
            </div>
          </header>

          <div className="split">
            <button type="button" className="car-card" onClick={() => setDetails(true)}>
              <div className="car-top">
                <strong className="model">{carName(car)}</strong>
                <span className={car.phase === 'online' ? 'pill' : 'pill wait'}>{phaseLabel(car)}</span>
              </div>
              <b className="soc">{typeof car.soc === 'number' ? `${Math.round(car.soc)}%` : '—'}</b>
              <span className={car.charging ? 'bar charging' : 'bar'} aria-hidden="true">
                <i style={{ width: `${Math.max(0, Math.min(100, car.soc ?? 0))}%` }} />
              </span>
              {car.charging && (
                <p className="charge-now">
                  <span>{car.charge_kind === 'DC' ? 'DC' : car.charge_kind === 'AC' ? 'AC' : 'Зарядка'}</span>
                  {typeof car.charge_kw === 'number' && <span>{car.charge_kw.toFixed(1)} кВт</span>}
                  {typeof car.charge_min === 'number' && <span>ещё {car.charge_min} мин</span>}
                </p>
              )}
              <p className="car-meta">
                {typeof car.range_km === 'number' && <span>{Math.round(car.range_km)} км</span>}
                {car.vin && <span>VIN {car.vin}</span>}
              </p>
            </button>
            {point ? (
              <div className="map-card">
                <button
                  type="button"
                  className="map-open"
                  aria-label="Открыть карту"
                  onClick={() => {
                    setMapZoom(17);
                    setMapOpen(true);
                    tap('light');
                  }}
                >
                  <PlaceMap lat={car.lat as number} lng={car.lng as number} zoom={15} />
                </button>
              </div>
            ) : (
              <div className="map-card empty">Нет точки</div>
            )}
          </div>

          <Board lines={notices(car)} />

          {(unlock || lock || openTrunk || closeTrunk || openWindow || ventWindow || closeWindow) && (
            <div className="trio">
              {(unlock || lock) && (
                <section className="block compact">
                  <div className="block-head">
                    <Typography.Text variant="body-strong">Замок</Typography.Text>
                  </div>
                  <StatusPair
                    openLabel="Открыть"
                    closeLabel="Закрыть"
                    current={lockSide}
                    disabled={sending}
                    onOpen={unlock ? () => void send(unlock) : undefined}
                    onClose={lock ? () => void send(lock) : undefined}
                  />
                </section>
              )}
              {(openTrunk || closeTrunk) && (
                <section className="block compact">
                  <div className="block-head">
                    <Typography.Text variant="body-strong">Багажник</Typography.Text>
                  </div>
                  <StatusPair
                    openLabel="Открыть"
                    closeLabel="Закрыть"
                    current={trunk.current}
                    disabled={sending}
                    onOpen={openTrunk ? () => void send(openTrunk) : undefined}
                    onClose={closeTrunk ? () => void send(closeTrunk) : undefined}
                  />
                </section>
              )}
              {(openWindow || ventWindow || closeWindow) && (
                <section className="block compact">
                  <div className="block-head">
                    <Typography.Text variant="body-strong">Окна</Typography.Text>
                  </div>
                  <div className="status-pair">
                    {openWindow && (
                      <PairButton
                        hold
                        label="Открыть"
                        state={glass.current === 'open' ? glass.text : ''}
                        active={glass.current === 'open'}
                        disabled={sending}
                        onPress={() => void send(openWindow)}
                      />
                    )}
                    {ventWindow && (
                      <PairButton
                        hold
                        label="Проветрить"
                        state={glass.current === 'vent' ? glass.text : ''}
                        active={glass.current === 'vent'}
                        disabled={sending}
                        onPress={() => void send(ventWindow)}
                      />
                    )}
                    {closeWindow && (
                      <PairButton
                        hold
                        label="Закрыть"
                        state={glass.current === 'close' ? glass.text : ''}
                        active={glass.current === 'close'}
                        disabled={sending}
                        onPress={() => void send(closeWindow)}
                      />
                    )}
                  </div>
                </section>
              )}
            </div>
          )}

          {(airOn || airOff || reported != null || typeof car.cabin_c === 'number') && (
            <section className="block climate">
              <div className="block-head">
                <Typography.Text variant="body-strong">Климат</Typography.Text>
                <Typography.Text variant="body" color="secondary">
                  {climate.text}
                  {typeof car.cabin_c === 'number' ? ` · салон ${car.cabin_c.toFixed(1)}°` : ''}
                </Typography.Text>
              </div>
              <StatusPair
                openLabel="Включить"
                closeLabel="Выключить"
                openState="включён"
                closeState="выключен"
                current={climate.current}
                disabled={sending}
                onOpen={airOn ? () => void send(airOn, airBody(setpoint)) : undefined}
                onClose={airOff ? () => void send(airOff) : undefined}
              />
              <div className="climate-row">
                <button
                  type="button"
                  className="round"
                  aria-label="Холоднее"
                  disabled={!airOn || sending || setpoint <= 17.5}
                  onClick={() => applyTemp(setpoint - 0.5)}
                >
                  −
                </button>
                <div className="temp">
                  <strong>{formatDegrees(setpoint)}°</strong>
                  {typeof car.outside_c === 'number' && <em>на улице {Math.round(car.outside_c)}°</em>}
                </div>
                <button
                  type="button"
                  className="round"
                  aria-label="Теплее"
                  disabled={!airOn || sending || setpoint >= 32}
                  onClick={() => applyTemp(setpoint + 0.5)}
                >
                  +
                </button>
              </div>
              <div className="air-line">
                <span>Обдув</span>
                <div className="stepper">
                  <button type="button" aria-label="Слабее" disabled={sending || fanLevel <= 1} onClick={() => applyFan(fanLevel - 1)}>
                    −
                  </button>
                  <b>{fanLevel}</b>
                  <button type="button" aria-label="Сильнее" disabled={sending || fanLevel >= 8} onClick={() => applyFan(fanLevel + 1)}>
                    +
                  </button>
                </div>
              </div>
              <div className="air-line">
                <span>Время</span>
                <div className="chips">
                  {[10, 15, 20, 30].map((value) => (
                    <button key={value} type="button" className={minutes === value ? 'on' : ''} onClick={() => applyMinutes(value)}>
                      {value}
                    </button>
                  ))}
                </div>
              </div>
              <div className="air-line">
                <span>Стекло</span>
                <button type="button" className={defrostOn ? 'chip on' : 'chip'} onClick={() => applyDefrost(!defrostOn)}>
                  {defrostOn ? 'обогрев' : 'выкл'}
                </button>
              </div>
              <div className="air-line">
                <span>Очиститель</span>
                <button type="button" className={purifier ? 'chip on' : 'chip'} onClick={() => applyPurifier(!purifier)}>
                  {purifier ? 'вкл' : 'выкл'}
                </button>
              </div>
              <button type="button" className="air-line plan-open" onClick={() => { setSchedule(true); tap('light'); }}>
                <span>Расписание</span>
                <b>3 задачи</b>
              </button>
            </section>
          )}

          {(airOn || airOff || reported != null || typeof car.cabin_c === 'number') && (
            <section className="block seats">
              <div className="block-head">
                <Typography.Text variant="body-strong">Сиденья</Typography.Text>
                <Typography.Text variant="description" color="secondary">
                  3 уровня
                </Typography.Text>
              </div>
              <SeatControls levels={seats} disabled={sending} onChange={applySeats} />
            </section>
          )}

          {search && (
            <HoldButton disabled={sending} onHold={() => void send(search)}>
              <span className="face">Погудеть</span>
            </HoldButton>
          )}

        </div>
      )}

      <ToastStack items={toasts} />

      {schedule && car && createPortal(
        <ScheduleSheet carID={car.car_id} disabled={sending} onClose={() => setSchedule(false)} onCommit={applyPlan} />,
        overlayRoot(),
      )}

      {details && car && createPortal(
        <div className="sheet-back" onPointerDown={(event) => event.target === event.currentTarget && setDetails(false)}>
        <div className="sheet details" role="dialog" aria-label="Состояние" onPointerDown={(event) => event.stopPropagation()}>
          <Typography.Text variant="title">Состояние</Typography.Text>
          <CellList mode="island">
            <CellSimple height="compact" title="Малая батарея" subtitle="бортовая сеть" after={volts(car.aux_v)} />
            <CellSimple height="compact" title="Тяговая батарея" after={volts(car.pack_v)} />
            <CellSimple height="compact" title="Заряд" after={typeof car.soc === 'number' ? `${Math.round(car.soc)}%` : '—'} />
            <CellSimple height="compact" title="Запас хода" after={typeof car.range_km === 'number' ? `${Math.round(car.range_km)} км` : '—'} />
          </CellList>
          <div className="tyres">
            <Tyre label="Переднее левое" value={car.tyres_kpa?.fl} />
            <Tyre label="Переднее правое" value={car.tyres_kpa?.fr} />
            <Tyre label="Заднее левое" value={car.tyres_kpa?.rl} />
            <Tyre label="Заднее правое" value={car.tyres_kpa?.rr} />
          </div>
          <Button stretched variant="secondary" onClick={() => setDetails(false)}>
            Закрыть
          </Button>
        </div>
        </div>,
        overlayRoot(),
      )}

      {menuOpen && (
        <Drawer
          cars={cars.map((item) => ({ car_id: item.car_id, model: item.model, title: item.title, phase: item.phase, updated_at: item.updated_at }))}
          active={car?.car_id ?? ''}
          onPick={(id) => {
            const same = id === car?.car_id;
            setSelected(id);
            askCar(id);
            if (same) return;
            setDetails(false);
            setMapOpen(false);
            setMenuOpen(false);
          }}
          onOpen={(page) => {
            setJournal(page);
            setMenuOpen(false);
          }}
          onAccount={() => {
            setAccountOpen(true);
            setMenuOpen(false);
          }}
          onClose={() => setMenuOpen(false)}
        />
      )}
      {accountOpen && phase === 'ready' && (
        <AccountSheet
          name={name}
          id={userID || '42'}
          cars={cars.map((item) => ({ car_id: item.car_id, model: item.model, title: item.title }))}
          pinOn={pinOn}
          skip={skip}
          preview={preview}
          onClose={() => setAccountOpen(false)}
          onChanged={(next) => {
            if (preview) {
              if (next?.pinOn != null) setPinOn(next.pinOn);
              if (next?.skip != null) setSkip(next.skip);
              return;
            }
            void reloadAccount();
          }}
          onRemove={(carID) => {
            setCars((list) => list.filter((item) => item.car_id !== carID));
            setSelected((cur) => (cur === carID ? '' : cur));
          }}
          onRename={(carID, title) => {
            setCars((list) => list.map((item) => (item.car_id === carID ? { ...item, title } : item)));
          }}
        />
      )}
      {journal && car && <Journal page={journal} carID={car.car_id} preview={preview} onClose={() => setJournal(null)} />}

      {mapOpen && point && car && createPortal(
        <div className="map-screen" role="dialog" aria-label="Карта">
          <PlaceMap lat={car.lat as number} lng={car.lng as number} zoom={mapZoom} gesture onZoom={setMapZoom} />
          <div className="map-tools">
            <Button size="large" onClick={() => setMapOpen(false)}>
              Закрыть
            </Button>
          </div>
        </div>,
        overlayRoot(),
      )}

    </Panel>
  );
}

function Board({ lines }: { lines: string[] }) {
  const key = lines.join('\n');
  const [index, setIndex] = useState(0);
  const [phase, setPhase] = useState<'hold' | 'leave' | 'swap'>('hold');
  const [open, setOpen] = useState(false);
  const slot = useRef<HTMLDivElement>(null);
  const moved = useRef(false);
  const commit = useRef(() => {});
  commit.current = () => {
    if (moved.current || lines.length < 2) return;
    moved.current = true;
    setIndex((value) => (value + 1) % lines.length);
    setPhase('swap');
  };

  useEffect(() => {
    setIndex(0);
    setPhase('hold');
  }, [key]);

  useEffect(() => {
    if (!open) return;
    function onDown(event: globalThis.PointerEvent) {
      if (!slot.current?.contains(event.target as Node)) setOpen(false);
    }
    document.addEventListener('pointerdown', onDown);
    return () => document.removeEventListener('pointerdown', onDown);
  }, [open]);

  useEffect(() => {
    if (open || lines.length < 2 || phase !== 'hold') return;
    const hold = window.setTimeout(() => setPhase('leave'), 3000);
    return () => window.clearTimeout(hold);
  }, [open, index, key, phase, lines.length]);

  useEffect(() => {
    if (phase !== 'leave') return;
    moved.current = false;
    const done = window.setTimeout(() => commit.current(), 480);
    return () => window.clearTimeout(done);
  }, [phase]);

  useEffect(() => {
    if (phase !== 'swap') return;
    let frame = window.requestAnimationFrame(() => {
      frame = window.requestAnimationFrame(() => setPhase('hold'));
    });
    return () => window.cancelAnimationFrame(frame);
  }, [phase, index]);

  const onEnd = (event: TransitionEvent<HTMLDivElement>) => {
    if (event.propertyName === 'transform' && event.target === event.currentTarget) commit.current();
  };

  const current = lines[index] ?? lines[0];
  const next = lines[(index + 1) % lines.length] ?? current;
  const motion = phase === 'leave' ? 'ticker-track leaving' : phase === 'swap' ? 'ticker-track instant' : 'ticker-track';
  return (
    <div className={open ? 'ticker-slot open' : 'ticker-slot'} ref={slot}>
      <button
        type="button"
        className="ticker"
        aria-expanded={open}
        aria-label="Все уведомления"
        onClick={() => {
          setOpen((value) => !value);
          tap('light');
        }}
      >
        <div className={motion} onTransitionEnd={onEnd} aria-live="polite">
          <span>{current}</span>
          {lines.length > 1 && <span>{next}</span>}
        </div>
      </button>
      {open && (
        <div className="note-card" role="dialog" aria-label="Уведомления">
          {lines.map((line, item) => (
            <p key={`${item}-${line}`} className="note-item">{line}</p>
          ))}
        </div>
      )}
    </div>
  );
}

type ToastItem = { id: number; ok: boolean; text: string; leaving: boolean };

function useToasts() {
  const [items, setItems] = useState<ToastItem[]>([]);
  const seq = useRef(0);
  const timers = useRef<number[]>([]);
  useEffect(() => () => {
    timers.current.forEach((id) => window.clearTimeout(id));
  }, []);
  const push = useCallback((ok: boolean, text: string) => {
    const next = ++seq.current;
    setItems((list) => [{ id: next, ok, text, leaving: false }, ...list].slice(0, 4));
    timers.current.push(window.setTimeout(() => {
      setItems((list) => list.map((item) => (item.id === next ? { ...item, leaving: true } : item)));
    }, 2800));
    timers.current.push(window.setTimeout(() => {
      setItems((list) => list.filter((item) => item.id !== next));
    }, 3200));
  }, []);
  return [items, push] as const;
}

function ToastStack({ items }: { items: ToastItem[] }) {
  if (items.length === 0) return null;
  return createPortal(
    <div className="toasts" aria-live="polite">
      {items.map((item, index) => (
        <div key={item.id} className={item.leaving ? 'toast leaving' : 'toast'} style={{ ['--slot' as string]: index }}>
          <span className={item.ok ? 'toast-mark ok' : 'toast-mark bad'} aria-hidden="true">
            {item.ok ? (
              <svg viewBox="0 0 24 24"><path d="M6.5 12.5 10.2 16.2 17.5 8" /></svg>
            ) : (
              <svg viewBox="0 0 24 24"><path d="M8 8 16 16M16 8 8 16" /></svg>
            )}
          </span>
          <span className="toast-text">{item.text}</span>
        </div>
      ))}
    </div>,
    overlayRoot(),
  );
}

function StatusPair({
  openLabel,
  closeLabel,
  openState = '',
  closeState = '',
  current,
  disabled,
  hold,
  onOpen,
  onClose,
}: {
  openLabel: string;
  closeLabel: string;
  openState?: string;
  closeState?: string;
  current: Side;
  disabled: boolean;
  hold?: boolean;
  onOpen?: () => void;
  onClose?: () => void;
}) {
  return (
    <div className="status-pair">
      <PairButton
        label={openLabel}
        state={current === 'open' ? openState : ''}
        active={current === 'open'}
        disabled={disabled || !onOpen}
        hold={hold}
        onPress={onOpen}
      />
      <PairButton
        label={closeLabel}
        state={current === 'close' ? closeState : ''}
        active={current === 'close'}
        disabled={disabled || !onClose}
        hold={hold}
        onPress={onClose}
      />
    </div>
  );
}

function PairButton({
  label,
  state,
  active,
  disabled,
  hold,
  onPress,
}: {
  label: string;
  state: string;
  active: boolean;
  disabled: boolean;
  hold?: boolean;
  onPress?: () => void;
}) {
  const face = (
    <span className="face">
      {label}
      {state ? <small>{state}</small> : null}
    </span>
  );
  if (!hold) {
    return (
      <Button
        stretched
        size="medium"
        variant="secondary"
        className={active ? 'is-current' : undefined}
        aria-pressed={active}
        disabled={disabled}
        onClick={onPress}
      >
        {face}
      </Button>
    );
  }
  return (
    <HoldButton
      disabled={disabled}
      pressed={active}
      onHold={onPress ?? (() => undefined)}
    >
      {face}
    </HoldButton>
  );
}

function HoldButton({
  disabled,
  pressed,
  onHold,
  children,
}: {
  disabled: boolean;
  pressed?: boolean;
  onHold: () => void;
  children: ReactNode;
}) {
  const timer = useRef<number | null>(null);
  const [armed, setArmed] = useState(false);

  function stop() {
    if (timer.current != null) window.clearTimeout(timer.current);
    timer.current = null;
    setArmed(false);
  }

  useEffect(() => stop, []);

  function start(event: PointerEvent<HTMLButtonElement>) {
    if (disabled) return;
    stop();
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      /* the timer still covers the hold when capture is unavailable */
    }
    setArmed(true);
    timer.current = window.setTimeout(() => {
      timer.current = null;
      setArmed(false);
      onHold();
      tap('medium');
    }, 1000);
  }

  return (
    <Button
      stretched
      size="medium"
      variant="secondary"
      className={pressed ? `is-current holdable${armed ? ' arming' : ''}` : `holdable${armed ? ' arming' : ''}`}
      aria-pressed={pressed}
      disabled={disabled}
      onPointerDown={start}
      onPointerUp={stop}
      onPointerCancel={stop}
      onContextMenu={(event) => event.preventDefault()}
      onClick={(event) => event.preventDefault()}
    >
      {children}
    </Button>
  );
}

function Tyre({ label, value }: { label: string; value?: number | null }) {
  return (
    <div className="tyre">
      <span>{label}</span>
      <b>{typeof value === 'number' ? `${(value / 100).toFixed(1)} бар` : '—'}</b>
    </div>
  );
}

function flagState(value: boolean | undefined, on: string, off: string) {
  if (value === true) return { text: on, current: 'open' as Side };
  if (value === false) return { text: off, current: 'close' as Side };
  return { text: 'нет данных', current: null as Side };
}

function windowState(windows?: Sides) {
  const values = [windows?.driver, windows?.passenger, windows?.rear_left, windows?.rear_right];
  const degrees = values.filter((value): value is number => typeof value === 'number');
  if (!windows || degrees.length === 0) return { text: 'нет данных', current: null as Side };
  if (degrees.some((value) => value > 12)) return { text: 'открыты', current: 'open' as Side };
  if (degrees.some((value) => value > 0)) return { text: 'щель', current: 'vent' as Side };
  return { text: 'закрыты', current: 'close' as Side };
}

function notices(car: Car) {
  const lines: string[] = [];
  if (car.power_off === false) lines.push('Питание включено');
  if (car.power_off === true) lines.push('Питание выключено');
  if (car.climate_on) {
    const set = shownSetpoint(car.climate_set);
    lines.push(set != null ? `Климат включён, ${formatDegrees(set)}°` : 'Климат включён');
  }
  const doors: [keyof Sides, string][] = [
    ['driver', 'Открыта водительская дверь'],
    ['passenger', 'Открыта пассажирская дверь'],
    ['rear_left', 'Открыта задняя левая дверь'],
    ['rear_right', 'Открыта задняя правая дверь'],
  ];
  for (const [key, label] of doors) {
    if (car.doors?.[key] === true) lines.push(label);
  }
  if (car.trunk_open) lines.push('Багажник открыт');
  if (car.hood_open) lines.push('Капот открыт');
  if (car.high_beam) lines.push('Включён дальний свет');
  else if (car.low_beam) lines.push('Включён ближний свет');
  const glass = [car.windows?.driver, car.windows?.passenger, car.windows?.rear_left, car.windows?.rear_right];
  if (glass.some((value) => typeof value === 'number' && value > 0)) lines.push('Окна открыты');
  if (lines.length === 0) lines.push('Всё закрыто');
  return lines;
}

function shownSetpoint(value: number | undefined) {
  if (typeof value !== 'number') return null;
  if (value >= 17.5 && value <= 32.5) return value;
  if (value >= 175 && value <= 325 && value % 5 === 0) return value / 10;
  return null;
}

function formatDegrees(value: number) {
  return Number.isInteger(value) ? String(value) : value.toFixed(1);
}

function roundHalf(value: number) {
  return Math.round(value * 2) / 2;
}

function find(car: Car, code: string) {
  return car.commands.find((command) => command.code === code);
}

function carName(car: Car) {
  if (car.title) return car.title;
  if (car.model) return car.model.toUpperCase();
  return 'Автомобиль';
}

function phaseLabel(car: Car) {
  if (car.phase === 'online') return 'На связи';
  if (car.updated_at) {
    const when = new Date(car.updated_at);
    if (!Number.isNaN(when.getTime())) {
      return when.toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
    }
  }
  return 'Ожидание';
}

function volts(value?: number) {
  if (typeof value !== 'number') return '—';
  return `${value.toFixed(1)} В`;
}

function tap(style: 'light' | 'medium') {
  try {
    window.WebApp?.HapticFeedback?.impactOccurred(style);
  } catch {
    /* desktop and web have no haptics */
  }
}

const sampleCar: Car = {
  car_id: 'preview',
  model: 'b216',
  online: true,
  phase: 'online',
  vin: 'LS4STAND0EMUL001',
  soc: 61,
  range_km: 240,
  odometer_km: 10,
  outside_c: 8,
  cabin_c: 22,
  climate_set: 23,
  climate_fan: 2,
  climate_on: true,
  seat_heat_driver: 2,
  seat_vent_passenger: 1,
  low_beam: true,
  trunk_open: true,
  locked: false,
  hood_open: false,
  power_off: false,
  aux_v: 14.2,
  pack_v: 364,
  lat: 55.751244,
  lng: 37.618423,
  charging: true,
  charge_kind: 'AC',
  charge_kw: 6.6,
  charge_min: 48,
  doors: { driver: true, passenger: false, rear_left: false, rear_right: false },
  windows: { driver: 0, passenger: 0, rear_left: 0, rear_right: 0 },
  tyres_kpa: { fl: 211, fr: 216, rl: 211, rr: 211 },
  commands: [
    { code: 'OpenWindow', label: 'Открыть окна' },
    { code: 'WindowSlit', label: 'Проветрить окна' },
    { code: 'CloseWindow', label: 'Закрыть окна' },
    { code: 'UnlockDoor', label: 'Открыть двери' },
    { code: 'LockDoor', label: 'Закрыть двери' },
    { code: 'RemoteSearchCar', label: 'Погудеть' },
    { code: 'OpenAir', label: 'Климат 23°' },
    { code: 'CloseAir', label: 'Выключить климат' },
    { code: 'OpenTrunk', label: 'Открыть багажник' },
    { code: 'CloseTrunk', label: 'Закрыть багажник' },
  ],
};
