# Private deployment / Развёртывание

Development preview. Use a trusted private tunnel and restrict access to trusted clients. Check the Docker firewall and existing listeners first. Compose rejects addresses outside RFC 1918 and 100.64.0.0/10 but cannot verify interface ownership or access controls.

## First start

1. Copy `.env.example` to `.env`. Set `PRIVATE_BIND_IP` to the actual IPv4 address of the tunnel and edit `ROUTED_DOMAINS`. An exact rule matches only that name. Add `*.example.org` separately for subdomains.
2. For a fresh installation run `./scripts/init-adguard.sh` from a terminal. Enter a unique password of 12–72 bytes twice. The script creates `data/adguard/conf/AdGuardHome.yaml` for user `admin` and refuses to overwrite existing settings. For automation pipe one line from a secret manager into the script. Keep the generated file private.
3. Run `docker compose up -d --build`, then `docker compose ps`. The gateway must be healthy before AdGuard starts.
4. Forward server port 8080 over SSH to localhost. Open the forwarded address over HTTP, sign in and review filter lists. Never publish the admin interface externally.
5. Configure clients to use the tunnel IPv4 for DNS and route that address through the tunnel. Check A and AAAA responses, filtering and TLS passthrough. Verify that ports 53 and 443 are inaccessible outside the tunnel.

## Routing configuration

Use space-separated DNS names with at least two labels. Convert international names to Punycode. URLs, IP literals, misplaced wildcards and comma-separated lists fail validation. Set `DNS_UPSTREAM` in `.env` to a resolver in `host:port` format (default `1.1.1.1:53`). It handles names outside the routing list. The TLS proxy uses the container resolver to find the original destinations. Avoid pointing either resolver back at AdGuard.

## Existing settings and manual installation

Skip the initialization script for an existing installation. For the manual wizard forward localhost:3000 over SSH, select DNS port 53 and admin port 80 inside the container and set a strong password. Configure `gateway:5353` as the sole upstream with Docker DNS `127.0.0.11:53` as bootstrap. Disable fallback upstreams. The bootstrap address is specific to Docker's user-defined network.

## Optional DNS-over-TLS

For a fresh deployment, before running the initialization script, put a trusted certificate chain and its matching private key in `data/tls/fullchain.pem` and `data/tls/privkey.pem`. Use regular files, restrict access to the key and keep both outside Git. Make the certificate hostname resolve to the tunnel IP for clients. Add these lines to `.env`, replacing the example hostname.

```dotenv
COMPOSE_FILE=compose.yaml:compose.dot.yaml
DOT_HOSTNAME=dns.example.org
```

Continue the first-start steps above. Only TCP 853 is added on the tunnel IP. Configure the client to require DoT with the certificate hostname. Plain DNS remains available on port 53. Run `docker compose exec gateway /usr/local/bin/gateway --check-dot` to verify the certificate and a routed A record through AdGuard. The probe uses the gateway container's system trust store. Restart AdGuard after renewing the files.

For an existing installation keep the configuration file. Add the same environment settings and certificates, recreate the containers and configure encryption in AdGuard Home. Set the server name, certificate path `/etc/adguard-tls/fullchain.pem`, key path `/etc/adguard-tls/privkey.pem`, strict SNI and DoT port 853. Leave HTTPS and QUIC disabled. Changing `DOT_HOSTNAME` alone does not rewrite AdGuard settings.

## Optional DNS-over-HTTPS

Use a dedicated DNS name that resolves to the tunnel IP for clients. Set the following in `.env` to serve `https://dns.example.org/dns-query` over the existing private TCP port 443.

```dotenv
COMPOSE_FILE=compose.yaml:compose.doh.yaml
DOH_HOSTNAME=dns.example.org
```

For DoT and DoH together use `COMPOSE_FILE=compose.yaml:compose.dot.yaml:compose.doh.yaml` and configure both names. Install the matching PEM files before starting Compose. For standard rootful Docker on Linux the gateway runs as UID 65532. For rootless Docker or user namespaces use the corresponding mapped UID.

```sh
mkdir -p data/doh
chmod 755 data/doh
install -m 0644 /path/to/fullchain.pem data/doh/fullchain.pem
sudo install -o 65532 -m 0400 /path/to/privkey.pem data/doh/privkey.pem
docker compose up -d --build
docker compose exec gateway /usr/local/bin/gateway --check-doh
```

Keep the key private. Restart the gateway after certificate renewal. The check uses the system trust store and sends a real POST through the shared TLS port to AdGuard. Clients need the tunnel IP as a bootstrap address if the DNS name cannot be resolved before connecting.

The exact DoH hostname takes precedence over wildcard passthrough rules. Only GET and POST with DNS wire messages are supported. Requests go to AdGuard over TCP on the private Docker network. AdGuard sees the gateway as the source, so per-client reporting and limits are shared. Port 53 remains enabled. Use the tunnel firewall to restrict access.

## Diagnostics

`docker compose exec gateway /usr/local/bin/gateway --healthcheck` queries the first routed domain over UDP and TCP, verifies the configured IP and opens a TCP connection to the TLS listener. This local check does not test AdGuard filters, public resolution or a remote TLS handshake. Inspect `docker compose logs --tail=100 gateway adguard` for startup failures.

Custom UI, IPv6 and QUIC proxying are not implemented. Native apps and ECH may fail.

## Русский

Используйте только закрытый туннель. Скопируйте `.env.example` в `.env`, укажите адрес туннеля и домены. Убедитесь, что файрвол ограничивает доступ к портам 53 и 443.

При первой установке запустите `./scripts/init-adguard.sh` и дважды введите пароль для `admin`. При существующей настройке пропустите этот шаг. Запустите `docker compose up -d --build` и проверьте `docker compose ps`. Для доступа к панели пробросьте порт 8080 через SSH. Проверьте фильтры и DNS с клиентского устройства в туннеле.

Для DNS-over-TLS до первой настройки добавьте параметры из раздела Optional DNS-over-TLS и установите сертификат с ключом. Порт 853 по умолчанию не публикуется. Проверка после запуска — `docker compose exec gateway /usr/local/bin/gateway --check-dot`.

Для DNS-over-HTTPS подключите `compose.doh.yaml`, укажите `DOH_HOSTNAME` и установите сертификат и ключ по инструкции выше. Проверка — `docker compose exec gateway /usr/local/bin/gateway --check-doh`. Все DoH-клиенты видны в AdGuard под адресом шлюза.

## Optional web panel / Веб-панель

The panel is disabled by default. Add `compose.panel.yaml` to the existing `COMPOSE_FILE` line in `.env`. For a standard installation use `COMPOSE_FILE=compose.yaml:compose.panel.yaml`. To keep both encrypted DNS services use `COMPOSE_FILE=compose.yaml:compose.dot.yaml:compose.doh.yaml:compose.panel.yaml`.

On the server run the following in the project directory.

```sh
docker compose up -d --build
docker compose exec gateway cat /var/lib/smart-gateway/token
```

Keep this administrator token private. From your workstation run `ssh -N -L 9090:127.0.0.1:9090 user@server` and open <http://127.0.0.1:9090>. Use a trusted workstation and the SSH tunnel. Never expose the HTTP admin port to the Internet. The token is held in browser session storage. Sign out when finished. To rotate it, rename the token inside the volume with `docker compose exec gateway mv /var/lib/smart-gateway/token /var/lib/smart-gateway/token.old` and restart the gateway. Read the new token with the command above.

The first save overrides `ROUTED_DOMAINS` in the gateway container. Keep valid bootstrap rules in `.env` for Compose validation and for use when the panel is disabled. Up to 2048 rules are supported. New DNS queries and TLS connections pick up saved rules immediately. Existing sessions and cached DNS answers can persist. The route tester uses the last loaded gateway rules without contacting the requested site. The status card checks local DNS and the TLS listener plus the first routed name via AdGuard every 30 seconds. DoT and DoH labels indicate configuration only.

The `panel-state` Docker volume stores the administrator token and saved domains. Back it up securely. Removing the volume (including with `docker compose down -v`) discards both. Disabling the panel leaves the volume intact and switches back to environment rules. Only one gateway instance should write to this volume.

### Подключение

По умолчанию панель выключена. В файле `.env` добавьте `:compose.panel.yaml` к текущему значению `COMPOSE_FILE`. Если этой строки нет, задайте `COMPOSE_FILE=compose.yaml:compose.panel.yaml`. Выполните команды запуска и получения токена выше. Пробросьте порт 9090 через SSH и откройте <http://127.0.0.1:9090>. Не публикуйте порт панели в интернете. Токен даёт полный доступ к правилам.

После первого сохранения шлюз берёт правила из тома `panel-state`. При отключении панели снова используются правила из `.env`. Удаление тома приведёт к потере правил и токена. Изменения действуют для новых запросов и соединений. Устройство или AdGuard могут временно использовать записи из кеша.
