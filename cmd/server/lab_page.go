package main

import "net/http"

const trunkPage = `<!DOCTYPE html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Q05</title>
<link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css">
<style>
  :root { color-scheme: dark; }
  body { margin: 0; font-family: "Segoe UI", sans-serif; background: #0c1218; color: #e8eef4; }
  .wrap { max-width: 980px; margin: 0 auto; padding: 28px 20px 48px; }
  h1 { font-weight: 600; letter-spacing: 0.04em; margin: 0 0 6px; }
  .sub { color: #8ea0b3; margin: 0 0 22px; }
  .stage { display: grid; grid-template-columns: 340px 1fr; gap: 22px; align-items: start; }
  .car-card, .stats, #map, .cmds { background: #141c26; border: 1px solid #243140; border-radius: 18px; }
  .car-card { padding: 12px 8px 18px; }
  .car-card svg { width: 100%; height: auto; display: block; }
  .stats { padding: 18px 18px 8px; display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  .stat { background: #0e1620; border-radius: 14px; padding: 12px 14px; }
  .stat b { display: block; font-size: 1.45rem; font-weight: 600; margin-top: 2px; }
  .stat span { color: #8ea0b3; font-size: 0.82rem; }
  .wide { grid-column: 1 / -1; }
  .bar { height: 10px; background: #243140; border-radius: 99px; overflow: hidden; margin-top: 8px; }
  .bar i { display: block; height: 100%; width: 0; background: linear-gradient(90deg, #1f8f5f, #7dffb3); }
  #open-list { margin: 4px 0 12px; color: #d7e4f1; }
  #map { height: 340px; margin-top: 22px; }
  .cmds { margin-top: 22px; padding: 16px; }
  button { font-size: 1rem; padding: 0.7rem 1rem; margin: 0 0.5rem 0.5rem 0; border: 0; border-radius: 10px; cursor: pointer; background: #2f6fed; color: white; }
  button.stop { background: #2a3544; }
  #log { white-space: pre-wrap; margin-top: 8px; color: #c5d4e4; min-height: 1.2em; }
  .door { fill: #1b3e5a; stroke: #9fd6ff; stroke-width: 2; transition: transform .35s ease, fill .35s ease; }
  .door.open { fill: #ffb020; }
  #door-driver.open { transform: rotate(-32deg); transform-origin: 92px 168px; }
  #door-passenger.open { transform: rotate(32deg); transform-origin: 188px 168px; }
  #door-rl.open { transform: rotate(-32deg); transform-origin: 92px 268px; }
  #door-rr.open { transform: rotate(32deg); transform-origin: 188px 268px; }
  #trunk.open, #hood.open { fill: #ffb020; }
  .lamp.on { fill: #fff4c2; }
  .glass { fill: #8fd0ff; opacity: 0.35; }
  text.tyre { fill: #d5e6f5; font-size: 11px; font-family: "Segoe UI", sans-serif; }
  @media (max-width: 800px) { .stage { grid-template-columns: 1fr; } }
</style>
</head>
<body>
<div class="wrap">
  <h1>Q05</h1>
  <p class="sub" id="open-list">Жду телеметрию…</p>
  <div class="stage">
    <div class="car-card">
      <svg viewBox="0 0 280 520">
        <defs>
          <linearGradient id="body" x1="0" y1="0" x2="1" y2="1">
            <stop offset="0" stop-color="#2a6ea0"/>
            <stop offset="1" stop-color="#12324d"/>
          </linearGradient>
        </defs>
        <ellipse cx="78" cy="118" rx="22" ry="36" fill="#111"/>
        <ellipse cx="202" cy="118" rx="22" ry="36" fill="#111"/>
        <ellipse cx="78" cy="400" rx="22" ry="36" fill="#111"/>
        <ellipse cx="202" cy="400" rx="22" ry="36" fill="#111"/>
        <text class="tyre" id="tyre-fl" x="18" y="122">—</text>
        <text class="tyre" id="tyre-fr" x="226" y="122">—</text>
        <text class="tyre" id="tyre-rl" x="18" y="404">—</text>
        <text class="tyre" id="tyre-rr" x="226" y="404">—</text>
        <path d="M92 58 C92 36 188 36 188 58 L198 92 C208 150 208 360 198 430 L188 468 C188 490 92 490 92 468 L82 430 C72 360 72 150 82 92 Z" fill="url(#body)" stroke="#9fd6ff" stroke-width="2"/>
        <path class="glass" d="M104 78 H176 C182 110 182 150 176 168 H104 C98 150 98 110 104 78 Z"/>
        <path class="glass" d="M108 300 H172 C176 330 176 360 172 372 H108 C104 360 104 330 108 300 Z"/>
        <rect id="hood" x="100" y="62" width="80" height="28" rx="8" class="door"/>
        <rect id="door-driver" x="74" y="168" width="22" height="92" rx="6" class="door"/>
        <rect id="door-passenger" x="184" y="168" width="22" height="92" rx="6" class="door"/>
        <rect id="door-rl" x="74" y="268" width="22" height="88" rx="6" class="door"/>
        <rect id="door-rr" x="184" y="268" width="22" height="88" rx="6" class="door"/>
        <rect id="trunk" x="100" y="430" width="80" height="28" rx="8" class="door"/>
        <rect class="lamp" id="lamp-l" x="104" y="48" width="24" height="8" rx="3" fill="#24465f"/>
        <rect class="lamp" id="lamp-r" x="152" y="48" width="24" height="8" rx="3" fill="#24465f"/>
      </svg>
    </div>
    <div class="stats" id="stats"></div>
  </div>
  <div id="map"></div>
  <section class="cmds">
    <button type="button" data-code="OpenWindow" data-label="Открыть окна" data-params='{"openWindDeg":11}'>Открыть окна</button>
    <button type="button" data-code="WindowSlit" data-label="Проветрить окна">Проветрить</button>
    <button type="button" class="stop" data-code="CloseWindow" data-label="Закрыть окна">Закрыть окна</button>
    <button type="button" data-code="DoorLockControl" data-label="Открыть двери" data-params='{"driverDoorLockStatus":1}'>Открыть двери</button>
    <button type="button" class="stop" data-code="DoorLockControl" data-label="Закрыть двери" data-params='{"driverDoorLockStatus":0}'>Закрыть двери</button>
    <button type="button" data-code="RemoteSearchCar" data-label="Погудеть и мигнуть один раз" data-params='{"echoHornTimes":1,"doubleTwinkleTimes":1}'>Погудеть</button>
    <button type="button" data-code="OpenAir" data-label="Включить климат на 23 градуса" data-params='{"airRunTime":10,"airOption":0,"airTemperature":230,"airWind":1,"frontDefrostStatus":0,"airPurifierOpenOrClose":0}'>Климат 23°</button>
    <button type="button" class="stop" data-code="CloseAir" data-label="Выключить климат">Выключить климат</button>
    <button type="button" data-code="ControlPTSCmd" data-label="Открыть багажник" data-params='{"tBOXRemoteTrunk":2}'>Открыть багажник</button>
    <button type="button" class="stop" data-code="ControlPTSCmd" data-label="Закрыть багажник" data-params='{"tBOXRemoteTrunk":1}'>Закрыть багажник</button>
    <div id="log"></div>
  </section>
</div>
<script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script>
<script>
const names = {driver: "водитель", passenger: "пассажир", rear_left: "задняя левая", rear_right: "задняя правая"};
let map, marker;

function text(v, suffix) {
  if (v === undefined || v === null || v === "") return "—";
  return v + (suffix || "");
}

function setOpen(id, open) {
  const el = document.getElementById(id);
  if (!el) return;
  el.classList.toggle("open", open === true);
}

function render(d) {
  const open = [];
  const doors = d.doors || {};
  for (const key of Object.keys(names)) {
    if (doors[key] === true) open.push(names[key]);
  }
  if (d.trunk_open === true) open.push("багажник");
  if (d.hood_open === true) open.push("капот");
  document.getElementById("open-list").textContent = open.length ? "Открыто: " + open.join(", ") : "Двери, капот и багажник закрыты";
  setOpen("door-driver", doors.driver);
  setOpen("door-passenger", doors.passenger);
  setOpen("door-rl", doors.rear_left);
  setOpen("door-rr", doors.rear_right);
  setOpen("trunk", d.trunk_open);
  setOpen("hood", d.hood_open);
  document.getElementById("lamp-l").classList.toggle("on", d.low_beam === true || d.high_beam === true);
  document.getElementById("lamp-r").classList.toggle("on", d.low_beam === true || d.high_beam === true);
  const tyres = d.tyres_kpa || {};
  const bar = (kpa) => kpa == null ? "—" : (kpa / 100).toFixed(1);
  document.getElementById("tyre-fl").textContent = bar(tyres.fl);
  document.getElementById("tyre-fr").textContent = bar(tyres.fr);
  document.getElementById("tyre-rl").textContent = bar(tyres.rl);
  document.getElementById("tyre-rr").textContent = bar(tyres.rr);
  const soc = d.soc == null ? 0 : d.soc;
  const setpoint = d.climate_set === 17.5 ? "Lo" : d.climate_set === 32.5 ? "Hi" : text(d.climate_set, "°");
  const climate = d.climate_on ? "включён, " + setpoint : "выключен";
  const power = d.power_off === true ? "OFF" : (d.power_off === false ? "не OFF" : "—");
  const cards = [
    ["Заряд", text(d.soc, "%"), true],
    ["Запас хода", text(d.range_km, " км")],
    ["Пробег", text(d.odometer_km, " км")],
    ["Скорость", text(d.speed, " км/ч")],
    ["За бортом", text(d.outside_c, "°")],
    ["В салоне", text(d.cabin_c, "°")],
    ["Климат", climate],
    ["Питание", power],
    ["Батарея тяги", text(d.pack_v, " В")],
    ["Бортовая сеть", text(d.aux_v, " В")],
    ["Обогрев стекла", d.defrost ? "включён" : "выключен"]
  ];
  document.getElementById("stats").innerHTML = cards.map((card) => {
    const barHtml = card[2] ? '<div class="bar"><i style="width:' + Math.max(0, Math.min(100, soc)) + '%"></i></div>' : "";
    return '<div class="stat' + (card[2] ? " wide" : "") + '"><span>' + card[0] + '</span><b>' + card[1] + '</b>' + barHtml + '</div>';
  }).join("");
  if (d.gps_ok && typeof d.lat === "number" && typeof d.lng === "number" && window.L) {
    if (!map) {
      map = L.map("map", {zoomControl: true}).setView([d.lat, d.lng], 16);
      L.tileLayer("https://tile.openstreetmap.org/{z}/{x}/{y}.png", {maxZoom: 19, attribution: "&copy; OpenStreetMap"}).addTo(map);
      marker = L.circleMarker([d.lat, d.lng], {radius: 8, color: "#7dffb3", fillColor: "#1f8f5f", fillOpacity: 0.9}).addTo(map);
    } else {
      marker.setLatLng([d.lat, d.lng]);
    }
  }
}

async function refresh() {
  try {
    const res = await fetch("/dashboard");
    if (!res.ok) return;
    render(await res.json());
  } catch (err) {}
}
refresh();
setInterval(refresh, 2000);

const log = document.getElementById("log");
async function latest() {
  const res = await fetch("/result");
  if (!res.ok) return null;
  return res.json();
}
async function send(button) {
  const code = button.dataset.code;
  const label = button.dataset.label;
  if (!confirm(label + "?")) return;
  const before = await latest();
  const stamp = before && before.at ? before.at : "";
  log.textContent = "отправляю " + code + "…";
  const body = {code: code, confirm: true};
  if (button.dataset.params) body.params = JSON.parse(button.dataset.params);
  const res = await fetch("/command", {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify(body)
  });
  const text = await res.text();
  if (!res.ok) { log.textContent = res.status + " " + text; return; }
  for (let i = 0; i < 10; i++) {
    await new Promise((done) => setTimeout(done, 500));
    const reply = await latest();
    if (reply && reply.command === code && reply.at !== stamp) {
      log.textContent = code + " → " + reply.code + (reply.success ? " ok" : " отказ") + (reply.msg ? "\n" + reply.msg : "");
      return;
    }
  }
  log.textContent = res.status + " команда ушла, ответ машины не пришёл\n" + text;
}
for (const button of document.querySelectorAll("button[data-code]")) button.onclick = () => send(button);
</script>
</body>
</html>
`

func handleTrunkPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(trunkPage))
}
