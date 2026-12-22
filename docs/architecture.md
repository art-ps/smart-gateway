# Smart Gateway — architecture

Status: development preview.

Private self-hosted gateway for Ubuntu 24.04. Optional RU/EN administration panel on host loopback port 9090.

AdGuard Home handles DNS filtering and forwards allowed queries to a private Go DNS router. Selected domains receive the gateway IPv4; other queries resolve normally. A separate TCP TLS passthrough proxy routes only explicitly allowed SNI names. DoH and proxy share port 443 only through a hostname-aware TCP multiplexer; DoT uses 853. Only the configured DoH hostname terminates TLS on the gateway. The HTTPS listener is bound to loopback and forwards DNS messages to AdGuard over TCP. All other allowed names use TLS passthrough.

Security: private WireGuard network or source-IP ACL for both DNS and proxy; DoH client IDs alone do not authenticate proxy connections. Default deny, reject private/reserved upstream addresses and pin validated IPs before dialing, bounded connections and timeouts, no public recursive DNS. Admin only on private network. No credentials in Git.

Before deployment inspect existing listeners, verify upstream availability, DNS records, IPv6, QUIC and ECH compatibility. Do not change existing VPN or firewall until reviewed.

MVP: domain matching, DNS routing, TLS proxy, AdGuard integration, integration tests, compose and deployment guide. The panel manages a shared rule set. `--issue-profile` creates an Apple DNS profile for the DoT setup.
