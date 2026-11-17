# Q05 / АвтоЧан — своё управление машиной

Открытый контур: свой MQTT/HTTP-сервер, мини-приложение MAX и Telegram, установщик на голову авто и локальный прокси `q05-link` на TBOX. Заводское облако Changan не требуется после перевода платы в `ENVIRON=test`.

Это **не** официальный продукт производителя. Вы отвечаете за безопасность, доступы и соответствие местному законодательству.

## Что внутри

| Часть | Путь | Назначение |
| --- | --- | --- |
| Сервер | `cmd/server`, `internal/{config,mqtt,fleet,bot,httpapi}` | MQTT-брокер, API, бот MAX, мини-приложение |
| Сертификаты | `cmd/gencerts` | Локальный CA и fingerprint клиентского сертификата |
| Мини-приложение | `web/miniapp` | UI в MAX (React) |
| Прокси на плате | `cmd/link` | `127.0.0.1:8000` (токен), `9961` (commands) и `9962` (data), MQTT TLS → ваш VPS |
| APK установщик | `apk/` | Ставит `q05-link` по SSH на `192.168.100.1`, QR привязки, ADB/MCU, сеть |
| APK сеть/ADB | `apk-net/` | Только APN на TBOX и MCU ADB, без удалённого управления |
| Документация | `docs/` | Протокол, архитектура, bring-up |
| Патч клиента | `kit/sidecar/patch_mqtt_mark.py` | Правка метки MQTT у снятого с машины `wttspClient` |

**Не входит (намеренно):** закрытые ключи, прод-конфиги, готовый APK, бинарник заводского `wttspClient`, дампы прошивок.

## Как это устроено (коротко)

1. На TBOX Redis: `ENVIRON=test`, в `ROOT_CERT` / `ROOT_CERT_RU` / `TEST_ROOT_CERT` — **ваш** `ca.crt`. Заводские `CLIENT_CERT` / `CLIENT_KEY` не трогать; при необходимости в `TEST_CLIENT_*` кладётся копия заводских.
2. Заводской `wttspClient` (пропатченный) ходит на `127.0.0.1:8000`, `127.0.0.1:9961` и `127.0.0.2:9962`.
3. `q05-link` отвечает за токены сам и пробрасывает MQTT на ваш сервер с `car.crt`/`car.key` (выпускаются на плате через `/v1/issue`).

Сначала обновите сервер, затем `q05-link`: новая версия требует подтверждения роли MQTT-канала сервером через TLS ALPN. Старые версии `q05-link` продолжают работать как канал commands. Порты 9961 и 9962 выше локальные; внешний MQTT-порт сервера остаётся прежним.

По умолчанию `q05-link run` передаёт машине только сервер commands. Для включения data используйте `q05-link run --data`; установленная служба запускается без этого флага.
4. Привязка: QR → `https://ваш-домен/pair/<код|fingerprint>` → бот MAX `?start=` → владелец в Postgres.
5. Команды — из мини-приложения (подпись `initData` MAX), не из «голого» чата.

Подробнее: `docs/ARCHITECTURE.md`, `docs/PROTOCOL.md`, `docs/LOCAL-BRINGUP.md`, `docs/MQTT.md`, `docs/COMMANDS.md`.

## Требования

- Go 1.24+
- Node 20.19+ или 22.12+ (сборка мини-приложения)
- Docker + Docker Compose (прод)
- OpenSSL (сертификаты)
- Android SDK build-tools 35.0.0 (сборка APK)
- VPS с публичным DNS, порты **9961** (MQTT TLS), **8443** (issue TLS), **80/443** (HTTPS на HTTP API через nginx/caddy)
- Бот в [MAX](https://max.ru) и токен платформы для мини-приложения

## 1. Сертификаты

```bash
./scripts/gen-certs.sh ваш.домен
# Windows: pwsh ./scripts/gen-certs.ps1 -HostName ваш.домен
```

Положите результат в `certs/`. `ca.key` никуда кроме сервера не копируйте.

При сборке сервера и полного APK задайте одинаковые `Q05_HOST` и `Q05_ISSUE_GATE`. Последний встраивается в `q05-link` и должен совпадать с `issue_gate` сервера. Это значение извлекается из APK и не является полноценным секретом.

## 2. Конфиг сервера

```bash
cp config/config.example.json config/config.vps.json
# или
cp config/config.vps.example.json config/config.vps.json
```

Заполните:

- `public_url` — публичный URL; если поле пустое, используется `https://<Q05_HOST>` из сборки
- `bot_token` — длинная случайная строка
- `max_token` / `max_bot` — токен и имя бота MAX (необязательно)
- `telegram_token` / `telegram_bot` — токен BotFather и имя бота Telegram (необязательно; имя также определяется через API)
- `issue_gate` — тот же `Q05_ISSUE_GATE`, что при сборке APK; если поле пустое, используется значение из сборки сервера
- `database_url` — как в compose
- пути к `certs/`

Telegram: создайте бота через BotFather, укажите публичный HTTPS-адрес сервера в `public_url` и задайте `telegram_token`. В чате бота доступна кнопка запуска Mini App. Если настроены оба бота, страница QR предложит выбрать мессенджер. Аккаунты MAX и Telegram независимы: уже привязанная машина не переносится автоматически. Для long polling Telegram webhook у бота должен быть отключён.

## 3. Мини-приложение

```bash
make frontend
```

Сборка кладётся в `web/miniapp/dist` и вшивается в сервер через `web/miniapp/files.go`. Цели `make build`, `make test` и `make docker` также предварительно собирают мини-приложение.

## 4. Сборка и запуск сервера

```bash
make test
export Q05_HOST=car.example.com
export Q05_ISSUE_GATE=your-unique-gate
make docker
cd config
# config.vps.json рядом с docker-compose.yml
docker compose up -d
```

Для сборки только бинарника используйте `make build`. Архитектуру можно изменить, например: `make build GOARCH=arm64`.

Для переноса на сервер выполните `make archive` (при необходимости укажите `GOARCH=arm64`). Архив `q05-server-linux-amd64.tar.gz` содержит бинарник, Dockerfile, Compose и примеры конфигурации, но не содержит секреты и сертификаты. После распаковки на сервере создайте `config/config.vps.json`, разместите сертификаты в `certs/`, выполните `docker build -t q05-server:local .`, затем запустите Compose из каталога `config`.

Снаружи:

- `443` → `127.0.0.1:9962` (мини-приложение, pair, API)
- `9961` и `8443` — напрямую на контейнер (MQTT и issue)

Пример nginx: proxy `/` на `9962`, отдельные stream/listen для 9961/8443 при необходимости.

### HTTPS через nginx-proxy и Let's Encrypt

Вместо отдельного nginx можно запустить дополнение Compose. Домен должен указывать на VPS, а порты 80 и 443 должны быть свободны и доступны из интернета. Значение `public_url` в `config.vps.json` должно совпадать с `https://` и указанным доменом.

```bash
# Из каталога config; переменные нужны также для последующих команд compose.
export Q05_DOMAIN=ваш.домен
export ACME_EMAIL=you@example.com
docker compose -f docker-compose.yml -f docker-compose.proxy.yml up -d
```

nginx-proxy направляет HTTPS на сервер, а acme-companion автоматически получает и продлевает сертификат Let's Encrypt. Сертификаты хранятся в Docker volumes; локальный CA из раздела 1 по-прежнему нужен для MQTT и issue. Оба контейнера имеют доступ к Docker socket — запускайте их только на доверенном сервере.

## 5. Заводской клиент на плате

1. Снимите `/usr/bin/wttspClient` со своей машины (ADB/SSH).
2. `python kit/sidecar/patch_mqtt_mark.py wttspClient` (или `tools/patch_mqtt_mark.py`).
3. Проверьте, что патч применился (скрипт сам ругается, если сигнатура не найдена).

Без этого шага локальный forwarder может не принимать MQTT от клиента.

## 6. Сборка APK

Нужны Python 3, Go, JDK 17 (включая `javac` и `keytool`), Android SDK Platform 34 и Build Tools 35.0.0. Укажите путь к SDK в `ANDROID_HOME` или `ANDROID_SDK_ROOT`; в Windows по умолчанию используется `%LOCALAPPDATA%\Android\Sdk`. При первой сборке загружаются Java-зависимости из Maven.

Для полного установщика положите пропатченный `wttspClient` в `kit/sidecar/wttspClient` и CA-сертификат в `certs/ca.crt`.

`Q05_HOST` — имя DNS без схемы, порта и пути. `Q05_ISSUE_GATE` может содержать латинские буквы, цифры и символы `_.~-`. Задавайте те же значения, что при сборке сервера; оба обязательны для полного APK.

Linux:

```bash
export Q05_HOST=car.example.com
export Q05_ISSUE_GATE=your-unique-gate
./build-android.sh          # оба APK
./build-android.sh link     # только apk/q05-link.apk
./build-android.sh net      # только apk-net/q05-net.apk
```

Windows (Python Launcher `py`):

```bat
set "Q05_HOST=car.example.com"
set "Q05_ISSUE_GATE=your-unique-gate"
build-android.bat
build-android.bat link
build-android.bat net
```

При первой сборке создаётся локальный ключ подписи `debug.keystore` для каждого приложения. Сохраните его для установки обновлений поверх ранее установленного APK.

На голове авто: установить APK, при необходимости `setprop vecentek.model 1`, открыть приложение → указать сервер → **Подключить** → отсканировать код в MAX.

Кнопки: подключение/откат, мобильная сеть (APN), ADB (MCU mode 1/2).

Для сборки только `net` переменные не нужны. APK `q05-net` содержит только сеть и ADB, без сервера, QR и привязки; пакет `ru.q05.net` устанавливается рядом с полным установщиком.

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
- Задайте собственные `Q05_ISSUE_GATE` / `issue_gate` и `bot_token`.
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
