FROM golang:1.25-alpine AS build
WORKDIR /src
COPY . .
RUN go mod tidy && CGO_ENABLED=0 go build -trimpath -o /gateway ./cmd/gateway
FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /gateway /usr/local/bin/gateway
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/gateway"]
