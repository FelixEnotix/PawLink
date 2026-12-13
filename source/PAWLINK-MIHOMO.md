# mihomo v1.19.30 (PawLink patch)

Based on `github.com/metacubex/mihomo@v1.19.30` with sixteen PawLink changes and targeted upstream fixes.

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

9. `adapter/adapter.go`: URLTest consumes its pre-opened connection only once. If a valid HTTP
   response closes keep-alive, the next request dials through the same proxy again. Previously
   it received the closed socket and falsely marked a working endpoint as cold-only. Regression:
   `adapter/urltest_pawlink_test.go` checks persistent and closing HTTP servers.

10. `hub/route/proxies.go`: controller delay tests inherit the HTTP request context. Cancelling a
    losing readiness check stops its network work instead of leaving it running until the timeout.
    Regression: `hub/route/proxies_pawlink_test.go`.

11. `component/ca/fingerprint.go`: comma-separated SHA-256 certificate pins accept any configured
    pin, retaining the existing leaf and CA verification rules. Xray's `pinnedPeerCertSha256`
    arrays are converted to this representation on Windows and Android. Invalid pins still fail
    configuration validation. Regression: `TestFingerprintVerifierAcceptsAnyConfiguredPin`.

12. `transport/xhttp/conn.go`, `reuse.go`, `client.go`: synchronize deadline updates and close;
    ignore superseded timer callbacks and close resources once. Closed reuse managers cannot create
    new transports. Packet upload rejects writes after cancellation. Regressions reproduced data
    races, a nil timer reset panic, duplicate resource release and accepted data after close.

13. `transport/xhttp/config.go`, `reuse.go`, `xpadding.go`: inclusive ranges support the native
    integer maximum without overflowing; reuse counters use 64-bit atomics; duration multipliers
    are validated before conversion. Session entropy calculation saturates at the required threshold
    instead of computing huge arbitrary-precision powers. Session IDs and padding are bounded by
    the HTTP metadata budget (1 MiB); packet size ranges must be strictly positive. Explicit zero
    padding uses the protocol defaults, matching upstream issue #3068. Normal session entropy and
    valid configuration values retain their meaning.

14. `adapter/inbound/util.go`: widen the SOCKS domain length before adding offsets, following
    upstream PR #3359. Encoded domains of length 253 formerly used the wrong port; lengths 254 and
    255 panicked. Regression and fuzzing cover every encoded domain length and arbitrary ports.

15. `transport/vmess/websocket.go`: serialize early-data writes, including `WriteBuffer`, so
    concurrent initial writes cannot start multiple HTTP upgrades on the same socket. The local
    reproducer started eight upgrade attempts before the fix and exactly one afterward.

16. `go.mod`, `go.sum`: update `gobwas/ws` to 1.5.0, `andybalholm/brotli` to 1.2.7 and
    `klauspost/compress` to 1.20.2 for GO-2026-6940, GO-2026-6888 and GO-2026-6865.
    Android native and the Windows/Android WDTT modules carry matching applicable versions.
    No wholesale upstream core upgrade is included.

Used by the Android core (`native/go.mod` replace) and by `scripts/build-mihomo.ps1` for Windows.
Windows bundling verifies a SHA-256 manifest of the sources, build scripts and executable;
preserved file timestamps can no longer silently retain an outdated binary.

Upstream fixes retained in this base:

- `8010193` bounds DoH dial and TLS handshake time after the HTTP transport detaches from a DNS request.
- `e4dd968` preserves compatible fake-IP pools' allocation position during config reload.
- `69c1631` preserves data read alongside an HTTP CONNECT response.
- `5b79f3c` updates TCP Fast Open for the current Go toolchain, and `de439c8` updates
  `sing` to 0.5.9 so buffered data is consumed before reading from upstream.
