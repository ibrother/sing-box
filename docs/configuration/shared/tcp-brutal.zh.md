### 系统要求

* Linux（5.10 及以上）
* 已安装并加载 `brutal` 拥塞控制算法内核模块

在支持的 TCP 协议（`vless`、`vmess`、`trojan`、`shadowsocks`、`anytls`、`snell`）上直接使用顶层 `up_mbps` / `down_mbps` 字段时，执行 Brutal 发包控制的一侧需要安装 **TCP Brutal v2**（支持 group 机制并提供 `/proc/net/tcp_brutal/rules`）。

参阅 [tcp-brutal](https://github.com/HyNetworks/tcp-brutal)。

### 独立带宽字段（`up_mbps`、`down_mbps`）

TCP Brutal v2 支持 socket group，允许未启用多路复用的 TCP 协议（例如 `vless` + Reality + Vision）让同一客户端的所有连接共享一个总速率上限，无需开启 `multiplex`。

* 可单独配置 `up_mbps`、`down_mbps` 或同时配置（单位 Mbps）；未配置或为 `0` 时，服务端表示该方向不限速，客户端表示该方向不启用 Brutal。
* 配置任一字段即启用基于 `_BrutalBwExchange` 的带宽协商。
* 在入站（服务端）配置后，启动时会检查 Linux 平台与 `/proc/net/tcp_brutal/rules` 文件是否存在，缺失将直接报错退出。
* 在非 Linux 出站（macOS、Windows、Android、iOS）上，仍可配置 `down_mbps` 与 Linux 服务端协商下载加速；在 Linux 出站上，配置 `up_mbps` 时启动会检测 `/proc/net/tcp_brutal/rules`。
* 与 `multiplex.brutal` 及 QUIC 传输层冲突。

### 多路复用 Brutal 对象

用于 [`multiplex.brutal`](/zh/configuration/shared/multiplex/#brutal)（兼容 TCP Brutal v1）：

```json
{
  "enabled": true,
  "up_mbps": 100,
  "down_mbps": 100
}
```

### 字段

#### enabled

启用 TCP Brutal 拥塞控制算法。

#### up_mbps, down_mbps

==必填==（用于 `multiplex.brutal` 时）

上传和下载带宽，以 Mbps 为单位。
