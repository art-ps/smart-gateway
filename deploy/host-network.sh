#!/usr/bin/env bash
# Host network setup for the VPN deployment (Tailscale or ZeroTier). Idempotent. Needs root.
# Required env: VPN_IF VPN_IP GW_IP BRIDGE
set -euo pipefail
: "${VPN_IF:?}" "${VPN_IP:?}" "${GW_IP:?}" "${BRIDGE:?}"

# Let Docker bind VPN_IP before the VPN assigns it.
f=/etc/sysctl.d/90-smart-gateway.conf
echo 'net.ipv4.ip_nonlocal_bind=1' > "$f"
sysctl -q -p "$f"

# Client IP is preserved; goes through FORWARD, bypassing ufw INPUT.
dnat=(-i "$VPN_IF" -d "$VPN_IP" -p tcp --dport 443 -j DNAT --to-destination "$GW_IP:8443")
iptables -t nat -C PREROUTING "${dnat[@]}" 2>/dev/null || iptables -t nat -I PREROUTING "${dnat[@]}"

# New connections into the gateway bridge only from the VPN or the bridge itself.
iptables -N SMARTGW 2>/dev/null || true
iptables -F SMARTGW
iptables -A SMARTGW -i "$BRIDGE" -j RETURN
iptables -A SMARTGW -i "$VPN_IF" -j RETURN
iptables -A SMARTGW -m conntrack --ctstate NEW -j DROP
iptables -C DOCKER-USER -o "$BRIDGE" -j SMARTGW 2>/dev/null || iptables -I DOCKER-USER -o "$BRIDGE" -j SMARTGW
