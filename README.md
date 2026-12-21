# Smart Gateway

Private selective DNS and TLS passthrough gateway with AdGuard Home.

**Development preview — not production ready.**

## Quick start

See [deployment guide](docs/deployment.md). Requires an existing trusted private tunnel. Never bind the service to a public IP.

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

Приватный Smart DNS и TLS-прокси с фильтрацией AdGuard Home. Инструкция: [развёртывание](docs/deployment.md). До проверки безопасности не использовать на публичном интерфейсе. DNS-over-TLS и DNS-over-HTTPS включаются отдельно или вместе. Для управления фильтрами используйте панель AdGuard Home.
