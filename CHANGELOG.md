# Changelog

## Unreleased
- Support optional AdGuard DNS-over-TLS on the private interface with a certificate-verifying probe.
- Add local DNS and TLS listener health checks and wait for readiness before starting AdGuard.
- Generate initial AdGuard settings with a bcrypt password and test the full DNS path in Compose.
- Test TLS passthrough, certificate preservation, address failover and rejected destinations against a local HTTPS origin.
- Validate private tunnel addresses before Compose starts AdGuard and the gateway.
- Reject mismatched DNS replies and test UDP to TCP fallback against a local resolver.
- Initial architecture and domain routing matcher with unit tests.
