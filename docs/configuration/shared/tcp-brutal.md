### Requirements

* Linux (5.10 or later)
* `brutal` congestion control algorithm kernel module installed

For standalone `up_mbps` / `down_mbps` fields on supported TCP protocols (`vless`, `vmess`, `trojan`, `shadowsocks`, `anytls`, `snell`), **TCP Brutal v2** (with group support, exposing `/proc/net/tcp_brutal/rules`) is required on the side that performs Brutal pacing.

See [tcp-brutal](https://github.com/HyNetworks/tcp-brutal) for details.

### Standalone Bandwidth Fields (`up_mbps`, `down_mbps`)

TCP Brutal v2 supports socket groups, allowing non-multiplexed TCP protocols (such as `vless` with Reality + Vision) to share a single rate limit across all connections of a client without enabling `multiplex`.

* Either `up_mbps`, `down_mbps`, or both can be set (in Mbps); `0` or omitted means unlimited on the server or disabled for that direction on the client.
* Setting either field enables TCP Brutal v2 bandwidth negotiation via `_BrutalBwExchange`.
* On Linux inbounds, `/proc/net/tcp_brutal/rules` is checked at startup; if missing, startup fails with an error.
* On non-Linux outbounds (macOS, Windows, Android, iOS), `down_mbps` can still be configured to negotiate download acceleration with a Linux server. On Linux outbounds, setting `up_mbps` checks `/proc/net/tcp_brutal/rules` at startup.
* Conflicts with `multiplex.brutal` and QUIC transport.

### Multiplex Brutal Object

Used inside [`multiplex.brutal`](/configuration/shared/multiplex/#brutal) (TCP Brutal v1 compatible):

```json
{
  "enabled": true,
  "up_mbps": 100,
  "down_mbps": 100
}
```

### Fields

#### enabled

Enable TCP Brutal congestion control algorithm.

#### up_mbps, down_mbps

==Required== (for `multiplex.brutal`)

Upload and download bandwidth, in Mbps.
