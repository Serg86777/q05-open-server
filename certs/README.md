# Сертификаты

Сюда **не** кладут прод-секреты в git.

Сгенерируйте свой CA и серверный сертификат:

```bash
./scripts/gen-certs.sh ваш.домен
# или
pwsh ./scripts/gen-certs.ps1 -HostName ваш.домен
```

Нужны файлы:

| файл | куда |
| --- | --- |
| `ca.crt` | сервер + APK assets + `/tbox/oemdata/q05/ca.crt` |
| `ca.key` | только сервер, никуда больше |
| `server.crt` / `server.key` | TLS MQTT/HTTP/issue на VPS |

`car.crt` / `car.key` / `link.crt` / `link.key` выпускает плата через `/v1/issue`, в репозиторий не входят.
