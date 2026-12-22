# Changelog

## Unreleased
- Support Tailscale with split DNS through `compose.tailscale.yaml`; no certificate or device profile needed.
- Rename `ZT_IF`/`ZT_IP` to `VPN_IF`/`VPN_IP` in the host network script. Existing installations must update `/etc/default/smart-gateway-network` when they reinstall the script.
- Route claude.com and *.claude.com in the example domain list.
- Log proxy denials with client address, SNI and reason.
- Replace the absolute proxy deadline with an idle timeout of 5 minutes.
- Add a host network script and systemd unit for ZeroTier with firewall and DNAT.
- Add `--issue-profile` to issue a name-constrained DoT CA, certificate and Apple DNS `.mobileconfig`.
- Add `compose.zerotier.yaml` and a configurable `TLS_PORT`.
- Add a token-protected RU/EN web panel for live domain rules, route checks and gateway status.
- Add opt-in DNS-over-HTTPS on the private TLS port with AdGuard filtering and a verified POST probe.
- Support optional AdGuard DNS-over-TLS on the private interface with a certificate-verifying probe.
- Add local DNS and TLS listener health checks and wait for readiness before starting AdGuard.
- Generate initial AdGuard settings with a bcrypt password and test the full DNS path in Compose.
- Test TLS passthrough, certificate preservation, address failover and rejected destinations against a local HTTPS origin.
- Validate private tunnel addresses before Compose starts AdGuard and the gateway.
- Reject mismatched DNS replies and test UDP to TCP fallback against a local resolver.
- Initial architecture and domain routing matcher with unit tests.
