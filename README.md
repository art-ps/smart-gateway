# Smart Gateway

Private selective DNS and TLS passthrough gateway with AdGuard Home.

**Development preview — not production ready.**

## Quick start

See [deployment guide](docs/deployment.md). Requires an existing trusted private tunnel. Never bind the service to a public IP.

## Development

```sh
go mod tidy
go vet ./...
go test -race ./...
go build ./cmd/gateway
```

CI starts an isolated Compose network and checks a routed DNS query through AdGuard Home.

## Русский

Приватный Smart DNS и TLS-прокси с фильтрацией AdGuard Home. Инструкция: [развёртывание](docs/deployment.md). До проверки безопасности не использовать на публичном интерфейсе. DNS-over-TLS включается отдельно через AdGuard Home. DoH и собственная панель управления пока не реализованы.
