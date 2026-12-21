# Private MVP deployment / Развёртывание

Not production validated. Requires an existing private tunnel with access restricted to trusted clients. Do not use a public bind IP. Check Docker firewall rules and occupied ports first.

1. Copy .env.example to .env and set the actual tunnel IPv4 (RFC 1918 or 100.64.0.0/10). Compose runs a configuration check before starting either service. It rejects other address ranges but cannot verify tunnel ownership or firewall rules.
2. Run docker compose up -d --build.
3. Forward localhost:3000 over SSH and complete AdGuard Home setup (DNS on container port 53, admin on 80). Set a strong password.
4. In AdGuard DNS settings set the sole upstream to gateway:5353; disable fallback upstreams and parallel alternatives. Enable desired filter lists.
5. Configure client DNS to the tunnel IPv4 and route that IP through the tunnel. Do not route all traffic unless desired.
6. Check DNS A/AAAA responses, blocked domains, TLS passthrough, and rejection of unlisted SNI. Verify no public access to ports 53 and 443.

DoH/DoT, automated AdGuard API provisioning, UI, IPv6 and QUIC proxying are not implemented in this milestone. Native apps and ECH may fail. Existing VPN and firewall must be inspected before deployment.

RU: Используйте только приватный IP туннеля. Допустимы диапазоны RFC 1918 и 100.64.0.0/10. Настройте AdGuard через SSH-проброс, upstream gateway:5353. Не публикуйте DNS или прокси в интернет. Перед запуском проверьте занятость портов и правила Docker/firewall.
