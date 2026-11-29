package option_test

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

func TestBrutalBandwidthOptionsJSON(t *testing.T) {
	t.Parallel()
	ctx := include.Context(context.Background())

	supportedInbounds := []string{
		`{"type":"vless","tag":"in","up_mbps":100,"down_mbps":50}`,
		`{"type":"vmess","tag":"in","up_mbps":100}`,
		`{"type":"trojan","tag":"in","down_mbps":50}`,
		`{"type":"shadowsocks","tag":"in","method":"aes-128-gcm","password":"pass","up_mbps":100,"down_mbps":50}`,
		`{"type":"anytls","tag":"in","up_mbps":100,"down_mbps":50}`,
		`{"type":"snell","tag":"in","version":5,"psk":"password","up_mbps":100,"down_mbps":50}`,
	}
	for _, raw := range supportedInbounds {
		var inbound option.Inbound
		require.NoError(t, json.UnmarshalContext(ctx, []byte(raw), &inbound), raw)
	}

	supportedOutbounds := []string{
		`{"type":"vless","tag":"out","server":"127.0.0.1","server_port":443,"uuid":"bf000d23-0752-40b4-affe-68f7707a9661","up_mbps":100,"down_mbps":50}`,
		`{"type":"vmess","tag":"out","server":"127.0.0.1","server_port":443,"uuid":"bf000d23-0752-40b4-affe-68f7707a9661","up_mbps":100}`,
		`{"type":"trojan","tag":"out","server":"127.0.0.1","server_port":443,"password":"pass","down_mbps":50}`,
		`{"type":"shadowsocks","tag":"out","server":"127.0.0.1","server_port":443,"method":"aes-128-gcm","password":"pass","up_mbps":100,"down_mbps":50}`,
		`{"type":"anytls","tag":"out","server":"127.0.0.1","server_port":443,"password":"pass","up_mbps":100,"down_mbps":50}`,
		`{"type":"snell","tag":"out","server":"127.0.0.1","server_port":443,"version":4,"psk":"password","up_mbps":100,"down_mbps":50}`,
	}
	for _, raw := range supportedOutbounds {
		var outbound option.Outbound
		require.NoError(t, json.UnmarshalContext(ctx, []byte(raw), &outbound), raw)
	}

	unsupportedInbounds := []string{
		`{"type":"socks","tag":"in","up_mbps":100}`,
		`{"type":"http","tag":"in","up_mbps":100}`,
		`{"type":"mixed","tag":"in","down_mbps":100}`,
		`{"type":"direct","tag":"in","up_mbps":100}`,
		`{"type":"tuic","tag":"in","up_mbps":100}`,
		`{"type":"naive","tag":"in","up_mbps":100}`,
		`{"type":"shadowtls","tag":"in","up_mbps":100}`,
	}
	for _, raw := range unsupportedInbounds {
		var inbound option.Inbound
		err := json.UnmarshalContext(ctx, []byte(raw), &inbound)
		require.Error(t, err, "unsupported inbound should reject up_mbps/down_mbps: %s", raw)
	}

	unsupportedOutbounds := []string{
		`{"type":"socks","tag":"out","server":"127.0.0.1","server_port":1080,"up_mbps":100}`,
		`{"type":"http","tag":"out","server":"127.0.0.1","server_port":1080,"up_mbps":100}`,
		`{"type":"direct","tag":"out","up_mbps":100}`,
		`{"type":"tuic","tag":"out","server":"127.0.0.1","server_port":443,"up_mbps":100}`,
		`{"type":"ssh","tag":"out","server":"127.0.0.1","server_port":22,"up_mbps":100}`,
		`{"type":"shadowtls","tag":"out","server":"127.0.0.1","server_port":443,"up_mbps":100}`,
	}
	for _, raw := range unsupportedOutbounds {
		var outbound option.Outbound
		err := json.UnmarshalContext(ctx, []byte(raw), &outbound)
		require.Error(t, err, "unsupported outbound should reject up_mbps/down_mbps: %s", raw)
	}
}
