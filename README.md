# Q05 / АвтоЧан — своё управление машиной

Открытый контур: свой MQTT/HTTP-сервер, мини-приложение MAX, установщик на голову авто и локальный прокси `q05-link` на TBOX. Заводское облако Changan не требуется после перевода платы в `ENVIRON=test`.

Это **не** официальный продукт производителя. Вы отвечаете за безопасность, доступы и соответствие местному законодательству.

## Что внутри

| Часть | Путь | Назначение |
| --- | --- | --- |
| Сервер | `cmd/server`, `internal/{config,mqtt,fleet,bot,httpapi}` | MQTT-брокер, API, бот MAX, мини-приложение |
| Сертификаты | `cmd/gencerts` | Локальный CA и fingerprint клиентского сертификата |
| Мини-приложение | `web/miniapp` | UI в MAX (React) |
| Прокси на плате | `cmd/link` | `127.0.0.1:8000` (токен) и `127.0.0.1:9961` (MQTT TLS → ваш VPS) |
| APK установщик | `apk/` | Ставит `q05-link` по SSH на `192.168.100.1`, QR привязки, ADB/MCU, сеть |
| APK сеть/ADB | `apk-net/` | Только APN на TBOX и MCU ADB, без удалённого управления |
| Документация | `docs/` | Протокол, архитектура, bring-up |
| Патч клиента | `kit/sidecar/patch_mqtt_mark.py` | Правка метки MQTT у снятого с машины `wttspClient` |

**Не входит (намеренно):** закрытые ключи, прод-конфиги, готовый APK, бинарник заводского `wttspClient`, дампы прошивок.

## Как это устроено (коротко)

1. На TBOX Redis: `ENVIRON=test`, в `ROOT_CERT` / `ROOT_CERT_RU` / `TEST_ROOT_CERT` — **ваш** `ca.crt`. Заводские `CLIENT_CERT` / `CLIENT_KEY` не трогать; при необходимости в `TEST_CLIENT_*` кладётся копия заводских.
2. Заводской `wttspClient` (пропатченный) ходит на `127.0.0.1:8000` и `127.0.0.1:9961`.
3. `q05-link` отвечает за токены сам и пробрасывает MQTT на ваш сервер с `car.crt`/`car.key` (выпускаются на плате через `/v1/issue`).
4. Привязка: QR → `https://ваш-домен/pair/<код|fingerprint>` → бот MAX `?start=` → владелец в Postgres.
5. Команды — из мини-приложения (подпись `initData` MAX), не из «голого» чата.

Подробнее: `docs/ARCHITECTURE.md`, `docs/PROTOCOL.md`, `docs/LOCAL-BRINGUP.md`, `docs/MQTT.md`, `docs/COMMANDS.md`.

## Требования

- Go 1.24+
- Node 20+ (сборка мини-приложения)
- Docker + Docker Compose (прод)
- OpenSSL (сертификаты)
- Android SDK build-tools 34 (сборка APK)
- VPS с публичным DNS, порты **9961** (MQTT TLS), **8443** (issue TLS), **80/443** (HTTPS на HTTP API через nginx/caddy)
- Бот в [MAX](https://max.ru) и токен платформы для мини-приложения

## 1. Сертификаты

```bash
./scripts/gen-certs.sh ваш.домен
# Windows: pwsh ./scripts/gen-certs.ps1 -HostName ваш.домен
```

Положите результат в `certs/`. `ca.key` никуда кроме сервера не копируйте.

Смените `internal/issue/issue.go` → `Gate` на свой секрет **до** сборки `q05-link` и сервера (или задайте тот же `issue_gate` в конфиге сервера; плата шлёт константу из бинарника).

## 2. Конфиг сервера

```bash
cp config/config.example.json config/config.vps.json
# или
cp config/config.vps.example.json config/config.vps.json
```

Заполните:

- `public_url` — `https://ваш.домен`
- `bot_token` — длинная случайная строка
- `max_token` / `max_bot` — из кабинета MAX
- `issue_gate` — тот же, что `issue.Gate` в исходниках
- `database_url` — как в compose
- пути к `certs/`

## 3. Мини-приложение

```bash
cd web/miniapp
npm ci
npm run build
cd ../..
```

Сборка кладётся в `web/miniapp/dist` и вшивается в сервер через `web/miniapp/files.go`.

## 4. Сборка и запуск сервера

```bash
go test ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o q05-server.bin ./cmd/server
docker build -t q05-server:local .
cd config
# config.vps.json рядом с docker-compose.yml
docker compose up -d
```

Снаружи:

- `443` → `127.0.0.1:9962` (мини-приложение, pair, API)
- `9961` и `8443` — напрямую на контейнер (MQTT и issue)

Пример nginx: proxy `/` на `9962`, отдельные stream/listen для 9961/8443 при необходимости.

## 5. Заводской клиент на плате

1. Снимите `/usr/bin/wttspClient` со своей машины (ADB/SSH).
2. `python kit/sidecar/patch_mqtt_mark.py wttspClient` (или `tools/patch_mqtt_mark.py`).
3. Проверьте, что патч применился (скрипт сам ругается, если сигнатура не найдена).

Без этого шага локальный forwarder может не принимать MQTT от клиента.

## 6. Сборка APK

Нужны Android SDK (`ANDROID_HOME` / `%LOCALAPPDATA%\Android\Sdk`), `javac` 17, Go.

В `apk/src/.../MainActivity.java` задайте свой `DEFAULT_HOST` / URL страницы.

```bash
# положите пропатченный wttspClient туда, куда смотрит build_apk.py
# (по умолчанию kit/sidecar/wttspClient), и certs/ca.crt
python apk/build_apk.py
```

На голове авто: установить APK, при необходимости `setprop vecentek.model 1`, открыть приложение → указать сервер → **Подключить** → отсканировать код в MAX.

Кнопки: подключение/откат, мобильная сеть (APN), ADB (MCU mode 1/2).

Только сеть и ADB (без сервера, QR и привязки):

```bash
python apk-net/build_apk.py
# → apk-net/q05-net.apk  (пакет ru.q05.net, ставится рядом с полным установщиком)
```

## 7. Что делает install / restore на Redis

**Install**

- `ENVIRON=test`
- `ROOT_CERT`, `ROOT_CERT_RU`, `TEST_ROOT_CERT` = ваш CA
- `TEST_CLIENT_*` = копия заводских `CLIENT_*`, если тестовых ещё нет
- `CLIENT_CERT` / `CLIENT_KEY` не переписываются

**Restore**

- `ENVIRON` и корневые сертификаты из `stock/`
- удаление `TEST_*`
- заводские клиентские ключи не трогает

Сертификаты для upstream MQTT живут в файлах `car.crt` / `car.key` у `q05-link`.

## 8. Безопасность (минимум)

- Не оставляйте QR привязки на экране без присмотра — кто сканировал первым, тот владелец.
- Включите PIN в мини-приложении.
- Смените `issue.Gate` / `issue_gate`, `bot_token`.
- Не публикуйте `ca.key`, `*.vps.json`, готовый APK с вашим CA без нужды.
- На TBOX часто пустой root по SSH в локалке головы — это угроза при доступе к голове/сети авто, не «из интернета».
- Порт issue (`8443`) знает только тот, у кого gate и возможность поставить APK.

## Структура репозитория

```
cmd/server     wiring: config → mqtt / fleet / bot / httpapi + issue + lab
cmd/gencerts   локальный CA и fingerprint
cmd/link       прокси на TBOX
cmd/fakecar    стенд без машины (опционально)
internal/config   JSON-конфиг
internal/mqtt     брокер MQTT (lab и сессии)
internal/fleet    машины, команды, телеметрия
internal/bot      MAX-бот (miniapp-only UX)
internal/httpapi  HTTP API и мини-приложение
internal/         protocol, vehicle, token, issue, store, max*
web/miniapp    фронт
apk/           исходники установщика (облако + сеть + ADB)
apk-net/       только сеть (APN) и ADB
config/        примеры compose и JSON
docs/          протокол и разбор
kit/sidecar    README + патч метки MQTT
scripts/       генерация сертификатов
stand/         локальный token stub для ноутбука
```

## Лицензия и чужой код

- Код этого репозитория — ваш контур управления; укажите лицензию при публикации.
- `wttspClient` и прочие бинарники с головы/TBOX — собственность производителя; в репозиторий не кладите, патчите у себя локально.
- Библиотеки Go/npm — по их лицензиям (`go.mod`, `package-lock.json`).

## Быстрая проверка без авто

```bash
go test ./cmd/link ./internal/...
# стенд токена
python stand/tokenstub.py
```

Полный прогон MQTT без машины — `cmd/fakecar` / `cmd/tboxemu` (см. код и `docs/`).
