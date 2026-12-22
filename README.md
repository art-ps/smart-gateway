# Smart Gateway

Private selective DNS and TLS passthrough gateway with AdGuard Home.

**Development preview — not production ready.**

![Smart Gateway web panel: domain rules, gateway status and route test](docs/images/panel.jpg)

## Quick start

Requires a Linux server with Docker Compose and an existing trusted private tunnel; [Tailscale](docs/deployment.md#tailscale--tailscale) is the recommended one. Never bind the service to a public IP. See the [deployment guide](docs/deployment.md), or give the section below to an AI agent.

How it works: the device asks the gateway for the selected domains only, gets the gateway's private address, and the gateway passes the TLS connection through to the real site without decrypting it. The site sees the server's IP. All other traffic goes direct.

## For AI agents: install and connect devices

Follow the steps in order. Rules:

- Ask the user before changing the server, the tailnet policy, DNS or another VPN. Tell the user which steps only they can do; they are marked **[user]**.
- Never publish ports on a public address, never stop a service that already uses a port, never overwrite an existing `.env` or `data/`.
- Never ask for passwords or auth keys in chat, and never print `.env` or `data/`.
- Stop and report if a check fails. Do not continue with the next step.

Replace `100.x.y.z` with the server's Tailscale address everywhere.

### 1. Check the server

Tested on Ubuntu 24.04. Needs Docker with Compose v2, root through `sudo`, and about 300 MB of free memory.

```sh
docker compose version; free -m; ip -br a
sudo ss -lntup | grep -E ':(53|443|9443|3000|8080) ' || echo free
```

- Something listens on `*:53` or `0.0.0.0:53`: stop and ask. `systemd-resolved` on `127.0.0.53` is fine.
- Something listens on `*:443` or `0.0.0.0:443`: leave it alone and set `TLS_PORT=9443` in step 4. Port 9443 must be free.
- `127.0.0.1:3000` and `127.0.0.1:8080` must be free.

### 2. Restrict the server in the tailnet — [user]

In the [Tailscale policy file](https://login.tailscale.com/admin/acls) add the tag and change the source of the allow-all rule from `*` to `autogroup:member`. Merge this with the existing policy, do not replace the file:

```json
"tagOwners": { "tag:smart-gateway": ["autogroup:admin"] },
"grants": [ { "src": ["autogroup:member"], "dst": ["*"], "ip": ["*"] } ]
```

Now devices can reach the server, but the server cannot start connections to them. Do this before step 3.

### 3. Join the server to the tailnet

Install Tailscale from its [official packages](https://tailscale.com/download/linux), then:

```sh
sudo tailscale up --advertise-tags=tag:smart-gateway --accept-dns=false --snat-subnet-routes=false
tailscale ip -4
```

**[user]** opens the printed link and approves the server. Do not use `--snat-subnet-routes=false` on a subnet router or exit node.

### 4. Configure and start

```sh
git clone https://github.com/art-ps/smart-gateway.git ~/smart-gateway
cd ~/smart-gateway
cp -n .env.example .env && chmod 600 .env
```

Edit `.env`. `ROUTED_DOMAINS` is a space-separated list; `example.org` and `*.example.org` are separate rules.

```dotenv
PRIVATE_BIND_IP=100.x.y.z
COMPOSE_FILE=compose.yaml:compose.tailscale.yaml
# Only if port 443 is taken on the server:
TLS_PORT=9443
```

**[user]** creates the AdGuard Home password in a real terminal (`ssh -t`), 12–72 bytes:

```sh
cd ~/smart-gateway && ./scripts/init-adguard.sh
```

Then start:

```sh
docker compose up -d --build --wait
```

### 5. Apply the host network rules

They forward tailnet port 443 to the gateway, close the container network to other interfaces and survive a reboot.

```sh
sudo tee /etc/default/smart-gateway-network >/dev/null <<EOF
VPN_IF=tailscale0
VPN_IP=$(tailscale ip -4)
GW_IP=172.31.77.10
BRIDGE=smartgw0
EOF
sudo install -m 0755 deploy/host-network.sh /usr/local/sbin/smart-gateway-host-network
sudo install -m 0644 deploy/smart-gateway-network.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable smart-gateway-network
sudo systemctl restart smart-gateway-network
```

### 6. Check before touching DNS

On the server: `docker compose ps` shows the gateway as healthy. On a Mac in the same tailnet, using one of your routed domains:

```sh
dig +short @100.x.y.z claude.ai
curl -s --resolve claude.ai:443:100.x.y.z https://claude.ai/cdn-cgi/trace | grep -E '^(ip|loc)='
```

The first command must print `100.x.y.z`, the second the server's public IP and country. `/cdn-cgi/trace` exists only on sites behind Cloudflare. From a host outside the tailnet, ports 53 and 9443 on the server's public IP must be closed.

### 7. Turn on split DNS — [user]

In the [Tailscale DNS settings](https://login.tailscale.com/admin/dns) add a custom nameserver `100.x.y.z` and restrict it to one domain. Repeat for every domain in `ROUTED_DOMAINS`, without `*.`. Without the restriction all DNS of the tailnet goes to the server.

### 8. Mac

1. Install Tailscale and sign in to the same tailnet.
2. Run:

   ```sh
   tailscale set --accept-dns=true
   dscacheutil -q host -a name claude.ai
   route -n get 100.x.y.z | grep interface
   curl -s https://claude.ai/cdn-cgi/trace | grep loc=
   ```

Expected: the server's address, a Tailscale `utun` interface, the server's country.

### 9. iPhone — [user]

1. Install Tailscale from the App Store, sign in to the same tailnet and turn it on. iOS runs one VPN at a time.
2. In the Tailscale app make sure Tailscale DNS is in use.
3. In Settings → General → VPN & Device Management → DNS select Automatic, if that item is present.
4. Turn Wi-Fi off and open `https://claude.ai/cdn-cgi/trace` in Safari. `loc=` must show the server's country.

### If it does not work

| Symptom | Check |
|---|---|
| The domain resolves to its public address | `tailscale dns status` on the Mac; the domain in the split DNS list; Secure DNS (DoH) in the browser, which bypasses split DNS |
| The domain resolves to `100.x.y.z`, but the connection hangs | `route -n get 100.x.y.z`. If the interface is not Tailscale's, another VPN with domain routes took the address. For NetBird: `netbird networks list`, then `netbird networks deselect <id>` for the overlapping domains |
| Results differ between attempts | Local proxies and tunnels that intercept the same sites; turn them off for the test |
| The connection is closed at once | `docker compose logs gateway` shows `deny … reason=…`; `not_routed` means the name is missing from `ROUTED_DOMAINS` |

With Tailscale off the selected sites open directly, from the device's own address and without a warning. Tell the user about this.

To update: `git pull && docker compose up -d --build --wait`. If files in `deploy/` changed, repeat the install commands from step 5.

## Web panel / Веб-панель

[Enable the optional RU/EN panel](docs/deployment.md#optional-web-panel--веб-панель) to edit domain rules, check routing and monitor gateway and AdGuard readiness over an SSH tunnel.

## Development

```sh
go mod tidy
go vet ./...
go test -race ./...
go build ./cmd/gateway
```

CI starts an isolated Compose network and checks a routed DNS query through AdGuard Home.

## Русский

Приватный Smart DNS и TLS-прокси с фильтрацией AdGuard Home. Инструкция: [развёртывание](docs/deployment.md). Пошаговая установка на сервер и настройка Mac и iPhone для AI-агентов: [раздел выше](#for-ai-agents-install-and-connect-devices). До проверки безопасности не использовать на публичном интерфейсе. DNS-over-TLS и DNS-over-HTTPS включаются отдельно или вместе. Для управления фильтрами используйте панель AdGuard Home.

## License

[MIT](LICENSE)
