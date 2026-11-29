### 结构

```json
{
  "type": "vmess",
  "tag": "vmess-in",

  ... // 监听字段

  "up_mbps": 100,
  "down_mbps": 100,
  "users": [
    {
      "name": "sekai",
      "uuid": "bf000d23-0752-40b4-affe-68f7707a9661",
      "alterId": 0
    }
  ],
  "tls": {},
  "multiplex": {},
  "transport": {}
}
```

### 监听字段

参阅 [监听字段](/zh/configuration/shared/listen/)。

### 字段

#### up_mbps, down_mbps

TCP Brutal v2 最大带宽，以 Mbps 为单位。

为空则该方向不限速；配置任一字段即启用 TCP Brutal v2 协商。

与 `multiplex.brutal` 和 QUIC `transport` 冲突。

参阅 [TCP Brutal](/zh/configuration/shared/tcp-brutal/)。

#### users

==必填==

VMess 用户。

| Alter ID | 描述    |
|----------|-------|
| 0        | 禁用旧协议 |
| > 0      | 启用旧协议 |

!!! warning ""

    提供旧协议支持（VMess MD5 身份验证）仅出于兼容性目的，不建议使用 alterId > 1。

#### tls

TLS 配置, 参阅 [TLS](/zh/configuration/shared/tls/#入站)。

#### multiplex

参阅 [多路复用](/zh/configuration/shared/multiplex#入站)。

#### transport

V2Ray 传输配置，参阅 [V2Ray 传输层](/zh/configuration/shared/v2ray-transport/)。
