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

CI also validates Compose and builds the container.

## Русский

Приватный Smart DNS и TLS-прокси с фильтрацией AdGuard Home. Инструкция: [развёртывание](docs/deployment.md). До проверки безопасности не использовать на публичном интерфейсе. DoH/DoT и панель управления пока не реализованы.
