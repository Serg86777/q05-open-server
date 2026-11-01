# Архитектура сервера

`cmd/server` только собирает пакеты. Бизнес-логика живёт в `internal/`:

| Пакет | Роль |
| --- | --- |
| `internal/config` | JSON-конфиг, env overrides, issue defaults |
| `internal/mqtt` | MQTT codec, сессии, lab-режим без БД, hooks для fleet |
| `internal/fleet` | Привязка, команды, state/report, journal ingest |
| `internal/bot` | MAX-бот: pair/start и экран «открой мини-приложение» |
| `internal/httpapi` | Те же HTTP-пути `/`, `/pair`, `/v1/*`, `/app/*` |
| `internal/store` | Postgres / memory |
| `internal/protocol` / `vehicle` / `token` / `issue` / `max*` | Протокол, команды, токен, выпуск клиентских сертификатов |

Lab-режим: без `database_url` MQTT сам отвечает на login/телеметрию, HTTP отдаёт `/dashboard`, `/command`, lab trunk page.

Прод: `fleet.New` вешает hooks на MQTT (`Allow` / `OnAttach` / `OnPublish`), `bot.New` — announcer при login, `httpapi.Register` — маршруты.

Локальный CA: `go run ./cmd/gencerts [dir] [hosts…]`, отпечаток: `go run ./cmd/gencerts fingerprint car.crt`.
