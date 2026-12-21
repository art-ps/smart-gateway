# Private deployment / Развёртывание

Development preview. Use a trusted private tunnel and restrict access to trusted clients. Check the Docker firewall and existing listeners first. Compose rejects addresses outside RFC 1918 and 100.64.0.0/10 but cannot verify interface ownership or access controls.

## First start

1. Copy `.env.example` to `.env`. Set `PRIVATE_BIND_IP` to the actual IPv4 address of the tunnel and edit `ROUTED_DOMAINS`. An exact rule matches only that name. Add `*.example.org` separately for subdomains.
2. For a fresh installation run `./scripts/init-adguard.sh` from a terminal. Enter a unique password of 12–72 bytes twice. The script creates `data/adguard/conf/AdGuardHome.yaml` for user `admin` and refuses to overwrite existing settings. For automation pipe one line from a secret manager into the script. Keep the generated file private.
3. Run `docker compose up -d --build`, then `docker compose ps`. The gateway must be healthy before AdGuard starts.
4. Forward server port 8080 over SSH to localhost. Open the forwarded address over HTTP, sign in and review filter lists. Never publish the admin interface externally.
5. Configure clients to use the tunnel IPv4 for DNS and route that address through the tunnel. Check A and AAAA responses, filtering and TLS passthrough. Verify that ports 53 and 443 are inaccessible outside the tunnel.

## Existing settings and manual installation

Skip the initialization script for an existing installation. For the manual wizard forward localhost:3000 over SSH, select DNS port 53 and admin port 80 inside the container and set a strong password. Configure `gateway:5353` as the sole upstream with Docker DNS `127.0.0.11:53` as bootstrap. Disable fallback upstreams. The bootstrap address is specific to Docker's user-defined network.

## Diagnostics

`docker compose exec gateway /usr/local/bin/gateway --healthcheck` queries the first routed domain over UDP and TCP, verifies the configured IP and opens a TCP connection to the TLS listener. This local check does not test AdGuard filters, public resolution or a remote TLS handshake. Inspect `docker compose logs --tail=100 gateway adguard` for startup failures.

DoH/DoT, custom UI, IPv6 and QUIC proxying are not implemented. Native apps and ECH may fail.

## Русский

Используйте только закрытый туннель. Скопируйте `.env.example` в `.env`, укажите адрес туннеля и домены. Убедитесь, что файрвол ограничивает доступ к портам 53 и 443.

При первой установке запустите `./scripts/init-adguard.sh` и дважды введите пароль для `admin`. При существующей настройке пропустите этот шаг. Запустите `docker compose up -d --build` и проверьте `docker compose ps`. Для доступа к панели пробросьте порт 8080 через SSH. Проверьте фильтры и DNS с клиентского устройства в туннеле.
