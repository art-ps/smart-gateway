FROM golang:1.25-alpine AS build
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /gateway ./cmd/gateway
FROM alpine:3.22
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /gateway /usr/local/bin/gateway
RUN mkdir -p /var/lib/smart-gateway && chown 65532:65532 /var/lib/smart-gateway && chmod 700 /var/lib/smart-gateway
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/gateway"]
