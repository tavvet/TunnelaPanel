[Проект](../README.ru.md) · [English](./https.md) · **Русский**

# Доступ по HTTPS

Опциональный сервис `https` открывает панель на **`https://vpn.example.com:8443`**, а TrustTunnel остаётся на `vpn.example.com:443`. Если вы сохранили [секретный путь](./panel-settings.ru.md#путь-доступа-к-панели), добавьте его к адресу входа. Замените пример домена своим. Для обоих портов можно использовать один домен и сертификат.

Сначала завершите [установку](./installation.ru.md) и подготовьте действующий сертификат под управлением Certbot. Команды ниже выполняются от root из `/opt/tunnelapanel`.

## Включение прокси

В `deploy/nginx.conf` замените жёстко заданное имя хоста и оба пути сертификата. Файл **не** подставляет домен из `.env`. Остальную конфигурацию сохраните:

```nginx
server_name vpn.example.com;
ssl_certificate /etc/letsencrypt/live/vpn.example.com/fullchain.pem;
ssl_certificate_key /etc/letsencrypt/live/vpn.example.com/privkey.pem;
```

Используйте реальные пути из `certbot certificates`: имя каталога сертификата может отличаться от домена. Монтируется только для чтения лишь сертификат, указанный в `TT_CERT_NAME` в `.env`: его каталоги `live/` и `archive/`, чтобы ссылки работали после продления. nginx использует тот же сертификат, если `PANEL_CERT_NAME` в `.env` не задаёт отдельный для домена панели; пути сертификатов в `nginx.conf` должны относиться к подключённому каталогу.

Укажите в `deploy/.env`:

```ini
COMPOSE_PROFILES=https
PANEL_COOKIE_SECURE=true
PANEL_ALLOWED_HOSTS=vpn.example.com
PANEL_HTTPS_PORT=8443
PANEL_PROXY_SUBNET=172.30.80.0/29
PANEL_PROXY_IP=172.30.80.3
PANEL_TRUSTED_PROXIES=172.30.80.3
```

В `PANEL_ALLOWED_HOSTS` указывается имя без схемы и порта. Проверьте, что Docker-подсеть не пересекается с существующими сетями Docker или VPN. При её изменении выберите фиксированный `PANEL_PROXY_IP` внутри новой подсети и укажите тот же адрес в `PANEL_TRUSTED_PROXIES`. Панель сможет использовать переданный nginx `X-Real-IP` для лимитов входа и аудита; остальные узлы не смогут подставлять доверенный адрес клиента. Без этого все клиенты получают адрес nginx, и неудачные входы одного клиента блокируют всех; в этом случае панель пишет предупреждение при запуске.

При `PANEL_COOKIE_SECURE=true` панель также отправляет `Strict-Transport-Security` и называет cookie с префиксом `__Host-`: браузер принимает их только по HTTPS и только для этого хоста.

Разрешите входящий TCP-порт `8443` в сетевых правилах сервера/провайдера. Проверьте nginx и пересоздайте только панель и прокси:

```sh
docker compose -f deploy/compose.yml config --quiet
docker compose -f deploy/compose.yml run --rm --no-deps https -t
docker compose -f deploy/compose.yml up -d --no-deps panel
docker compose -f deploy/compose.yml up -d --no-deps https
curl --fail --retry 5 --retry-connrefused --retry-delay 1 https://vpn.example.com:8443/healthz
```

Публичная команда `curl` выше подходит для панели без секретного пути. Если вы задали путь, проверьте публичный HTTPS, открыв сохранённую ссылку в браузере. Автоматическую проверку самой панели можно выполнять локально по `http://127.0.0.1:8080/healthz`.

При сбое проксирования nginx может записать полный URL запроса, включая секретный путь, в `error_log`. Ограничьте доступ к журналу сервиса `https` и его копиям.

Войдите по HTTPS с прежними данными администратора. Эти команды не перезапускают VPN. После включения Secure cookies используйте HTTPS для обычного входа; HTTP через SSH-туннель больше не является поддерживаемым способом входа.

| Сервис | Порт сервера | Назначение |
| --- | --- | --- |
| `endpoint` | `443/tcp` | VPN TrustTunnel |
| `https` | `8443/tcp` | Публичная HTTPS-панель |
| `panel` | `127.0.0.1:8080/tcp` | HTTP-бэкенд на loopback |

Сохраните в nginx `proxy_set_header Host $http_host`: панель проверяет полный источник запроса, включая `:8443`. Замена на `$host` убирает порт и ломает отправку форм. Также сохраните политику referrer `same-origin` и защиту CSRF. Настройки VPN описаны в [конфигурации TrustTunnel](./configuration.ru.md).

Если вы используете собственный прокси, настройте его так, чтобы он заменял входящий `X-Forwarded-Proto` одним значением по фактической схеме клиентского подключения (`http` или `https`). Включите адрес этого прокси в `PANEL_TRUSTED_PROXIES`. В готовой конфигурации nginx уже выставляет `X-Forwarded-Proto: https` для HTTPS-запросов к панели.

## Продление сертификата

**Настройте подхват продлённого сертификата даже при доступе к панели только через SSH: сертификат нужен самому TrustTunnel.** Выпуском и продлением занимается Certbot на сервере; панель этого не делает.

Hook читает `TT_CERT_NAME` и `PANEL_CERT_NAME` из `deploy/.env` и реагирует на те же сертификаты, которые монтирует Compose. Если установка находится не в `/opt/tunnelapanel`, сохраните её каталог непосредственно в `deploy/certbot-deploy-hook.sh`:

```sh
panel_dir=${TT_PANEL_DIR:-/opt/tunnelapanel}
```

Переменные интерактивной SSH-сессии не являются постоянной настройкой для автоматических запусков Certbot. Перед миграцией проверьте существующие deploy hooks и сохраните их копии: старый hook не должен запускать прежний VPN-сервис после переноса. Сохраните hooks, нужные другим сертификатам и сервисам.

Сохраните существующий целевой hook, затем установите и проверьте новый вручную:

При обновлении используйте в командах ниже имя уже установленного hook (например, `trusttunnel.sh` вместо `tunnelapanel.sh`). Если оставить старый hook рядом с новым, Certbot выполнит оба. Храните резервные копии вне каталога deploy hooks.

```sh
install -d /etc/letsencrypt/renewal-hooks/deploy
hook_backup=$(mktemp -d /root/tunnelapanel-hook.XXXXXX)
if [ -e /etc/letsencrypt/renewal-hooks/deploy/tunnelapanel.sh ]; then
  cp -p /etc/letsencrypt/renewal-hooks/deploy/tunnelapanel.sh "$hook_backup/"
fi
install -m 755 deploy/certbot-deploy-hook.sh /etc/letsencrypt/renewal-hooks/deploy/tunnelapanel.sh
/etc/letsencrypt/renewal-hooks/deploy/tunnelapanel.sh
```

Hook фильтрует продления Certbot по каталогу сертификата, отправляет HUP работающему endpoint и проверяет/перезагружает nginx, если тот запущен. До миграции или после отката он вместо этого перезапускает активный системный сервис `trusttunnel`, не запуская остановленный. При ошибке Certbot получает ненулевой код завершения.

Перезагрузка сертификатов выполняется внутри контейнеров через `exec`. Не заменяйте эти команды на `docker kill` или `docker compose kill`: даже SIGHUP, не завершающий процесс, [может отключить автоматический запуск после перезагрузки сервера](https://github.com/moby/moby/issues/47792) при `restart: unless-stopped`. Если ранее был установлен hook с `compose kill`, замените также установленную копию и выполните [шаги восстановления](operations.ru.md#после-перезагрузки-сервера).

Проверьте расписание автоматического продления Certbot, журнал endpoint и сертификат в новых TLS-соединениях на обоих используемых портах. Сохраните прежний способ проверки ACME и необходимый для продления доступ. Перед обновлениями сохраняйте свои правки nginx и hook; см. [эксплуатацию](./operations.ru.md).
