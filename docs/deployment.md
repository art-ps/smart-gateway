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

## Tailscale / Tailscale

Recommended option. Clients reach the gateway over Tailscale, and split DNS in the admin console sends only the routed domains to it. No certificate or device profile is needed: the tunnel already encrypts plain DNS on port 53.

### Before switching from ZeroTier

The gateway has one `PRIVATE_BIND_IP`, so it cannot serve both networks. Devices that use the DNS profile lose the routed domains from the moment of the switch until the profile is turned off and Tailscale is on.

On the server, in the project directory, save the files needed to roll back:

```sh
cp -p .env ~/smart-gateway.env.zerotier
chmod 600 ~/smart-gateway.env.zerotier
sudo cp -p /etc/default/smart-gateway-network /etc/default/smart-gateway-network.zerotier
sudo cp -p /usr/local/sbin/smart-gateway-host-network /usr/local/sbin/smart-gateway-host-network.zerotier
```

The `.env` copy is kept outside the project so that it never enters the Docker build context.

If the installation uses `compose.dot.yaml`, keep it: set `COMPOSE_FILE=compose.yaml:compose.dot.yaml:compose.tailscale.yaml` and leave `DOT_HOSTNAME` in `.env`. AdGuard then still has its certificate and rollback stays simple.

### 1. Access policy

Do this first. In the tailnet policy file (edited in the admin console) add the tag, and in the allow-all rule replace the source `*` with `autogroup:member`:

```json
"tagOwners": {
  "tag:kz-gateway": ["autogroup:admin"]
},
"grants": [
  {"src": ["autogroup:member"], "dst": ["*"], "ip": ["*"]}
]
```

If your policy uses `acls`, change `src` in its allow-all rule the same way. The server then cannot start connections to devices, provided no other rule names it or `*` as a source. Other tagged devices also lose what only the `*` rule gave them.

### 2. Join the server

```sh
sudo tailscale up --advertise-tags=tag:kz-gateway --accept-dns=false --snat-subnet-routes=false
tailscale ip -4
```

- `--advertise-tags` puts the server under the rules for the tag instead of your user.
- `--accept-dns=false` keeps the server on its own resolver. With split DNS applied to the server, the gateway could resolve a routed domain to itself.
- `--snat-subnet-routes=false` keeps the client address. Otherwise Tailscale masquerades traffic to the containers and the denial log shows the bridge address. The setting is host-wide, so do not use it on a host that also serves as a subnet router or exit node.

Do not add `--accept-routes` or `--advertise-routes`. If the server is already logged in with other settings, `tailscale up` refuses and lists the flags to repeat.

### 3. Configure and start

Copy the project to the server with the `tar` command from the ZeroTier section; `--issue-profile` and the certificate steps are not needed. When updating a server that already runs the gateway, add `--exclude ./.env --exclude ./data` so that its settings survive.

In `.env` on the server set the following. `<server-100.x-address>` stands for the address printed above.

```dotenv
PRIVATE_BIND_IP=<server-100.x-address>
COMPOSE_FILE=compose.yaml:compose.tailscale.yaml
# Only when another service owns host port 443:
TLS_PORT=9443
```

With `compose.dot.yaml` use the `COMPOSE_FILE` value from "Before switching from ZeroTier". Keep `:compose.panel.yaml` at the end of `COMPOSE_FILE` if you use the panel. On a fresh installation only, run `./scripts/init-adguard.sh` from a terminal. Then start the stack:

```sh
docker compose up -d --build --wait
```

### 4. Host network

Create `/etc/default/smart-gateway-network`, on the server; `VPN_IP` is filled in from `tailscale ip -4`:

```sh
sudo tee /etc/default/smart-gateway-network >/dev/null <<EOF
VPN_IF=tailscale0
VPN_IP=$(tailscale ip -4)
GW_IP=172.31.77.10
BRIDGE=smartgw0
EOF
```

Install the script and unit with the commands in the ZeroTier section, also when an older version is installed. Then apply them (`restart`, because an already active unit does not run again):

```sh
sudo systemctl enable smart-gateway-network
sudo systemctl restart smart-gateway-network
```

### 5. Split DNS

On the DNS page of the admin console add a custom nameserver with the server's 100.x address and restrict it to one domain. Do this for each routed domain:

- `claude.ai`
- `claude.com`
- `anthropic.com`
- `chatgpt.com`
- `openai.com`
- `oaistatic.com`
- `oaiusercontent.com`

Repeat this step when `ROUTED_DOMAINS` changes.

On each device turn Tailscale on, let it use the tailnet DNS settings, and turn off or remove the ZeroTier DNS profile. To check, run `dig @<server-100.x-address> claude.ai` on a device; it must return the server's address.

### Limits

- With Tailscale off the routed domains resolve normally and traffic goes direct, not through the server, with no warning.
- iOS allows one VPN at a time.
- An installed DNS profile must be removed.
- Another VPN that routes by domain (for example NetBird networks) can capture the gateway: split DNS makes its routed domains resolve to the server's 100.x address, and it adds a host route for that address. On macOS `route -n get <server-100.x-address>` must show the Tailscale interface. If it does not, deselect the overlapping domains there (`netbird networks list`, `netbird networks deselect <id>`).
- A client with `tailscale set --accept-dns=false` ignores split DNS. Check with `tailscale dns status`.
- Access to the gateway ports from the tailnet is controlled by the Tailscale access policy, not by the host network script.

### After switching from ZeroTier

Once the new setup works, remove the old rule, with the ZeroTier interface and address in place of `<zt-if>` and `<zt-ip>`:

```sh
sudo iptables -t nat -D PREROUTING -i <zt-if> -d <zt-ip> -p tcp --dport 443 -j DNAT --to-destination 172.31.77.10:8443
```

To roll back, run on the server, in the project directory:

```sh
cp -p ~/smart-gateway.env.zerotier .env
sudo cp -p /etc/default/smart-gateway-network.zerotier /etc/default/smart-gateway-network
sudo cp -p /usr/local/sbin/smart-gateway-host-network.zerotier /usr/local/sbin/smart-gateway-host-network
docker compose up -d --build --wait
sudo systemctl restart smart-gateway-network
```

Then remove the split DNS nameservers in the Tailscale admin console and turn the DNS profile back on (or reinstall it) on devices. Otherwise devices keep querying an address that no longer serves DNS.

### Русский

Рекомендуемый вариант. Клиенты подключаются к шлюзу через Tailscale, а split DNS в админке направляет на него только домены из списка. Сертификат и профиль не нужны: туннель уже шифрует обычный DNS на порту 53.

**Перед переходом с ZeroTier.** Адрес `PRIVATE_BIND_IP` один, поэтому две сети одновременно шлюз не обслуживает: с момента переключения устройства с DNS-профилем теряют эти домены, пока профиль не выключен, а Tailscale не включён. Сохраните `.env`, `/etc/default/smart-gateway-network` и установленный скрипт (команды выше). Копия `.env` лежит вне проекта, чтобы не попасть в контекст сборки Docker. Если установка использует `compose.dot.yaml`, оставьте его: задайте `COMPOSE_FILE=compose.yaml:compose.dot.yaml:compose.tailscale.yaml` и не удаляйте `DOT_HOSTNAME` из `.env`. Тогда у AdGuard остаётся сертификат, а откат остаётся простым.

1. **Сначала правила доступа.** В файле политики tailnet добавьте тег `tag:kz-gateway` в `tagOwners` (владелец `autogroup:admin`), а в разрешающем всё правиле замените источник `*` на `autogroup:member` (пример выше). Тогда сервер не сможет начинать соединения к устройствам, если ни одно другое правило не называет источником его или `*`. Остальные устройства с тегами тоже потеряют доступ, который давало только правило с `*`.
2. **Подключите сервер** командой `sudo tailscale up …` выше. `--advertise-tags` переводит сервер под правила тега вместо вашего пользователя. `--accept-dns=false` оставляет серверу свой резолвер, иначе шлюз может резолвить домен из списка в самого себя. `--snat-subnet-routes=false` сохраняет адрес клиента в логе отказов; настройка действует на весь хост, поэтому не используйте её, если сервер работает subnet router или exit node. Маршруты не принимайте и не анонсируйте.
3. **Настройте и запустите.** Скопируйте проект командой `tar` из раздела про ZeroTier (выпуск профиля не нужен; при обновлении добавьте `--exclude ./.env --exclude ./data`). В `.env` задайте `PRIVATE_BIND_IP=<server-100.x-address>` (адрес из вывода `tailscale ip -4`), `COMPOSE_FILE=compose.yaml:compose.tailscale.yaml` (с `compose.dot.yaml` — значение из абзаца «Перед переходом с ZeroTier») и, только если порт 443 занят, `TLS_PORT=9443`. Если используете панель, добавьте в конец `COMPOSE_FILE` `:compose.panel.yaml`. Только при первой установке выполните `./scripts/init-adguard.sh`, затем `docker compose up -d --build --wait`.
4. **Сеть хоста.** Создайте `/etc/default/smart-gateway-network` с `VPN_IF=tailscale0`, `VPN_IP`, `GW_IP=172.31.77.10`, `BRIDGE=smartgw0` (команда выше выполняется на сервере и сама подставляет `VPN_IP`). Скрипт и unit установите командами из раздела про ZeroTier, даже если старая версия уже стоит. Затем `sudo systemctl enable smart-gateway-network` и `sudo systemctl restart smart-gateway-network`.
5. **Split DNS.** На странице DNS в админке добавьте свой DNS-сервер с адресом 100.x этого сервера и ограничьте его одним доменом. Сделайте это для `claude.ai`, `claude.com`, `anthropic.com`, `chatgpt.com`, `openai.com`, `oaistatic.com`, `oaiusercontent.com`. Повторяйте при изменении `ROUTED_DOMAINS`.

На устройствах включите Tailscale и использование DNS-настроек tailnet, выключите или удалите DNS-профиль. Проверка: `dig @<server-100.x-address> claude.ai` возвращает адрес сервера.

**Ограничения.** При выключенном Tailscale домены резолвятся обычным образом, и трафик идёт напрямую, минуя сервер, без предупреждения. В iOS одновременно работает только один VPN. Установленный DNS-профиль нужно удалить. Другой VPN с маршрутами по доменам (например, NetBird) может перехватить адрес шлюза: его домены через split DNS получают адрес 100.x сервера, и он добавляет для этого адреса свой маршрут. На macOS `route -n get <server-100.x-address>` должен показывать интерфейс Tailscale; если это не так, отключите пересекающиеся домены в том VPN (`netbird networks list`, `netbird networks deselect <id>`). Клиент с `--accept-dns=false` не использует split DNS, проверка: `tailscale dns status`. Доступ из tailnet к портам шлюза ограничивают правила доступа Tailscale, а не скрипт.

**После перехода.** Когда всё проверено, удалите старое правило командой `iptables -t nat -D …` выше, подставив интерфейс и адрес ZeroTier. Для отката выполните команды выше: они возвращают три сохранённых файла, поднимают стек и перезапускают unit. Затем удалите split DNS-серверы в админке Tailscale и снова включите (или установите) DNS-профиль на устройствах, иначе они продолжат обращаться к адресу, который больше не отвечает на DNS-запросы.

## ZeroTier and Apple devices / ZeroTier и устройства Apple

Clients (iPhone, Mac) reach the gateway over ZeroTier only. Example `.env` values:

```dotenv
PRIVATE_BIND_IP=10.147.17.10
TLS_PORT=9443
DOT_HOSTNAME=dns.example.org
COMPOSE_FILE=compose.yaml:compose.dot.yaml:compose.zerotier.yaml
```

Issue the CA, certificate and Apple profile on the Mac (the binary reads `GATEWAY_IP`, `.env` has `PRIVATE_BIND_IP`), then copy the project to the server:

```sh
set -a; . ./.env; set +a; GATEWAY_IP=$PRIVATE_BIND_IP go run ./cmd/gateway --issue-profile
COPYFILE_DISABLE=1 tar --no-xattrs -czf - --exclude .git . | ssh -p <port> user@host 'mkdir -p ~/smart-gateway && cd ~/smart-gateway && tar -xzf -'
```

The server has no rsync. Do not add an unanchored `--exclude gateway`: it drops `cmd/gateway`.

- Prints the certificate expiry (NotAfter). Before that date rerun issuance (delete the issued files first) and reinstall the profile on every device.
- The CA's name constraint permits `DOT_HOSTNAME` and its subdomains; its key is discarded at issuance.
- The profile is a snapshot of the current rules (`ROUTED_DOMAINS` from the Mac's `.env`; issuance runs without `PANEL_DIR`, so panel rules are not used). After changing domains delete the issued files, reissue and reinstall the profile.
- If `--issue-profile` fails midway, delete the files it wrote and rerun.
- After copying to the server you may delete the Mac's `data/tls/privkey.pem` (keep `ca.pem` and the profile).

The gateway runs as UID 65532 and must read `ca.pem`, but issuance creates the directories 0700 and `privkey.pem` 0600 (`ca.pem` and `fullchain.pem` are 0644), and `tar` over ssh may not preserve modes. On the server fix permissions:

```sh
chmod 755 data data/tls
chmod 644 data/tls/ca.pem data/tls/fullchain.pem
chmod 600 data/tls/privkey.pem .env
```

Install the host network script and unit. Create `/etc/default/smart-gateway-network` as root. `VPN_IF` is host-specific: `ip -br a` shows the `zt*` interface.

```sh
sudo tee /etc/default/smart-gateway-network >/dev/null <<'EOF'
VPN_IF=ztexample0
VPN_IP=10.147.17.10
GW_IP=172.31.77.10
BRIDGE=smartgw0
EOF
```

```sh
sudo install -m 0755 deploy/host-network.sh /usr/local/sbin/smart-gateway-host-network
sudo install -m 0644 deploy/smart-gateway-network.service /etc/systemd/system/
sudo systemctl daemon-reload
```

An existing installation has `ZT_IF`/`ZT_IP` in `/etc/default/smart-gateway-network`. Rename them to `VPN_IF`/`VPN_IP` when you reinstall the script.

Fresh install only: before the containers are up, run `init-adguard.sh`. It asks for a password, needs a real terminal (`ssh -t`, not a non-interactive shell), builds the gateway image and runs `docker compose run gateway --adguard-config`:

```sh
ssh -t -p <port> user@host 'cd ~/smart-gateway && ./scripts/init-adguard.sh'
```

Then start the stack and the network unit, and check:

```sh
docker compose up -d --build --wait
sudo systemctl enable --now smart-gateway-network
docker compose exec -e SSL_CERT_FILE=/etc/smart-gateway/ca.pem gateway /usr/local/bin/gateway --check-dot
```

`enable --now` does not rerun an already active unit: after updating it, run `sudo systemctl restart smart-gateway-network`.

To redeploy code, rerunning the tar copy overwrites the server's `.env` and file modes: exclude them (`--exclude ./.env --exclude ./data`, anchored with `./`) or rerun the chmods, then `docker compose up -d --build --wait`.

The script enables `ip_nonlocal_bind` (`net.ipv4.ip_nonlocal_bind=1`, host-wide, harmless for other services), DNATs ZeroTier TCP 443 to the gateway container (other listeners on 443 are untouched) and allows new connections into the bridge only from ZeroTier. Every member of the ZeroTier network can reach the gateway ports; restrict membership or use ZeroTier flow rules if needed.

Devices: install the `.mobileconfig`. On iOS open Settings → General → About → Certificate Trust Settings and enable full trust for the CA, then enable the DNS profile in Settings → General → VPN & Device Management → DNS. On macOS use Network → Filters. If the profile is installed on macOS but the domains time out, open Keychain Access → System → the "Smart Gateway DoT CA" certificate → Trust → SSL: Always Trust. Active Tailscale DNS may take precedence over the profile. Turn ZeroTier «Allow DNS» off.

Known limits: without ZeroTier the AI domains do not resolve; iOS allows one VPN slot; Happ TUN on the Mac may conflict.

### Русский

Клиенты ходят на шлюз только через ZeroTier. Команда выпуска (в ней нужен `GATEWAY_IP=$PRIVATE_BIND_IP`) и копирование проекта на сервер через `tar` по ssh (rsync на сервере нет; не добавляйте `--exclude gateway`, он удалит `cmd/gateway`) даны выше. Name constraint CA разрешает только `DOT_HOSTNAME` и его поддомены, ключ CA после выпуска удаляется. Если выпуск прервался, удалите созданные файлы и повторите. После копирования: `chmod 755 data data/tls`, `chmod 644 data/tls/ca.pem data/tls/fullchain.pem`, `chmod 600 data/tls/privkey.pem .env` (шлюз работает под UID 65532 и должен читать `ca.pem`). Затем установите скрипт и unit (`daemon-reload`), создайте `/etc/default/smart-gateway-network` от root (пример выше; `VPN_IF` зависит от хоста, смотрите `ip -br a`). Только при первой установке, до запуска контейнеров, выполните `ssh -t … ./scripts/init-adguard.sh` (просит пароль, нужен терминал; собирает образ и запускает `docker compose run gateway --adguard-config`). Затем `docker compose up -d --build --wait`, `sudo systemctl enable --now smart-gateway-network` и проверьте `--check-dot`. Если обновляете уже активный unit, выполните `sudo systemctl restart smart-gateway-network`: `enable --now` его повторно не запускает. При обновлении кода повтор `tar` перезапишет `.env` и права: исключите `--exclude ./.env --exclude ./data` (с `./`) или повторите chmod, затем `docker compose up -d --build --wait`. В существующей установке при переустановке скрипта переименуйте `ZT_IF`/`ZT_IP` в `VPN_IF`/`VPN_IP` в `/etc/default/smart-gateway-network`. Снимок правил берётся из `ROUTED_DOMAINS` в `.env` на Mac (выпуск идёт без `PANEL_DIR`, правила панели не учитываются). После копирования `data/tls/privkey.pem` на Mac можно удалить (оставьте `ca.pem` и профиль). Любой участник сети ZeroTier достучится до портов шлюза: ограничьте членство или используйте flow rules. На устройствах установите профиль, включите доверие сертификату (iOS: Настройки → Основные → Об этом устройстве → Доверие сертификатам) и DNS-профиль (Основные → VPN и управление устройством → DNS), отключите «Allow DNS» в ZeroTier. На macOS профиль включается в Network → Filters. Если на macOS профиль установлен, а домены отвечают по таймауту, откройте «Связку ключей» (Keychain Access) → «Система» → сертификат «Smart Gateway DoT CA» → «Доверие» → SSL: «Всегда доверять». Включённый DNS Tailscale может иметь приоритет над профилем. Срок действия печатается при выпуске: до него перевыпустите и переустановите профиль. После смены доменов тоже перевыпустите. Без ZeroTier AI-домены не резолвятся; в iOS один слот VPN; Happ в режиме TUN на Mac может конфликтовать.
