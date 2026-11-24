import { useEffect, useState, type PointerEvent } from 'react';
import { createPortal } from 'react-dom';
import { Button, Typography } from '@maxhub/max-ui';
import { PlaceMap } from './map';
import { appFetch } from './platform';

export type MenuCar = { car_id: string; model: string; title?: string; phase: string; updated_at?: string };

export function overlayRoot() {
  return document.querySelector('#root [class*="MaxUI"]') ?? document.body;
}

type Page = 'commands' | 'people' | 'trips' | 'charges';

function carTitle(car: MenuCar) {
  if (car.title) return car.title;
  return car.model ? car.model.toUpperCase() : 'Автомобиль';
}

function carStatus(car: MenuCar) {
  if (car.phase === 'online') return 'На связи';
  if (car.updated_at) {
    const when = new Date(car.updated_at);
    if (!Number.isNaN(when.getTime())) {
      return when.toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
    }
  }
  return 'Ожидание';
}

const titles: Record<Page, string> = {
  commands: 'История',
  people: 'Пользователи',
  trips: 'Поездки',
  charges: 'Зарядки',
};

export function Drawer({
  cars,
  active,
  onPick,
  onOpen,
  onAccount,
  onClose,
}: {
  cars: MenuCar[];
  active: string;
  onPick: (id: string) => void;
  onOpen: (page: Page) => void;
  onAccount: () => void;
  onClose: () => void;
}) {
  const [listOpen, setListOpen] = useState(false);
  const current = cars.find((car) => car.car_id === active) ?? cars[0];
  return createPortal(
    <div className="drawer-back" onPointerDown={outside(onClose)}>
      <div className="overlay-frame" onPointerDown={outside(onClose)}>
      <aside className="drawer" role="dialog" aria-label="Меню" onPointerDown={keep}>
        <div className="drawer-main">
        <Typography.Text variant="description" color="secondary">
          Автомобили
        </Typography.Text>
        <div className={listOpen ? 'car-drop open' : 'car-drop'}>
          {current && (
            <button
              type="button"
              className="car-pick on"
              aria-expanded={listOpen}
              aria-current="true"
              onClick={() => setListOpen((open) => !open)}
            >
              <b>{carTitle(current)}</b>
              <span>
                <small>{carStatus(current)}</small>
                <i className="chev" aria-hidden="true" />
              </span>
            </button>
          )}
          {listOpen && (
            <div className="car-list" role="listbox">
              {cars.map((car) => (
                <button
                  key={car.car_id}
                  type="button"
                  role="option"
                  aria-selected={car.car_id === active}
                  className={car.car_id === active ? 'car-pick on' : 'car-pick'}
                  onClick={() => {
                    setListOpen(false);
                    onPick(car.car_id);
                  }}
                >
                  <b>{carTitle(car)}</b>
                  <small>{carStatus(car)}</small>
                </button>
              ))}
            </div>
          )}
        </div>
        <nav className="drawer-nav">
          {(Object.keys(titles) as Page[]).map((page) => (
            <button key={page} type="button" onClick={() => onOpen(page)}>
              {titles[page]}
            </button>
          ))}
        </nav>
        </div>
        <button type="button" className="drawer-account" onClick={onAccount}>
          Аккаунт
        </button>
      </aside>
      </div>
    </div>,
    overlayRoot(),
  );
}

function outside(onClose: () => void) {
  return (event: PointerEvent<HTMLDivElement>) => {
    if (event.target === event.currentTarget) onClose();
  };
}

function keep(event: PointerEvent<HTMLElement>) {
  event.stopPropagation();
}

export function Journal({
  page,
  carID,
  preview,
  onClose,
}: {
  page: Page;
  carID: string;
  preview: boolean;
  onClose: () => void;
}) {
  const [days, setDays] = useState(7);
  const [body, setBody] = useState<Record<string, unknown> | null>(preview ? sample(page) : null);
  const [error, setError] = useState('');
  const [openTrip, setOpenTrip] = useState(0);

  useEffect(() => {
    if (preview) {
      setBody(sample(page));
      return;
    }
    let stop = false;
    setError('');
    const url = `/app/api/journal?car_id=${encodeURIComponent(carID)}&part=${page}&days=${days}`;
    function refresh() { void appFetch(url, { credentials: 'same-origin' })
      .then(async (res) => {
        if (!res.ok) throw new Error((await res.text()).trim() || 'Журнал не открылся');
        return res.json() as Promise<Record<string, unknown>>;
      })
      .then((next) => {
        if (!stop) setBody(next);
      })
      .catch((err: unknown) => {
        if (!stop) setError(err instanceof Error ? err.message : 'Журнал не открылся');
      });
    }
    refresh();
    const timer = page === 'commands' ? window.setInterval(() => { if (!document.hidden) refresh(); }, 1000) : undefined;
    return () => {
      stop = true;
      if (timer !== undefined) window.clearInterval(timer);
    };
  }, [carID, days, page, preview]);

  const period = page === 'trips' || page === 'charges';
  return createPortal(
    <div className="sheet-back" onPointerDown={outside(onClose)}>
      <div className="sheet journal" role="dialog" aria-label={titles[page]} onPointerDown={keep}>
        <div className="journal-head">
          <Typography.Text variant="title">{titles[page]}</Typography.Text>
          <Button variant="secondary" onClick={onClose}>
            Закрыть
          </Button>
        </div>
        {period && (
          <div className="chips">
            {[1, 7, 30].map((value) => (
              <button key={value} type="button" className={days === value ? 'on' : ''} onClick={() => setDays(value)}>
                {value === 1 ? 'сутки' : `${value} дн.`}
              </button>
            ))}
          </div>
        )}
        {error && <p className="notice">{error}</p>}
        <div className="journal-body">
          {page === 'commands' && <CommandList rows={asList(body?.commands)} />}
          {page === 'people' && <PeopleList rows={asList(body?.people)} />}
          {page === 'trips' && <TripList rows={asList(body?.trips)} open={openTrip} onOpen={setOpenTrip} />}
          {page === 'charges' && <ChargeList rows={asList(body?.charges)} />}
        </div>
      </div>
    </div>,
    overlayRoot(),
  );
}

function CommandList({ rows }: { rows: Record<string, unknown>[] }) {
  if (rows.length === 0) return <p className="notice dim">Команд пока нет.</p>;
  return (
    <ul className="journal-list">
      {rows.map((row, index) => (
        <li key={index}>
          <b>{text(row.label)}</b>
          <span>{text(row.name)}</span>
          {typeof row.status === 'string' && row.status !== '' && <span>{commandStatus(row.status)}</span>}
          <small>{when(row.at)}</small>
          {typeof row.status === 'string' && row.status !== '' && typeof row.updated_at === 'string' && typeof row.at === 'string' && Date.parse(row.updated_at) - Date.parse(row.at) >= 1000 && <small>Обновлено: {when(row.updated_at)}</small>}
        </li>
      ))}
    </ul>
  );
}

function commandStatus(status: string) {
  return ({ pending: 'Ожидаем ответ', unknown: 'Результат неизвестен', confirmed: 'Подтверждена', rejected: 'Отклонена', incomplete: 'Не завершена' } as Record<string, string>)[status] ?? status;
}

function PeopleList({ rows }: { rows: Record<string, unknown>[] }) {
  if (rows.length === 0) return <p className="notice dim">Пользователей пока нет.</p>;
  return (
    <ul className="journal-list">
      {rows.map((row, index) => (
        <li key={index}>
          <b>{text(row.name)}</b>
          <small>{row.since ? `с ${when(row.since)}` : 'владелец'}</small>
        </li>
      ))}
    </ul>
  );
}

function TripList({
  rows,
  open,
  onOpen,
}: {
  rows: Record<string, unknown>[];
  open: number;
  onOpen: (index: number) => void;
}) {
  const [study, setStudy] = useState<[number, number][] | null>(null);
  if (rows.length === 0) return <p className="notice dim">За этот срок поездок нет. Точки начнут копиться со следующих отчётов.</p>;
  return (
    <ul className="journal-list">
      {rows.map((row, index) => {
        const from = num(row.soc_from);
        const to = num(row.soc_to);
        const spent = from != null && to != null && from > to ? from - to : null;
        const path = pathOf(row.path);
        return (
          <li key={index}>
            <button type="button" className="trip" onClick={() => onOpen(index)}>
              <b>{num(row.km)?.toFixed(1) ?? '—'} км</b>
              <span>
                {when(row.start)} — {when(row.end)}
              </span>
              <small>{spent != null ? `заряд −${spent.toFixed(0)}%` : 'заряд без данных'} · кВт·ч в отчёте нет</small>
            </button>
            {open === index && path.length > 1 && (
              <button type="button" className="trip-map" aria-label="Открыть поездку на карте" onClick={() => setStudy(path)}>
                <PlaceMap lat={path[0][0]} lng={path[0][1]} zoom={14} path={path} />
              </button>
            )}
          </li>
        );
      })}
      {study && createPortal(
        <div className="map-screen" role="dialog" aria-label="Поездка">
          <PlaceMap lat={study[0][0]} lng={study[0][1]} zoom={14} path={study} gesture />
          <div className="map-tools">
            <Button size="large" onClick={() => setStudy(null)}>
              Закрыть
            </Button>
          </div>
        </div>,
        overlayRoot(),
      )}
    </ul>
  );
}

function ChargeList({ rows }: { rows: Record<string, unknown>[] }) {
  if (rows.length === 0) return <p className="notice dim">За этот срок зарядок нет. Сессия появится, когда отчёт покажет зарядку.</p>;
  return (
    <ul className="journal-list">
      {rows.map((row, index) => {
        const start = row.start ? new Date(String(row.start)) : null;
        const end = row.end ? new Date(String(row.end)) : null;
        const minutes = start && end && !Number.isNaN(end.getTime()) ? Math.max(1, Math.round((end.getTime() - start.getTime()) / 60000)) : null;
        const min = num(row.power_min);
        const avg = num(row.power_avg);
        const max = num(row.power_max);
        return (
          <li key={index}>
            <b>{text(row.kind) || 'Зарядка'}</b>
            <span>{when(row.start)}{end ? ` — ${when(row.end)}` : ' — идёт'}</span>
            <small>
              {minutes ? formatDurationMinutes(minutes) : 'длительность считается'}
              {min != null ? ` · ${min.toFixed(1)} / ${avg?.toFixed(1)} / ${max?.toFixed(1)} кВт` : ' · мощность без данных'}
            </small>
            {num(row.lat) != null && num(row.lng) != null && (
              <div className="trip-map">
                <PlaceMap lat={num(row.lat) as number} lng={num(row.lng) as number} zoom={15} />
              </div>
            )}
          </li>
        );
      })}
    </ul>
  );
}

function asList(value: unknown) {
  return Array.isArray(value) ? (value as Record<string, unknown>[]) : [];
}

function text(value: unknown) {
  return typeof value === 'string' ? value : '';
}

function num(value: unknown) {
  return typeof value === 'number' ? value : null;
}

function formatDurationMinutes(total: number) {
  const mins = Math.max(0, Math.round(total));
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

function when(value: unknown) {
  if (typeof value !== 'string') return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return date.toLocaleString('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function pathOf(value: unknown): [number, number][] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item) => {
    if (!Array.isArray(item) || item.length < 2) return [];
    const lat = Number(item[0]);
    const lng = Number(item[1]);
    if (!Number.isFinite(lat) || !Number.isFinite(lng)) return [];
    return [[lat, lng] as [number, number]];
  });
}

function sample(page: Page): Record<string, unknown> {
  const at = new Date().toISOString();
  if (page === 'commands') {
    return { commands: [{ at, label: 'Закрыть двери', name: 'Павел' }] };
  }
  if (page === 'people') {
    return { people: [{ name: 'Павел', since: at }, { name: 'Анна', since: at }] };
  }
  if (page === 'trips') {
    return {
      trips: [
        {
          start: at,
          end: at,
          km: 12.4,
          soc_from: 80,
          soc_to: 71,
          path: [
            [55.751, 37.618],
            [55.758, 37.632],
            [55.766, 37.641],
          ],
        },
      ],
    };
  }
  return {
    charges: [{ start: at, end: at, kind: 'AC', power_min: 6.2, power_avg: 6.8, power_max: 7.4, lat: 55.75, lng: 37.62 }],
  };
}
