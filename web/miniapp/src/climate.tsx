import { useEffect, useState } from 'react';
import { Button, Typography } from '@maxhub/max-ui';

export type SeatLevels = {
  driverHeat: number;
  driverVent: number;
  passengerHeat: number;
  passengerVent: number;
};

export type AirTask = {
  id: string;
  time: string;
  weeks: string;
  celsius: number;
  active: boolean;
};

const dayNames = ['Пн', 'Вт', 'Ср', 'Чт', 'Пт', 'Сб', 'Вс'];

function clampLevel(value: number | undefined) {
  if (typeof value !== 'number' || value < 0) return 0;
  if (value > 3) return 3;
  return Math.round(value);
}

export function seatLevels(car?: {
  seat_heat_driver?: number;
  seat_heat_passenger?: number;
  seat_vent_driver?: number;
  seat_vent_passenger?: number;
}): SeatLevels {
  return {
    driverHeat: clampLevel(car?.seat_heat_driver),
    driverVent: clampLevel(car?.seat_vent_driver),
    passengerHeat: clampLevel(car?.seat_heat_passenger),
    passengerVent: clampLevel(car?.seat_vent_passenger),
  };
}

export function sameSeats(a: SeatLevels, b: SeatLevels) {
  return a.driverHeat === b.driverHeat && a.driverVent === b.driverVent && a.passengerHeat === b.passengerHeat && a.passengerVent === b.passengerVent;
}

function cycle(levels: SeatLevels, seat: 'driver' | 'passenger', mode: 'heat' | 'vent'): SeatLevels {
  const next = { ...levels, driverHeat: 0, driverVent: 0, passengerHeat: 0, passengerVent: 0 };
  if (mode === 'heat') {
    next.driverHeat = levels.driverHeat;
    next.passengerHeat = levels.passengerHeat;
    const key = seat === 'driver' ? 'driverHeat' : 'passengerHeat';
    next[key] = (levels[key] + 1) % 4;
  } else {
    next.driverVent = levels.driverVent;
    next.passengerVent = levels.passengerVent;
    const key = seat === 'driver' ? 'driverVent' : 'passengerVent';
    next[key] = (levels[key] + 1) % 4;
  }
  return next;
}

function seatToast(seat: 'driver' | 'passenger', mode: 'heat' | 'vent', level: number) {
  const who = seat === 'driver' ? 'Водитель' : 'Пассажир';
  if (level === 0) return `${who}: выключено`;
  return `${who}: ${mode === 'heat' ? 'обогрев' : 'вентиляция'} ${level}`;
}

export function SeatControls({
  levels,
  disabled,
  onChange,
}: {
  levels: SeatLevels;
  disabled: boolean;
  onChange: (next: SeatLevels, label: string, mode: 'heat' | 'vent') => void;
}) {
  return (
    <div className="seat-list">
      <SeatRow title="Водитель" seat="driver" levels={levels} disabled={disabled} onChange={onChange} />
      <SeatRow title="Пассажир" seat="passenger" levels={levels} disabled={disabled} onChange={onChange} />
    </div>
  );
}

function SeatRow({
  title,
  seat,
  levels,
  disabled,
  onChange,
}: {
  title: string;
  seat: 'driver' | 'passenger';
  levels: SeatLevels;
  disabled: boolean;
  onChange: (next: SeatLevels, label: string, mode: 'heat' | 'vent') => void;
}) {
  const heat = seat === 'driver' ? levels.driverHeat : levels.passengerHeat;
  const vent = seat === 'driver' ? levels.driverVent : levels.passengerVent;
  return (
    <div className="seat-row">
      <span>{title}</span>
      <SeatButton
        kind="vent"
        level={vent}
        label={seatToast(seat, 'vent', vent)}
        disabled={disabled}
        onClick={() => {
          const next = cycle(levels, seat, 'vent');
          const level = seat === 'driver' ? next.driverVent : next.passengerVent;
          onChange(next, seatToast(seat, 'vent', level), 'vent');
        }}
      />
      <SeatButton
        kind="heat"
        level={heat}
        label={seatToast(seat, 'heat', heat)}
        disabled={disabled}
        onClick={() => {
          const next = cycle(levels, seat, 'heat');
          const level = seat === 'driver' ? next.driverHeat : next.passengerHeat;
          onChange(next, seatToast(seat, 'heat', level), 'heat');
        }}
      />
    </div>
  );
}

function SeatButton({
  kind,
  level,
  label,
  disabled,
  onClick,
}: {
  kind: 'heat' | 'vent';
  level: number;
  label: string;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      className={level > 0 ? `seat-btn ${kind} on` : `seat-btn ${kind}`}
      aria-label={label}
      aria-pressed={level > 0}
      disabled={disabled}
      onClick={onClick}
    >
      {kind === 'vent' ? <VentIcon /> : <HeatIcon />}
      <span>{kind === 'vent' ? 'вент' : 'обогрев'}</span>
      <i className="bars" aria-hidden="true">
        <b className={level >= 1 ? 'on' : ''} />
        <b className={level >= 2 ? 'on' : ''} />
        <b className={level >= 3 ? 'on' : ''} />
      </i>
    </button>
  );
}

function VentIcon() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      <path d="M4 7c4 0 4 3 8 3s4-3 8-3M4 12c4 0 4 3 8 3s4-3 8-3M4 17c4 0 4 3 8 3s4-3 8-3" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
    </svg>
  );
}

function HeatIcon() {
  return (
    <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
      <path d="M12 3c1 3-2 4-2 7a4 4 0 1 0 6-3c0 3 2 4 2 7a6 6 0 1 1-12 0c0-3 2-4 2-7 1 2 3 2 4-4z" fill="currentColor" />
    </svg>
  );
}

function defaultTasks(): AirTask[] {
  return [
    { id: '1', time: '07:45', weeks: '1,2,3,4,5', celsius: 20, active: false },
    { id: '2', time: '09:00', weeks: '1', celsius: 26, active: false },
    { id: '3', time: '16:00', weeks: '1,3', celsius: 20, active: false },
  ];
}

function planKey(carID: string) {
  return `q05-air-plan:${carID}`;
}

function loadTasks(carID: string): AirTask[] {
  const base = defaultTasks();
  try {
    const raw = localStorage.getItem(planKey(carID));
    if (!raw) return base;
    const parsed = JSON.parse(raw) as AirTask[];
    if (!Array.isArray(parsed)) return base;
    return base.map((item, index) => normalizeTask(parsed[index], item));
  } catch {
    return base;
  }
}

function normalizeTask(value: AirTask | undefined, fallback: AirTask): AirTask {
  if (!value || typeof value !== 'object') return fallback;
  const time = typeof value.time === 'string' && /^\d{2}:\d{2}$/.test(value.time) ? value.time : fallback.time;
  const weeks = typeof value.weeks === 'string' && weekDays(value.weeks).length > 0 ? weekDays(value.weeks).join(',') : fallback.weeks;
  const celsius = typeof value.celsius === 'number' && value.celsius >= 18 && value.celsius <= 32.5 && Number.isInteger(value.celsius * 2) ? value.celsius : fallback.celsius;
  return { id: fallback.id, time, weeks, celsius, active: Boolean(value.active) };
}

function weekDays(weeks: string) {
  const seen = new Set<number>();
  for (const part of weeks.split(',')) {
    const day = Number(part);
    if (day >= 1 && day <= 7) seen.add(day);
  }
  return [...seen].sort((a, b) => a - b);
}

function daysText(weeks: string) {
  const days = weekDays(weeks);
  const key = days.join(',');
  if (key === '1,2,3,4,5,6,7') return 'Каждый день';
  if (key === '1,2,3,4,5') return 'По будням';
  if (key === '6,7') return 'По выходным';
  return days.map((day) => dayNames[day - 1].toLowerCase()).join(', ');
}

export function ScheduleSheet({
  carID,
  disabled,
  onClose,
  onCommit,
}: {
  carID: string;
  disabled: boolean;
  onClose: () => void;
  onCommit: (task: AirTask) => void;
}) {
  const [tasks, setTasks] = useState<AirTask[]>(() => loadTasks(carID));
  const [edit, setEdit] = useState<AirTask | null>(null);

  useEffect(() => {
    setTasks(loadTasks(carID));
    setEdit(null);
  }, [carID]);

  function keep(next: AirTask[]) {
    setTasks(next);
    localStorage.setItem(planKey(carID), JSON.stringify(next));
  }

  function save(task: AirTask) {
    const next = tasks.map((item) => (item.id === task.id ? task : item));
    keep(next);
    onCommit(task);
  }

  return (
    <div className="sheet-back" onPointerDown={(event) => event.target === event.currentTarget && onClose()}>
      <div className="sheet details" role="dialog" aria-label="Расписание климата" onPointerDown={(event) => event.stopPropagation()}>
        <Typography.Text variant="title">Расписание</Typography.Text>
        {edit ? (
          <TaskEditor task={edit} disabled={disabled} onChange={setEdit} onBack={() => setEdit(null)} onSave={() => { save(edit); setEdit(null); }} />
        ) : (
          <>
            <div className="plan-list">
              {tasks.map((task) => (
                <div className="plan-row" key={task.id}>
                  <button type="button" className="plan-main" onClick={() => setEdit(task)}>
                    <b>{task.time}</b>
                    <span>{task.celsius === 32.5 ? 'Hi' : `${task.celsius}°`} · {daysText(task.weeks)}</span>
                  </button>
                  <button
                    type="button"
                    className={task.active ? 'switch on' : 'switch'}
                    role="switch"
                    aria-checked={task.active}
                    aria-label={task.active ? `Выключить ${task.time}` : `Включить ${task.time}`}
                    disabled={disabled}
                    onClick={() => save({ ...task, active: !task.active })}
                  />
                </div>
              ))}
            </div>
            <p className="plan-note">Каждое включение длится 10 минут. Задач может быть три. Из-за сети старт может сдвинуться на 1–2 минуты.</p>
            <Button stretched variant="secondary" onClick={onClose}>Закрыть</Button>
          </>
        )}
      </div>
    </div>
  );
}

function TaskEditor({
  task,
  disabled,
  onChange,
  onBack,
  onSave,
}: {
  task: AirTask;
  disabled: boolean;
  onChange: (task: AirTask) => void;
  onBack: () => void;
  onSave: () => void;
}) {
  const days = weekDays(task.weeks);
  return (
    <>
      <label className="air-line">
        <span>Время</span>
        <input
          className="time-field"
          type="time"
          value={task.time}
          onChange={(event) => onChange({ ...task, time: event.target.value || task.time })}
        />
      </label>
      <div className="air-line">
        <span>Температура</span>
        <div className="stepper">
          <button type="button" aria-label="Холоднее" disabled={task.celsius <= 18} onClick={() => onChange({ ...task, celsius: task.celsius - 0.5 })}>−</button>
          <b>{task.celsius === 32.5 ? 'Hi' : `${task.celsius}°`}</b>
          <button type="button" aria-label="Теплее" disabled={task.celsius >= 32.5} onClick={() => onChange({ ...task, celsius: task.celsius + 0.5 })}>+</button>
        </div>
      </div>
      <div className="day-line">
        <span>Повтор</span>
        <div className="chips">
          {dayNames.map((name, index) => {
            const day = index + 1;
            const on = days.includes(day);
            return (
              <button
                key={name}
                type="button"
                className={on ? 'on' : ''}
                aria-pressed={on}
                onClick={() => {
                  const next = on ? days.filter((item) => item !== day) : [...days, day].sort((a, b) => a - b);
                  if (next.length === 0) return;
                  onChange({ ...task, weeks: next.join(',') });
                }}
              >
                {name}
              </button>
            );
          })}
        </div>
      </div>
      <div className="plan-actions">
        <Button stretched variant="secondary" onClick={onBack}>Назад</Button>
        <Button stretched disabled={disabled || days.length === 0} onClick={onSave}>Сохранить</Button>
      </div>
    </>
  );
}
