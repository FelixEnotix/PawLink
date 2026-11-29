# mihomo v1.19.30 (PawLink patch)

Based on `github.com/metacubex/mihomo@v1.19.30` with eight PawLink changes and targeted upstream fixes.

1. `tunnel/connection.go`:
UDP destination-NAT restore uses the destination the application sent to most recently
instead of the first one. Without it a game that talked to a server by hostname (fake-ip)
and then by its real IP from the same socket received replies from the fake-ip address
(CS2: "Sending connect packet to unexpected address 198.18.x.x"). Test: `tunnel/pawlink_nat_test.go`.

2. `adapter/adapter.go` (URLTest with unified delay): when the second, timed request fails, the
   first measurement is returned instead of the whole elapsed time, and the second request is capped
   (3x the first, at least 3 s). Before, a stalled keep-alive reported the probe timeout (8000 ms) as the delay.

3. `adapter/adapter.go`: `WithColdOnlyFlag(ctx, *bool)` - URLTest sets the flag when the warm request
   failed and the value is the cold setup time. PawLink's `native/ping` then prefers warm samples
   (a cold value looked like a 500-1000 ms ping). Callers that do not set the flag are unaffected.
   `MarkColdOnly(ctx)` sets that flag (used by the `native/ping` tests).

4. `hub/route/cache.go`: `POST /cache/dns/flush` also resets pooled DNS connections of all resolvers.
   The Windows backend calls it after the PC wakes up (dead DoH connections made every server with a
   domain name "unreachable" and auto-select jumped to a server reachable by IP).

5. `component/dialer/handshake_health.go` (+ test), `component/dialer/dialer.go`, `transport/vmess/tls.go`,
   `transport/vmess/websocket.go`, `hub/executor/executor.go`, `hub/route/cache.go`: server addresses that
   accept a TCP connection but never answer the handshake are skipped. A provider publishes several A records
   per server and a part of them is filtered on the way (SYN answered, ClientHello dropped); the dialer picked
   such an address by the TCP connection alone, so 28-46 % of new connections waited 5 s and failed
   (`tcp-concurrent`; 4 % in bursts without it). `vmess.StreamTLSConn` and the websocket TLS path report the
   handshake result (`dialer.ReportHandshake`); two silent handshakes in a row set an address aside for
   10 min / 30 min / 90 min / 4 h while the name has another address; a completed handshake clears it; when
   every address is set aside all are used. The list is saved in `silent-addresses.json` next to the config.
   Controller: `GET /cache/silent-addresses`, `POST /cache/silent-addresses/flush`.

6. `hub/route/proxies.go`: `GET /proxies/{name}/delay` also returns `"cold": true` when the timed request
   failed and the value is the connection setup time (change 3). The Windows backend keeps such values out of
   the ping unless nothing else was measured (`health/latency_probe.py`), like `native/ping` on Android.

7. `adapter/outbound/wireguard_pawlink.go` (+ test; hooks in `wireguard.go` marked `PawLink`): WireGuard /
   AmneziaWG stall guard. The sing-wireguard client bind keeps one UDP socket (source port) for its whole life.
   On networks with DPI one flow can be dropped for good while a flow from another port passes (WARP with
   AmneziaWG I1: a "dead" port stayed unanswered for 284 s, new ports connected in ~70 % of tries), so the tunnel
   stayed "connected" with no traffic until reconnect. Every 5 s the guard reads the device counters (`IpcGet`);
   when more than keepalives was sent, nothing was received for 20 s and there was no handshake for 20 s, it
   expires the current keys and re-opens the bind (`BindUpdate`, new source port); the next packet the user sends
   starts a handshake, so the new flow begins with the AmneziaWG I1-I5/junk packets and the handshake, like a fresh
   connection. The guard starts no handshake itself (a dead server nobody uses is not knocked at forever: rotations
   stop when WireGuard gives up its retries). Cooldown 15 s. A working or idle tunnel is never touched.

8. `component/sniffer/dispatcher.go`: failed TCP sniffing no longer disables inspection of the
   entire destination IP:port for ten minutes. Different connections and virtual hosts sharing an
   IP can carry valid TLS after earlier failures; skipping them lost a `.ru` DIRECT exception and
   selected the browser's PROXY rule instead. Recovered names are normalized to lowercase for DNS
   matching without replacing the actual TLS/QUIC peer IP. Regression:
   `TestTCPDomainRecoveryAfterFailures` (valid TLS after eight failures, including uppercase SNI).

Used by the Android core (`native/go.mod` replace) and by `scripts/build-mihomo.ps1` for Windows.
Windows bundling verifies a SHA-256 manifest of the sources, build scripts and executable;
preserved file timestamps can no longer silently retain an outdated binary.

Upstream fixes retained in this base:

- `8010193` bounds DoH dial and TLS handshake time after the HTTP transport detaches from a DNS request.
- `e4dd968` preserves compatible fake-IP pools' allocation position during config reload.
- `69c1631` preserves data read alongside an HTTP CONNECT response.
- `5b79f3c` updates TCP Fast Open for the current Go toolchain, and `de439c8` updates
  `sing` to 0.5.9 so buffered data is consumed before reading from upstream.
