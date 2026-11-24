import { useCallback, useEffect, useLayoutEffect, useRef, useState, type ButtonHTMLAttributes, type PointerEvent, type ReactNode, type TransitionEvent } from 'react';
import { createPortal } from 'react-dom';
import { Button, CellList, CellSimple, Flex, Panel, Spinner, Typography } from '@maxhub/max-ui';
import { PlaceMap } from './map';
import { Drawer, Journal, overlayRoot } from './menu';
import { AccountSheet, LockGate, accountHeaders, deviceID } from './account';
import { unlockWithBiometrics } from './webauthn';
import { ScheduleSheet, SeatControls, sameSeats, seatLevels, type AirTask, type SeatLevels } from './climate';
import { InstallGate } from './install';
import { appFetch, appPlatform, isMessenger, isPWA, setWebProofProvider, webApp } from './platform';
import { QRScanner } from './qr';
import { clearWebProofCache, ensureWebSession, refreshWebProof } from './webAuth';
import './app.css';

type Command = { code: string; label: string };
type AirSettings = { celsius: number; fan: number; minutes: number; defrost: boolean; purifier: boolean };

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

type Motor = {
  number: number;
  state: number;
  controller_c: number;
  rpm: number;
  torque_nm: number;
  motor_c: number;
  voltage_v: number;
  current_a: number;
};
type BatteryExtremes = {
  max_voltage_subsystem: number;
  max_voltage_cell: number;
  max_voltage_v: number;
  min_voltage_subsystem: number;
  min_voltage_cell: number;
  min_voltage_v: number;
  max_temp_subsystem: number;
  max_temp_sensor: number;
  max_temp_c: number;
  min_temp_subsystem: number;
  min_temp_sensor: number;
  min_temp_c: number;
};
type BatteryVoltage = {
  number: number;
  voltage_v: number;
  current_a: number;
  total_cells: number;
  first_cell: number;
  cells_v: number[];
};
type BatteryTemperature = { number: number; sensors_c: number[] };

type Car = {
  car_id: string;
  model: string;
  title?: string;
  online: boolean;
  phase: 'online' | 'waiting' | 'stale';
  updated_at?: string;
  event_received_at?: string;
  hold_until?: string;
  hold_minutes?: number;
  state_changed_at?: Record<string, string>;
  vin?: string;
  soc?: number;
  range_km?: number;
  odometer_km?: number;
  outside_c?: number;
  cabin_c?: number;
  ignition_on?: boolean;
  shift_position?: number;
  climate_set?: number;
  climate_fan?: number;
  climate_on?: boolean;
  defrost?: boolean;
  rear_defrost?: boolean;
  rear_left_seat_heat_code?: number;
  rear_right_seat_heat_code?: number;
  seat_heat_driver?: number;
  seat_heat_passenger?: number;
  seat_vent_driver?: number;
  seat_vent_passenger?: number;
  trunk_open?: boolean;
  hood_open?: boolean;
  locked?: boolean;
  low_beam?: boolean;
  high_beam?: boolean;
  position_lamp?: boolean;
  front_fog_lamp?: boolean;
  rear_fog_lamp?: boolean;
  turn_left?: boolean;
  turn_right?: boolean;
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
  tyre_warnings?: Tyres;
  motors?: Motor[];
  battery_extremes?: BatteryExtremes;
  battery_voltages?: BatteryVoltage[];
  battery_temperatures?: BatteryTemperature[];
  alarms?: { level: number; mask: number; codes_unparsed?: boolean };
  commands: Command[];
  recent_actions?: { id: string; label: string; status: string; late: boolean }[];
};

function Diagnostics({ car }: { car: Car }) {
  const e = car.battery_extremes;
  if (!e && !car.battery_voltages && !car.battery_temperatures && !car.motors && !car.alarms) return null;
  return <section className="diagnostics" aria-label="Диагностика">
    <Typography.Text variant="body-strong">Диагностика</Typography.Text>
    {e && <div>
      <div>Ячейки: {Number(e.min_voltage_v).toFixed(3)}–{Number(e.max_voltage_v).toFixed(3)} В (мин. {e.min_voltage_subsystem}/{e.min_voltage_cell}, макс. {e.max_voltage_subsystem}/{e.max_voltage_cell})</div>
      <div>Температура: {e.min_temp_c}–{e.max_temp_c} °C (мин. {e.min_temp_subsystem}/{e.min_temp_sensor}, макс. {e.max_temp_subsystem}/{e.max_temp_sensor})</div>
    </div>}
    {car.battery_voltages?.map((v, i) => <details key={`v${i}`}>
      <summary>Батарея {v.number}: {Number(v.voltage_v).toFixed(1)} В, {Number(v.current_a).toFixed(1)} А · ячеек {v.total_cells}{v.cells_v?.length ? ` · ${Math.min(...v.cells_v).toFixed(3)}–${Math.max(...v.cells_v).toFixed(3)} В` : ''}</summary>
      <div className="diagnostic-values">{(v.cells_v ?? []).map((value, j) => <span key={j}>{v.first_cell + j}: {Number(value).toFixed(3)} В</span>)}</div>
    </details>)}
    {car.battery_temperatures?.map((v, i) => <details key={`t${i}`}>
      <summary>Подсистема {v.number}: датчиков {v.sensors_c?.length ?? 0}{v.sensors_c?.length ? ` · ${Math.min(...v.sensors_c)}–${Math.max(...v.sensors_c)} °C` : ''}</summary>
      <div className="diagnostic-values">{(v.sensors_c ?? []).map((value, j) => <span key={j}>{j + 1}: {value} °C</span>)}</div>
    </details>)}
    {car.motors?.map((m, i) => <div key={`m${i}`}>Двигатель {m.number}: состояние {m.state}, {m.rpm} об/мин, {Number(m.torque_nm).toFixed(1)} Н·м; двигатель {m.motor_c} °C, контроллер {m.controller_c} °C, {Number(m.voltage_v).toFixed(1)} В, {Number(m.current_a).toFixed(1)} А</div>)}
    {car.alarms && <div>Тревоги: уровень {car.alarms.level}, маска 0x{Number(car.alarms.mask).toString(16).toUpperCase().padStart(8, '0')}{car.alarms.codes_unparsed ? ' · коды не расшифрованы' : ''}</div>}
  </section>;
}

type Phase = 'loading' | 'outside' | 'install' | 'ready' | 'expired' | 'denied' | 'locked';
type Side = 'open' | 'close' | 'vent' | null;

const preview =
  import.meta.env.DEV && new URLSearchParams(window.location.search).get('preview') === '1';
const webStandalone = appPlatform === 'web' && isPWA();

export function App() {
  const initData = typeof webApp?.initData === 'string' ? webApp.initData : '';
  const [phase, setPhase] = useState<Phase>(() => {
    if (preview || initData || webStandalone) return 'loading';
    if (appPlatform === 'web') return 'install';
    return 'outside';
  });
  const [name, setName] = useState('');
  const [userID, setUserID] = useState('');
  const [pinOn, setPinOn] = useState(false);
  const [bioOn, setBioOn] = useState(false);
  const [skip, setSkip] = useState(0);
  const [lockFor, setLockFor] = useState(0);
  const [accountOpen, setAccountOpen] = useState(false);
  const [until, setUntil] = useState('');
  const [cars, setCars] = useState<Car[]>([]);
  const [selected, setSelected] = useState('');
  const [requestedCars, setRequestedCars] = useState<ReadonlySet<string>>(new Set());
  const pendingReports = useRef(new Set<string>());
  const [loadingCars, setLoadingCars] = useState(false);
  const [details, setDetails] = useState(false);
  const [holdBusy, setHoldBusy] = useState(false);
  const [mapOpen, setMapOpen] = useState(false);
  const [mapZoom, setMapZoom] = useState(17);
  const [draft, setDraft] = useState<number | null>(null);
  const [fan, setFan] = useState<number | null>(null);
  const [minutes, setMinutes] = useState(10);
  const [defrost, setDefrost] = useState<boolean | null>(null);
  const [schedule, setSchedule] = useState(false);
  const [seatDraft, setSeatDraft] = useState<SeatLevels | null>(null);
  const [sending, setSending] = useState(false);
  const sendingRef = useRef(false);
  const climateTimer = useRef<number | null>(null);
  const climatePending = useRef<AirSettings | null>(null);
  const [toasts, pushToast] = useToasts();
  const actionStatuses = useRef<Map<string, string> | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [journal, setJournal] = useState<'commands' | 'people' | 'trips' | 'charges' | null>(null);
  const [pairBusy, setPairBusy] = useState(false);
  const [pairError, setPairError] = useState('');
  const [pairing, setPairing] = useState(false);
  const webBootRef = useRef(0);
  const previewLock = preview && new URLSearchParams(window.location.search).get('lock') === '1';
  const previewLoadingStatus = preview && new URLSearchParams(window.location.search).get('loading-status') === '1';
  const overlay = menuOpen || accountOpen || details || mapOpen || journal != null || schedule || pairing;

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
      if (appPlatform === 'web') {
        if (!isPWA()) {
          setPhase('install');
          return;
        }
        const cached = readWebShell();
        if (cached?.cars.length) {
          setName(cached.name);
          setUserID(cached.userID);
          setUntil(cached.until);
          setCars(cached.cars);
          setSelected(cached.selected || cached.cars[0]?.car_id || '');
          setPhase('ready');
        } else {
          setPhase('loading');
        }
        try {
          setWebProofProvider(refreshWebProof);
          for (let attempt = 0; attempt < 2; attempt++) {
            const session = await ensureWebSession();
            setName(session.name || 'Web');
            setUserID(session.id);
            let untilText = '';
            if (session.expires) {
              untilText = new Date(session.expires * 1000).toLocaleDateString('ru-RU', {
                day: '2-digit',
                month: '2-digit',
              });
              setUntil(untilText);
            }
            // Warm one shared challenge before parallel calls.
            await refreshWebProof();
            let [accountRes, list] = await Promise.all([
              appFetch('/app/api/account', { headers: accountHeaders() }),
              appFetch('/app/api/cars'),
            ]);
            if (accountRes.status === 401 && list.status === 401) {
              clearWebProofCache();
              if (attempt === 0) continue;
              setPhase('expired');
              return;
            }
            if (list.status === 401) {
              clearWebProofCache();
              await refreshWebProof();
              list = await appFetch('/app/api/cars');
            }
            if (accountRes.status === 401) {
              clearWebProofCache();
              await refreshWebProof();
              accountRes = await appFetch('/app/api/account', { headers: accountHeaders() });
            }
            if (list.status === 401) {
              if (attempt === 0) {
                clearWebProofCache();
                continue;
              }
              setPhase('expired');
              return;
            }
            if (!list.ok) {
              setPhase('denied');
              return;
            }
            if (accountRes.ok) {
              const account = (await accountRes.json()) as {
                id?: string;
                name?: string;
                pin_on?: boolean;
                bio?: boolean;
                skip?: number;
                lock_for?: number;
                unlocked?: boolean;
              };
              setUserID(account.id ?? session.id);
              if (account.name) setName(account.name);
              setPinOn(Boolean(account.pin_on));
              setBioOn(Boolean(account.bio));
              setSkip(account.skip ?? 0);
              setLockFor(account.lock_for ?? 0);
              if (account.pin_on && !account.unlocked) {
                setPhase('locked');
                return;
              }
            }
            const body = (await list.json()) as { cars?: Car[] };
            const next = body.cars ?? [];
            setCars(next);
            setSelected((cur) => {
              if (next.some((car) => car.car_id === cur)) return cur;
              return (next.find((car) => car.online) ?? next[0])?.car_id ?? '';
            });
            writeWebShell({
              name: session.name || 'Web',
              userID: session.id,
              until: untilText,
              cars: next,
              selected: (next.find((car) => car.online) ?? next[0])?.car_id ?? '',
            });
            setPhase('ready');
            webBootRef.current = 0;
            return;
          }
          setPhase('expired');
        } catch {
          setPhase('denied');
        }
        return;
      }
      if (!initData) {
        setPhase('outside');
        return;
      }
      setPhase('loading');
      try {
        const auth = await appFetch('/app/auth', {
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
        const accountRes = await appFetch('/app/api/account', { credentials: 'same-origin', headers: accountHeaders() });
        if (accountRes.status === 401) {
          setPhase('expired');
          return;
        }
        if (accountRes.ok) {
          const account = (await accountRes.json()) as {
            id?: string;
            name?: string;
            pin_on?: boolean;
            bio?: boolean;
            skip?: number;
            lock_for?: number;
            unlocked?: boolean;
          };
          setUserID(account.id ?? '');
          if (account.name) setName(account.name);
          setPinOn(Boolean(account.pin_on));
          setBioOn(Boolean(account.bio));
          setSkip(account.skip ?? 0);
          setLockFor(account.lock_for ?? 0);
          if (account.pin_on && !account.unlocked) {
            setPhase('locked');
            return;
          }
        }
        const list = await appFetch('/app/api/cars', { credentials: 'same-origin' });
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
    if (preview || !carID || pendingReports.current.has(carID)) return;
    pendingReports.current.add(carID);
    setRequestedCars(new Set(pendingReports.current));
    void appFetch('/app/api/refresh', {
      method: 'POST',
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ car_id: carID }),
    }).catch(() => {
      /* the list keeps the last report until the car answers */
    }).finally(() => {
      pendingReports.current.delete(carID);
      setRequestedCars(new Set(pendingReports.current));
    });
  }, []);

  async function reloadAccount() {
    if (preview) return;
    const res = await appFetch('/app/api/account', { credentials: 'same-origin', headers: accountHeaders() });
    if (!res.ok) return;
    const account = (await res.json()) as { id?: string; name?: string; pin_on?: boolean; bio?: boolean; skip?: number };
    setUserID(account.id ?? '');
    if (account.name) setName(account.name);
    setPinOn(Boolean(account.pin_on));
    setBioOn(Boolean(account.bio));
    setSkip(account.skip ?? 0);
  }

  async function submitBio() {
    const body = await unlockWithBiometrics();
    if (body.ok) {
      if (body.grant) localStorage.setItem('q05-grant', body.grant);
      else localStorage.removeItem('q05-grant');
      setPhase('ready');
      await refreshCars();
      return { ok: true, lock_for: 0 };
    }
    return { ok: false, lock_for: body.lock_for ?? 0 };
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
    const res = await appFetch('/app/api/account/unlock', {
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
    let list = await appFetch('/app/api/cars', { credentials: 'same-origin' });
    if (list.status === 401 && appPlatform === 'web' && webBootRef.current < 2) {
      webBootRef.current += 1;
      clearWebProofCache();
      try {
        await ensureWebSession();
        list = await appFetch('/app/api/cars', { credentials: 'same-origin' });
      } catch {
        setPhase('expired');
        return;
      }
    }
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
    if (appPlatform === 'web') {
      writeWebShell({
        name: name || 'Web',
        userID,
        until,
        cars: next,
        selected: (next.find((car) => car.online) ?? next[0])?.car_id ?? '',
      });
    }
  }, [name, until, userID]);

  useEffect(() => {
    if (phase !== 'ready' || preview) return;
    const previous = actionStatuses.current;
    const next = new Map(previous ?? []);
    for (const item of cars) {
      for (const action of item.recent_actions ?? []) {
        const before = previous?.get(action.id);
        if (before && before !== action.status && action.late && (action.status === 'confirmed' || action.status === 'rejected')) {
          pushToast(action.status === 'confirmed', `${action.label}: автомобиль ${action.status === 'confirmed' ? 'подтвердил команду' : 'отклонил команду'}`);
        }
        next.set(action.id, action.status);
      }
    }
    actionStatuses.current = next;
  }, [cars, phase, pushToast]);

  useEffect(() => {
    void load();
    return () => {
      if (appPlatform === 'web') setWebProofProvider(null);
    };
  }, [load]);

  const pairBusyRef = useRef(false);
  pairBusyRef.current = pairBusy;

  const pairFromScan = useCallback(
    async (raw: string) => {
      if (appPlatform !== 'web' || pairBusyRef.current) return;
      pairBusyRef.current = true;
      setPairBusy(true);
      setPairError('');
      try {
        const res = await appFetch('/app/web/pair', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ code: raw }),
        });
        if (!res.ok) {
          const text = (await res.text().catch(() => '')).trim();
          setPairError(text || 'Не удалось привязать автомобиль.');
          return;
        }
        await refreshCars();
        setPairing(false);
      } catch {
        setPairError('Не удалось привязать автомобиль.');
      } finally {
        pairBusyRef.current = false;
        setPairBusy(false);
      }
    },
    [refreshCars],
  );

  useEffect(() => {
    if (phase !== 'ready' || preview) return;
    let alive = true;
    let busy = false;
    async function tick(showLoading = false) {
      if (!alive || busy || document.hidden) return;
      busy = true;
      if (showLoading) setLoadingCars(true);
      try {
        await refreshCars();
      } catch {
        /* keep the last state until the next tick */
      } finally {
        if (alive && showLoading) setLoadingCars(false);
        busy = false;
      }
    }
    const timer = window.setInterval(() => void tick(false), 3000);
    function onVisible() {
      if (document.hidden) return;
      void tick(true);
      askCar(selected);
    }
    document.addEventListener('visibilitychange', onVisible);
    return () => {
      alive = false;
      setLoadingCars(false);
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisible);
    };
  }, [phase, refreshCars, askCar, selected]);

  useEffect(() => {
    if (phase !== 'ready' || !selected) return;
    askCar(selected);
  }, [phase, selected, askCar]);

  const car = cars.find((item) => item.car_id === selected) ?? cars[0];

  const loadingStatus = previewLoadingStatus || loadingCars || (car != null && requestedCars.has(car.car_id));
  const online = car?.online === true;
  const controlsDisabled = !online || sending;
  const holdUntil = car?.hold_until;
  const holding = Boolean(holdUntil && Date.parse(holdUntil) > Date.now());

  async function changeHold(carID: string, minutes: number) {
    if (preview || holdBusy) return;
    setHoldBusy(true);
    try {
      const response = minutes === 0
        ? await appFetch(`/app/api/hold?car_id=${encodeURIComponent(carID)}`, { method: 'DELETE' })
        : await appFetch('/app/api/hold', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ car_id: carID, minutes }),
          });
      if (!response.ok) throw new Error('hold request failed');
      const until = minutes === 0 ? undefined : (await response.json() as { hold_until?: string }).hold_until;
      setCars((current) => current.map((item) => item.car_id === carID ? { ...item, hold_minutes: minutes, hold_until: until } : item));
    } catch {
      pushToast(false, 'Не удалось сохранить настройку удержания');
    } finally {
      setHoldBusy(false);
    }
  }

  async function send(
    command: Command,
    air?: AirSettings,
    extra?: {
      rear_defrost?: boolean;
      rear_defrost_minutes?: number;
      seat?: { left_heat: number; right_heat: number; left_vent: number; right_vent: number; mode: 'heat' | 'vent' };
      reserve?: { task_id: string; time: string; time_zone: string; weeks: string; celsius: number; active: boolean };
    },
  ) {
    if (!car?.online || sendingRef.current) return false;
    sendingRef.current = true;
    setSending(true);
    try {
      const res = await appFetch('/app/api/command', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ car_id: car.car_id, code: command.code, air, ...extra }),
      });
      if (res.status === 401) {
        setPhase('expired');
        return false;
      }
      if (!res.ok) {
        const text = (await res.text()).trim();
        let result: { status?: string; error?: string } = {};
        try { result = JSON.parse(text); } catch { /* Plain-text errors remain supported. */ }
        if (result.status === 'unknown') {
          pushToast(null, 'Машина не ответила. Команда могла выполниться — проверьте состояние перед повтором.');
        } else {
          pushToast(false, result.error || text || 'Не удалось отправить');
        }
        return false;
      }
      pushToast(true, air ? `Климат ${formatDegrees(air.celsius)}: машина подтвердила команду` : 'Машина подтвердила команду');
      tap('medium');
      return true;
    } catch {
      pushToast(null, 'Связь с сервером прервалась. Команда могла выполниться — проверьте состояние перед повтором.');
      return false;
    } finally {
      sendingRef.current = false;
      setSending(false);
    }
  }

  const ventWindow = car && find(car, 'WindowSlit');
  const closeWindow = car && find(car, 'CloseWindow');
  const search = car && find(car, 'RemoteSearchCar');
  const openTrunk = car && find(car, 'OpenTrunk');
  const closeTrunk = car && find(car, 'CloseTrunk');
  const unlock = car && find(car, 'UnlockDoor');
  const lock = car && find(car, 'LockDoor');
  const airOn = car && find(car, 'OpenAir');
  const airOff = car && find(car, 'CloseAir');
  const rearDefrost = car && find(car, 'RearDefrostCtl');
  const reported = shownSetpoint(car?.climate_set);
  const setpoint = draft ?? reported ?? 23;
  const fanLevel = fan ?? (typeof car?.climate_fan === 'number' ? car.climate_fan : 1);
  const defrostOn = defrost ?? Boolean(car?.defrost);
  const glass = windowState(car?.windows);
  const unlockNext = car?.locked === true;
  const openTrunkNext = car?.trunk_open === false;
  const ventNext = glass === 'close';
  const climate = flagState(car?.climate_on, 'включён', 'выключен');
  const outsideTemp = car?.outside_c === 25 && car.ignition_on !== true ? undefined : car?.outside_c;
  const point = typeof car?.lat === 'number' && typeof car?.lng === 'number';

  useLayoutEffect(() => {
    return () => {
      if (climateTimer.current != null) window.clearTimeout(climateTimer.current);
      climateTimer.current = null;
      climatePending.current = null;
    };
  }, [car?.car_id, online]);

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

  function airBody(celsius: number): AirSettings {
    return { celsius, fan: fanLevel, minutes, defrost: defrostOn, purifier: false };
  }

  function cancelClimate() {
    if (climateTimer.current != null) window.clearTimeout(climateTimer.current);
    climateTimer.current = null;
    climatePending.current = null;
  }

  function queueClimate(changes: Partial<AirSettings>) {
    if (!airOn) return;
    climatePending.current = { ...(climatePending.current ?? airBody(Math.max(18, setpoint))), ...changes };
    if (climateTimer.current != null) window.clearTimeout(climateTimer.current);
    const flush = () => {
      if (sendingRef.current) {
        climateTimer.current = window.setTimeout(flush, 100);
        return;
      }
      const settings = climatePending.current;
      climatePending.current = null;
      climateTimer.current = null;
      if (settings) void send(airOn, settings);
    };
    climateTimer.current = window.setTimeout(flush, 2000);
  }

  function applyTemp(next: number) {
    if (!airOn || sending) return;
    const value = Math.min(32.5, Math.max(18, roundHalf(next)));
    setDraft(value);
    queueClimate({ celsius: value });
  }

  function applyFan(next: number) {
    const value = Math.min(8, Math.max(1, next));
    setFan(value);
    if (car?.climate_on && airOn && !sending) queueClimate({ fan: value });
  }

  function applyMinutes(value: number) {
    setMinutes(value);
    if (car?.climate_on && airOn && !sending) queueClimate({ minutes: value });
  }

  function applyDefrost(next: boolean) {
    setDefrost(next);
    if (car?.climate_on && airOn && !sending) queueClimate({ defrost: next });
  }

  function applySeats(next: SeatLevels, label: string, mode: 'heat' | 'vent') {
    if (car?.climate_on !== true || sending) return;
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
      { code: 'ReserveOpenAir', label: 'Расписание климата' },
      undefined,
      { reserve: {
        task_id: task.id,
        time: task.time,
        time_zone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        weeks: task.weeks,
        celsius: task.celsius,
        active: task.active,
      } },
    );
  }

  return (
    <Panel mode="secondary" className="shell box-border mx-auto min-h-dvh w-full max-w-[480px] overflow-x-clip px-4 pt-3 pb-[calc(20px+env(safe-area-inset-bottom))]">
      {phase === 'loading' && (
        <Flex justify="center">
          <Spinner size={24} appearance="themed" />
        </Flex>
      )}
      {phase === 'install' && <InstallGate />}
      {phase === 'outside' && isMessenger && (
        <Typography.Text variant="body">Открой приложение кнопкой бота в MAX или Telegram.</Typography.Text>
      )}
      {phase === 'expired' && (
        appPlatform === 'web' ? (
          <div className="flex flex-col gap-3">
            <Typography.Text variant="body">Сессию не удалось обновить автоматически.</Typography.Text>
            <Button
              stretched
              onClick={() => {
                webBootRef.current = 0;
                clearWebProofCache();
                void load();
              }}
            >
              Обновить сессию
            </Button>
          </div>
        ) : (
          <Typography.Text variant="body">
            Вход действует 10 минут. Закрой приложение и открой его снова.
          </Typography.Text>
        )
      )}
      {phase === 'denied' && <Typography.Text variant="body">Не удалось подтвердить вход.</Typography.Text>}
      {phase === 'locked' && (
        <LockGate
          name={name || 'Павел'}
          id={userID || '42'}
          lockFor={lockFor}
          bio={bioOn}
          onSubmit={submitPin}
          onBio={submitBio}
        />
      )}
      {phase === 'ready' && cars.length === 0 && !pairing && (
        <div className="flex min-w-0 max-w-full animate-[rise_0.35s_ease] flex-col gap-3 *:min-w-0 *:max-w-full">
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
            Пока нет привязанных автомобилей.
          </Typography.Text>
          {appPlatform === 'web' ? (
            <Button stretched onClick={() => { setPairError(''); setPairing(true); }}>
              Добавить автомобиль
            </Button>
          ) : (
            <Typography.Text variant="body" color="secondary">
              Отсканируй код на экране машины в боте.
            </Typography.Text>
          )}
        </div>
      )}
      {phase === 'ready' && car && !pairing && (
        <div className="flex min-w-0 max-w-full animate-[rise_0.35s_ease] flex-col gap-3 *:min-w-0 *:max-w-full">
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

          <div className="grid w-full min-w-0 max-w-full grid-cols-[minmax(0,3fr)_minmax(0,2fr)] gap-2.5 overflow-hidden *:min-w-0 *:max-w-full">
            <button type="button" className="car-card" onClick={() => setDetails(true)}>
              <div className="car-top">
                <strong className="model">{carName(car)}</strong>
                <span className="car-status">
                  <span
                    className={loadingStatus ? 'car-status-loading visible' : 'car-status-loading'}
                    role="img"
                    aria-label="Запрашиваем состояние"
                    aria-hidden={!loadingStatus}
                  />
                  <span className={car.phase === 'online' ? 'pill' : 'pill wait'}>{phaseLabel(car)}</span>
                </span>
              </div>
              <b className="soc">{typeof car.soc === 'number' ? `${Math.round(car.soc)}%` : '—'}</b>
              <span className={car.charging ? 'bar charging' : 'bar'} aria-hidden="true">
                <i style={{ width: `${Math.max(0, Math.min(100, car.soc ?? 0))}%` }} />
              </span>
              {car.charging && (
                <p className="charge-now">
                  <span>{car.charge_kind === 'DC' ? 'DC' : car.charge_kind === 'AC' ? 'AC' : 'Зарядка'}</span>
                  {typeof car.charge_kw === 'number' && <span>{car.charge_kw.toFixed(1)} кВт</span>}
                  {typeof car.charge_min === 'number' && <span>ещё {formatChargeLeft(car.charge_min)}</span>}
                </p>
              )}
              <p className="car-meta">
                {typeof car.range_km === 'number' && <span>{Math.round(car.range_km)} км</span>}
                {car.vin && <span className="ml-auto text-right">VIN {car.vin}</span>}
              </p>
              <span className="car-times justify-between self-stretch">
                <CarTimestamp kind="report" value={car.updated_at} />
                <CarTimestamp kind="event" value={car.event_received_at} />
              </span>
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

          {(unlock || lock || openTrunk || closeTrunk || ventWindow || closeWindow) && (
            <div className="mx-auto grid w-[max(calc(80%+16px),290px)] min-w-0 max-w-full auto-cols-fr grid-flow-col gap-4">
              {(unlock || lock) && (
                <AccessButton
                  label="Замок"
                  icon={unlockNext ? 'lock' : car?.locked === false ? 'unlock' : 'unknown'}
                  action={unlockNext ? 'Открыть' : 'Закрыть'}
                  command={unlockNext ? unlock : lock}
                  disabled={controlsDisabled}
                  onCommand={send}
                />
              )}
              {(openTrunk || closeTrunk) && (
                <AccessButton
                  label="Багажник"
                  icon={openTrunkNext ? 'trunk' : car?.trunk_open === true ? 'trunk-open' : 'unknown'}
                  action={openTrunkNext ? 'Открыть' : 'Закрыть'}
                  command={openTrunkNext ? openTrunk : closeTrunk}
                  disabled={controlsDisabled}
                  onCommand={send}
                  hold
                />
              )}
              {(ventWindow || closeWindow) && (
                <AccessButton
                  label="Окна"
                  icon={glass === 'vent' ? 'windows-vent' : glass === 'open' ? 'windows-open' : ventNext ? 'windows' : 'unknown'}
                  action={ventNext ? 'Проветрить' : 'Закрыть'}
                  command={ventNext ? ventWindow : closeWindow}
                  disabled={controlsDisabled}
                  onCommand={send}
                  hold
                />
              )}
            </div>
          )}

          {(airOn || airOff || rearDefrost || reported != null || typeof car.cabin_c === 'number' || typeof outsideTemp === 'number') && (
            <section className="block climate">
              <div className="block-head">
                <Typography.Text variant="body-strong">Климат</Typography.Text>
                <Typography.Text variant="body" color="secondary">
                  {climate.text}
                  {typeof outsideTemp === 'number' ? ` · на улице ${outsideTemp}°` : ''}
                </Typography.Text>
              </div>
              <StatusPair
                openLabel="Включить"
                closeLabel="Выключить"
                openState="включён"
                closeState="выключен"
                current={climate.current}
                disabled={controlsDisabled}
                onOpen={airOn ? () => { cancelClimate(); void send(airOn, airBody(Math.max(18, setpoint))); } : undefined}
                onClose={airOff ? () => { cancelClimate(); void send(airOff); } : undefined}
              />
              <div className="climate-row">
                <button
                  type="button"
                  className="round"
                  aria-label="Холоднее"
                  disabled={!airOn || controlsDisabled || setpoint <= 18}
                  onClick={() => applyTemp(setpoint - 0.5)}
                >
                  −
                </button>
                <div className="temp">
                  <strong>{formatDegrees(setpoint)}</strong>
                  {typeof car.cabin_c === 'number' && <em>салон {car.cabin_c.toFixed(1)}°</em>}
                </div>
                <button
                  type="button"
                  className="round"
                  aria-label="Теплее"
                  disabled={!airOn || controlsDisabled || setpoint >= 32.5}
                  onClick={() => applyTemp(setpoint + 0.5)}
                >
                  +
                </button>
              </div>
              <div className="air-line">
                <span>Обдув</span>
                <div className="stepper items-center">
                  <button type="button" aria-label="Слабее" disabled={controlsDisabled || fanLevel <= 1} onClick={() => applyFan(fanLevel - 1)}>
                    −
                  </button>
                  <b>{fanLevel}</b>
                  <button type="button" aria-label="Сильнее" disabled={controlsDisabled || fanLevel >= 8} onClick={() => applyFan(fanLevel + 1)}>
                    +
                  </button>
                </div>
              </div>
              <div className="air-line">
                <span>Время</span>
                <div className="chips">
                  {[10, 15, 20, 30].map((value) => (
                    <button key={value} type="button" className={minutes === value ? 'on' : ''} disabled={controlsDisabled} onClick={() => applyMinutes(value)}>
                      {value}
                    </button>
                  ))}
                </div>
              </div>
              <div className="air-line">
                <span>Переднее стекло</span>
                <button
                  type="button"
                  role="switch"
                  aria-label="Обогрев переднего стекла"
                  aria-checked={defrostOn}
                  className={defrostOn ? 'switch on' : 'switch'}
                  disabled={controlsDisabled}
                  onClick={() => applyDefrost(!defrostOn)}
                />
              </div>
              {rearDefrost && (
                <div className="air-line">
                  <span>Заднее стекло</span>
                  <button
                    type="button"
                    role="switch"
                    aria-label="Обогрев заднего стекла"
                    aria-checked={car.rear_defrost === true}
                    className={car.rear_defrost ? 'switch on' : 'switch'}
                    disabled={controlsDisabled}
                    onClick={() => void send(rearDefrost, undefined, {
                      rear_defrost: car.rear_defrost !== true,
                      rear_defrost_minutes: minutes,
                    })}
                  />
                </div>
              )}
              <button type="button" className="air-line plan-open" disabled={controlsDisabled} onClick={() => { setSchedule(true); tap('light'); }}>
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
                  {car.climate_on === true ? '3 уровня' : 'Включите климат'}
                </Typography.Text>
              </div>
              <SeatControls levels={seats} disabled={controlsDisabled || car.climate_on !== true} onChange={applySeats} />
            </section>
          )}

          {search && (
            <HoldButton disabled={controlsDisabled} onHold={() => void send(search)}>
              <span className="face">Погудеть</span>
            </HoldButton>
          )}

        </div>
      )}

      {sending && createPortal(<div className="command-pending" role="status">Ожидаем ответ автомобиля…</div>, overlayRoot())}
      <ToastStack items={toasts} />

      {schedule && car && createPortal(
        <ScheduleSheet carID={car.car_id} disabled={controlsDisabled} onClose={() => setSchedule(false)} onCommit={applyPlan} />,
        overlayRoot(),
      )}

      {details && car && createPortal(
        <div className="sheet-back" onPointerDown={(event) => event.target === event.currentTarget && setDetails(false)}>
        <div className="sheet details" role="dialog" aria-label="Состояние" onPointerDown={(event) => event.stopPropagation()}>
          <Typography.Text variant="title">Состояние</Typography.Text>
          <label className="hold-duration">
            Автоудержание связи
            <select
              value={car.hold_minutes ?? 0}
              disabled={holdBusy || preview}
              onChange={(event) => void changeHold(car.car_id, Number(event.target.value))}
            >
              <option value={0}>Выключено</option>
              <option value={-1}>Без ограничений</option>
              {[...new Set([5, 15, 30, 60, ...(typeof car.hold_minutes === 'number' && car.hold_minutes > 0 ? [car.hold_minutes] : [])])].sort((a, b) => a - b).map((minutes) => (
                <option key={minutes} value={minutes}>{minutes} мин</option>
              ))}
            </select>
          </label>
          {holding && (
            <CellSimple
              title="Удержание активно"
              after={(car.hold_minutes ?? 0) < 0
                ? 'Без ограничений'
                : holdUntil
                  ? `До ${new Date(holdUntil).toLocaleTimeString('ru', { hour: '2-digit', minute: '2-digit' })}`
                  : '—'}
            />
          )}
          <CellList mode="island">
            <CellSimple height="compact" title="Малая батарея" subtitle="бортовая сеть" after={volts(car.aux_v)} />
            <CellSimple height="compact" title="Тяговая батарея" after={volts(car.pack_v)} />
            <CellSimple height="compact" title="Заряд" after={typeof car.soc === 'number' ? `${Math.round(car.soc)}%` : '—'} />
            <CellSimple height="compact" title="Запас хода" after={typeof car.range_km === 'number' ? `${Math.round(car.range_km)} км` : '—'} />
            <CellSimple height="compact" title="Зажигание" after={onOff(car.ignition_on)} />
            <CellSimple height="compact" title="Передача" after={typeof car.shift_position === 'number' ? String(car.shift_position) : '—'} />
          </CellList>
          <CellList mode="island">
            <CellSimple height="compact" title="Обогрев заднего стекла" after={onOff(car.rear_defrost)} />
            <CellSimple height="compact" title="Обогрев заднего левого сиденья" after={seatHeatCode(car.rear_left_seat_heat_code)} />
            <CellSimple height="compact" title="Обогрев заднего правого сиденья" after={seatHeatCode(car.rear_right_seat_heat_code)} />
            <CellSimple height="compact" title="Габариты" after={onOff(car.position_lamp)} />
            <CellSimple height="compact" title="Передние противотуманные фары" after={onOff(car.front_fog_lamp)} />
            <CellSimple height="compact" title="Задние противотуманные фары" after={onOff(car.rear_fog_lamp)} />
            <CellSimple height="compact" title="Левый поворотник" after={onOff(car.turn_left)} />
            <CellSimple height="compact" title="Правый поворотник" after={onOff(car.turn_right)} />
          </CellList>
          <CellList mode="island">
            <CellSimple height="compact" title="Переднее левое окно" after={windowPosition(car.windows?.driver)} />
            <CellSimple height="compact" title="Переднее правое окно" after={windowPosition(car.windows?.passenger)} />
            <CellSimple height="compact" title="Заднее левое окно" after={windowPosition(car.windows?.rear_left)} />
            <CellSimple height="compact" title="Заднее правое окно" after={windowPosition(car.windows?.rear_right)} />
          </CellList>
          <Diagnostics car={car} />
          <div className="tyres">
            <Tyre label="Переднее левое" value={car.tyres_kpa?.fl} warning={car.tyre_warnings?.fl} />
            <Tyre label="Переднее правое" value={car.tyres_kpa?.fr} warning={car.tyre_warnings?.fr} />
            <Tyre label="Заднее левое" value={car.tyres_kpa?.rl} warning={car.tyre_warnings?.rl} />
            <Tyre label="Заднее правое" value={car.tyres_kpa?.rr} warning={car.tyre_warnings?.rr} />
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
          bio={bioOn}
          skip={skip}
          preview={preview}
          canAddCar={appPlatform === 'web'}
          onClose={() => setAccountOpen(false)}
          onAddCar={appPlatform === 'web' ? () => { setAccountOpen(false); setPairError(''); setPairing(true); } : undefined}
          onChanged={(next) => {
            if (preview) {
              if (next?.pinOn != null) setPinOn(next.pinOn);
              if (next?.skip != null) setSkip(next.skip);
              if (next?.bio != null) setBioOn(next.bio);
              return;
            }
            if (next?.bio != null) setBioOn(next.bio);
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
      {pairing && phase === 'ready' && appPlatform === 'web' && createPortal(
        <div className="sheet-back" onPointerDown={(event) => event.target === event.currentTarget && setPairing(false)}>
          <div className="sheet account" role="dialog" aria-label="Добавить автомобиль" onPointerDown={(event: PointerEvent) => event.stopPropagation()}>
            <div className="journal-head">
              <Typography.Text variant="title">Добавить автомобиль</Typography.Text>
              <Button variant="secondary" onClick={() => setPairing(false)}>
                Закрыть
              </Button>
            </div>
            <div className="journal-body account-body">
              <QRScanner busy={pairBusy} onCode={pairFromScan} />
              {pairError && (
                <Typography.Text variant="body" color="secondary">
                  {pairError}
                </Typography.Text>
              )}
            </div>
          </div>
        </div>,
        overlayRoot(),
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

const WEB_SHELL_KEY = 'q05-web-shell';

type WebShell = {
  name: string;
  userID: string;
  until: string;
  cars: Car[];
  selected: string;
  at: number;
};

function readWebShell(): WebShell | null {
  try {
    const raw = localStorage.getItem(WEB_SHELL_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as WebShell;
    if (!parsed || !Array.isArray(parsed.cars)) return null;
    if (Date.now() - (parsed.at || 0) > 7 * 24 * 60 * 60 * 1000) return null;
    return parsed;
  } catch {
    return null;
  }
}

function writeWebShell(next: Omit<WebShell, 'at'>) {
  try {
    localStorage.setItem(WEB_SHELL_KEY, JSON.stringify({ ...next, at: Date.now() }));
  } catch {
    /* quota / private mode */
  }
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

type ToastItem = { id: number; ok: boolean | null; text: string; leaving: boolean };

function useToasts() {
  const [items, setItems] = useState<ToastItem[]>([]);
  const seq = useRef(0);
  const timers = useRef<number[]>([]);
  useEffect(() => () => {
    timers.current.forEach((id) => window.clearTimeout(id));
  }, []);
  const push = useCallback((ok: boolean | null, text: string) => {
    const next = ++seq.current;
    setItems((list) => [{ id: next, ok, text, leaving: false }, ...list].slice(0, 4));
    timers.current.push(window.setTimeout(() => {
      setItems((list) => list.map((item) => (item.id === next ? { ...item, leaving: true } : item)));
    }, ok === null ? 7600 : 2800));
    timers.current.push(window.setTimeout(() => {
      setItems((list) => list.filter((item) => item.id !== next));
    }, ok === null ? 8000 : 3200));
  }, []);
  return [items, push] as const;
}

function ToastStack({ items }: { items: ToastItem[] }) {
  if (items.length === 0) return null;
  return createPortal(
    <div className="toasts" aria-live="polite">
      {items.map((item, index) => (
        <div key={item.id} className={item.leaving ? 'toast leaving' : 'toast'} style={{ ['--slot' as string]: index }}>
          <span className={item.ok === null ? 'toast-mark warning' : item.ok ? 'toast-mark ok' : 'toast-mark bad'} aria-hidden="true">
            {item.ok === null ? '!' : item.ok ? (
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

const accessIcons = {
  lock: 'M7 10V7a5 5 0 0 1 10 0v3 M6 10h12a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-8a1 1 0 0 1 1-1 M12 14v2',
  unlock: 'M7 10V7a5 5 0 0 1 9.6-2 M6 10h12a1 1 0 0 1 1 1v8a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1v-8a1 1 0 0 1 1-1 M12 14v2',
  trunk: 'M3 17v-5l3-5h12l3 5v5H3Zm0 0v2m18-2v2M3 12h18M7 15h2m6 0h2',
  'trunk-open': 'M3 17v-5h18v5H3Zm0 0v2m18-2v2M3 12l3-5 12-4M7 15h2m6 0h2',
  windows: 'M3 18l2-7 6-5h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H3Z',
  'windows-vent': 'M3 18l2-7 6-5h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H3Zm3-7h15',
  'windows-open': 'M3 18l2-7 6-5h9a1 1 0 0 1 1 1v10a1 1 0 0 1-1 1H3Zm1-3h17',
  unknown: 'M9 8a3 3 0 1 1 5 2.3c-1.3 1-2 1.7-2 3.7m0 4h.01',
};

function AccessButton({
  label,
  icon,
  action,
  command,
  disabled,
  onCommand,
  hold = false,
}: {
  label: string;
  icon: keyof typeof accessIcons;
  action: string;
  command?: Command;
  disabled: boolean;
  onCommand: (command: Command) => Promise<boolean>;
  hold?: boolean;
}) {
  const className = 'relative isolate flex min-h-[102px] min-w-0 flex-col items-center justify-center gap-1 overflow-hidden rounded-[20px] border border-solid border-(--card-border) bg-(--background-card) px-1.5 py-3 font-[inherit] text-(--text-primary) focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-(--text-themed) enabled:cursor-pointer';
  const actionText = command ? action : 'Недоступно';
  const description = `${label}. ${actionText}.${hold && command ? ' Удерживайте кнопку.' : ''}`;
  const face = (
    <span className="relative z-10 flex flex-col items-center gap-1 leading-tight">
      <svg className="mb-1 size-5 text-(--text-themed)" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        <path d={accessIcons[icon]} />
      </svg>
      <span className="text-sm font-semibold">{label}</span>
      <span className="mt-1 text-xs font-semibold text-(--text-themed)">{actionText}</span>
    </span>
  );
  const onPress = () => { if (command) void onCommand(command); };
  const inactive = disabled || !command;

  if (hold) {
    return (
      <HoldButton key={command?.code} className={className} label={description} disabled={inactive} onHold={onPress}>
        {face}
      </HoldButton>
    );
  }
  return (
    <button type="button" className={className} aria-label={description} disabled={inactive} onClick={onPress}>
      {face}
    </button>
  );
}

function StatusPair({
  openLabel,
  closeLabel,
  openState = '',
  closeState = '',
  current,
  disabled,
  onOpen,
  onClose,
}: {
  openLabel: string;
  closeLabel: string;
  openState?: string;
  closeState?: string;
  current: Side;
  disabled: boolean;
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
        onPress={onOpen}
      />
      <PairButton
        label={closeLabel}
        state={current === 'close' ? closeState : ''}
        active={current === 'close'}
        disabled={disabled || !onClose}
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
  onPress,
}: {
  label: string;
  state: string;
  active: boolean;
  disabled: boolean;
  onPress?: () => void;
}) {
  const face = (
    <span className="face">
      {label}
      {state ? <small>{state}</small> : null}
    </span>
  );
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

function HoldButton({
  disabled,
  pressed,
  onHold,
  children,
  className,
  label,
}: {
  disabled: boolean;
  pressed?: boolean;
  onHold: () => void;
  children: ReactNode;
  className?: string;
  label?: string;
}) {
  const timer = useRef<number | null>(null);
  const [armed, setArmed] = useState(false);

  function stop() {
    if (timer.current != null) window.clearTimeout(timer.current);
    timer.current = null;
    setArmed(false);
  }

  useLayoutEffect(() => stop, [disabled]);

  function start(event: PointerEvent<HTMLButtonElement>) {
    if (disabled) return;
    if (event.button !== 0) return;
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {
      /* the timer still covers the hold when capture is unavailable */
    }
    arm();
  }

  function arm() {
    if (timer.current !== null) return;
    setArmed(true);
    timer.current = window.setTimeout(() => {
      timer.current = null;
      setArmed(false);
      onHold();
      tap('medium');
    }, 1000);
  }

  const props: ButtonHTMLAttributes<HTMLButtonElement> = {
    className: [className, pressed && 'is-current', 'holdable', armed && 'arming'].filter(Boolean).join(' '),
    'aria-label': label,
    'aria-pressed': pressed,
    disabled,
    onPointerDown: start,
    onPointerUp: stop,
    onPointerCancel: stop,
    onLostPointerCapture: stop,
    onBlur: stop,
    onKeyDown: (event) => {
      if (event.key !== ' ' && event.key !== 'Enter') return;
      event.preventDefault();
      if (!event.repeat && !disabled) arm();
    },
    onKeyUp: (event) => {
      if (event.key === ' ' || event.key === 'Enter') stop();
    },
    onContextMenu: (event) => event.preventDefault(),
    onClick: (event) => event.preventDefault(),
  };

  if (className) return <button type="button" {...props}>{children}</button>;
  return <Button stretched size="medium" variant="secondary" {...props}>{children}</Button>;
}

function Tyre({ label, value, warning }: { label: string; value?: number | null; warning?: number | null }) {
  return (
    <div className="tyre">
      <span>{label}</span>
      <b>{typeof value === 'number' ? `${(value / 100).toFixed(1)} бар` : '—'}</b>
      <span>{typeof warning !== 'number' ? 'Предупреждение: нет данных' : warning === 0 ? 'Предупреждений нет' : `Предупреждение: код ${warning}`}</span>
    </div>
  );
}

function onOff(value: boolean | undefined) {
  return value === undefined ? '—' : value ? 'Вкл' : 'Выкл';
}

function seatHeatCode(value: number | undefined) {
  return value === undefined ? '—' : value === 0 ? 'Выкл' : `Код ${value}`;
}

function windowPosition(value: number | boolean | null | undefined) {
  if (typeof value !== 'number' || value < 0 || value > 100) return '—';
  return value === 0 ? 'Закрыто' : `Положение: ${value}`;
}

function flagState(value: boolean | undefined, on: string, off: string) {
  if (value === true) return { text: on, current: 'open' as Side };
  if (value === false) return { text: off, current: 'close' as Side };
  return { text: 'нет данных', current: null as Side };
}

function windowState(windows?: Sides): Side {
  const values = [windows?.driver, windows?.passenger, windows?.rear_left, windows?.rear_right];
  const degrees = values.filter((value): value is number => typeof value === 'number' && value >= 0 && value <= 100);
  if (degrees.length === 0) return null;
  if (degrees.some((value) => value === 100)) return 'open';
  if (degrees.some((value) => value > 0)) return 'vent';
  return 'close';
}

function notices(car: Car) {
  const lines: string[] = [];
  const add = (text: string, ...keys: string[]) => {
    const times = keys.map((key) => car.state_changed_at?.[key]).filter((value): value is string => Boolean(value) && Number.isFinite(Date.parse(value!)));
    const latest = times.reduce((a, b) => Date.parse(a) > Date.parse(b) ? a : b, '');
    const when = latest ? new Date(latest).toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' }) : '';
    lines.push(when ? `${text} · ${when}` : text);
  };
  if (car.ignition_on === true) add('Зажигание включено', 'ignition_on');
  if (car.ignition_on === false) add('Зажигание выключено', 'ignition_on');
  if (car.power_off === false) add('Питание включено', 'power_off');
  if (car.power_off === true && car.ignition_on !== false) add('Питание выключено', 'power_off');
  if (car.climate_on) {
    const set = shownSetpoint(car.climate_set);
    add(set != null ? `Климат включён, ${formatDegrees(set)}` : 'Климат включён', 'climate_on');
  }
  const doors: [keyof Sides, string][] = [
    ['driver', 'Открыта водительская дверь'],
    ['passenger', 'Открыта пассажирская дверь'],
    ['rear_left', 'Открыта задняя левая дверь'],
    ['rear_right', 'Открыта задняя правая дверь'],
  ];
  for (const [key, label] of doors) {
    if (car.doors?.[key] === true) add(label, `doors.${key}`);
  }
  if (car.trunk_open) add('Багажник открыт', 'trunk_open');
  if (car.hood_open) add('Капот открыт', 'hood_open');
  if (car.high_beam) add('Включён дальний свет', 'high_beam');
  else if (car.low_beam) add('Включён ближний свет', 'low_beam');
  if (car.rear_defrost) add('Включён обогрев заднего стекла', 'rear_defrost');
  const tyreLabels: [keyof Tyres, string][] = [['fl', 'переднее левое'], ['fr', 'переднее правое'], ['rl', 'заднее левое'], ['rr', 'заднее правое']];
  for (const [key, label] of tyreLabels) {
    const warning = car.tyre_warnings?.[key];
    if (typeof warning === 'number' && warning !== 0) add(`Предупреждение шины: ${label}, код ${warning}`, `tyre_warnings.${key}`);
  }
  const openWindows = (['driver', 'passenger', 'rear_left', 'rear_right'] as const).filter((key) => {
    const value = car.windows?.[key];
    return typeof value === 'number' && value > 0 && value <= 100;
  });
  if (openWindows.length) add('Окна открыты или приоткрыты', ...openWindows.map((key) => `windows.${key}`));
  if (lines.length === 0) lines.push('Всё закрыто');
  return lines;
}

function shownSetpoint(value: number | undefined) {
  if (typeof value !== 'number') return null;
  if (value >= 17.5 && value <= 32.5) return value;
  return null;
}

function formatChargeLeft(minutes: number) {
  const mins = Math.max(0, Math.round(minutes));
  if (mins < 60) return `${mins} мин`;
  const hours = Math.floor(mins / 60);
  const rest = mins % 60;
  const hourWord = hours % 10 === 1 && hours % 100 !== 11
    ? 'час'
    : hours % 10 >= 2 && hours % 10 <= 4 && (hours % 100 < 10 || hours % 100 >= 20)
      ? 'часа'
      : 'часов';
  if (rest === 0) return `${hours} ${hourWord}`;
  return `${hours} ${hourWord} ${rest} мин`;
}

function formatDegrees(value: number) {
  if (value === 17.5) return 'Lo';
  if (value === 32.5) return 'Hi';
  return `${Number.isInteger(value) ? String(value) : value.toFixed(1)}°`;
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
  if (car.phase === 'stale') return 'Нет связи';
  return 'Ожидание';
}

function CarTimestamp({ kind, value }: { kind: 'report' | 'event'; value?: string }) {
  const report = kind === 'report';
  const label = report ? 'Последний отчёт' : 'Событие получено';
  const date = value ? new Date(value) : null;
  const when = date && !Number.isNaN(date.getTime()) ? date : null;
  const day = when?.toLocaleDateString('ru-RU', { day: '2-digit', month: '2-digit' });
  const time = when?.toLocaleTimeString('ru-RU', { hour: '2-digit', minute: '2-digit' });
  const description = when ? `${label}: ${when.toLocaleDateString('ru-RU')} ${time}` : `${label}: данных пока нет`;
  return (
    <span className="car-time" title={description} role="img" aria-label={description}>
      <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
        {report ? <path d="M4 2h6l2 2v10H4zM6 7h4M6 10h4" /> : <path d="M9 2 4 9h4l-1 5 5-7H8z" />}
      </svg>
      {when ? <time dateTime={when.toISOString()}>{day} {time}</time> : '—'}
    </span>
  );
}

function volts(value?: number) {
  if (typeof value !== 'number') return '—';
  return `${value.toFixed(1)} В`;
}

function tap(style: 'light' | 'medium') {
  try {
    webApp?.HapticFeedback?.impactOccurred(style);
  } catch {
    /* desktop and web have no haptics */
  }
}

const sampleCar: Car = {
  car_id: 'preview',
  model: 'b216',
  online: true,
  phase: 'online',
  updated_at: new Date(Date.now() - 2 * 60_000).toISOString(),
  event_received_at: new Date(Date.now() - 5 * 60_000).toISOString(),
  state_changed_at: Object.fromEntries(['ignition_on', 'power_off', 'climate_on', 'doors.driver', 'trunk_open', 'low_beam'].map((key) => [key, new Date(Date.now() - 10 * 60_000).toISOString()])),
  vin: 'LS4STAND0EMUL001',
  soc: 61,
  range_km: 240,
  odometer_km: 10,
  outside_c: 8,
  cabin_c: 22,
  ignition_on: true,
  shift_position: 7,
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
    { code: 'WindowSlit', label: 'Проветрить окна' },
    { code: 'CloseWindow', label: 'Закрыть окна' },
    { code: 'UnlockDoor', label: 'Открыть двери' },
    { code: 'LockDoor', label: 'Закрыть двери' },
    { code: 'RemoteSearchCar', label: 'Погудеть' },
    { code: 'OpenAir', label: 'Климат 23°' },
    { code: 'CloseAir', label: 'Выключить климат' },
    { code: 'RearDefrostCtl', label: 'Обогрев заднего стекла' },
    { code: 'OpenTrunk', label: 'Открыть багажник' },
    { code: 'CloseTrunk', label: 'Закрыть багажник' },
  ],
};
