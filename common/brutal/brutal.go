package brutal

import (
	"context"
	"encoding/binary"
	"net"
	"sync/atomic"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-mux"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	ExchangeDomain  = mux.BrutalExchangeDomain
	MinSpeedBPS     = 62500        // 500 Kbps (kernel MIN_PACING_RATE)
	MaxSpeedBPS     = 125000000000 // 1 Tbps (kernel MAX_PACING_RATE)
	DefaultCwndGain = 20           // 2.0x (kernel INIT_CWND_GAIN / hysteria2 default)
	RulesPath       = "/proc/net/tcp_brutal/rules"

	maxSpeedMbps = MaxSpeedBPS / C.MbpsToBps
)

var (
	rulesPath   = RulesPath
	nextGroupID atomic.Uint64
)

type connContextKey struct{}

// ContextWithConn attaches the underlying transport connection to ctx if not
// already present, allowing protocol routers to apply TCP Brutal options even
// when inner streams do not expose Upstream() to the raw TCP socket.
func ContextWithConn(ctx context.Context, conn net.Conn) context.Context {
	if conn == nil || ConnFromContext(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, connContextKey{}, conn)
}

func ConnFromContext(ctx context.Context) net.Conn {
	conn, _ := ctx.Value(connContextKey{}).(net.Conn)
	return conn
}

func NextGroupID() uint64 {
	for {
		id := nextGroupID.Add(1)
		if id != 0 {
			return id
		}
	}
}

func ValidateOptions(upMbps int, downMbps int) (sendBPS uint64, receiveBPS uint64, enabled bool, err error) {
	if upMbps < 0 {
		return 0, 0, false, E.New("brutal: invalid upload speed: ", upMbps)
	}
	if downMbps < 0 {
		return 0, 0, false, E.New("brutal: invalid download speed: ", downMbps)
	}
	if upMbps == 0 && downMbps == 0 {
		return 0, 0, false, nil
	}
	if uint64(upMbps) > maxSpeedMbps {
		return 0, 0, false, E.New("brutal: upload speed too large: ", upMbps)
	}
	if uint64(downMbps) > maxSpeedMbps {
		return 0, 0, false, E.New("brutal: download speed too large: ", downMbps)
	}
	sendBPS = uint64(upMbps) * C.MbpsToBps
	receiveBPS = uint64(downMbps) * C.MbpsToBps
	return sendBPS, receiveBPS, true, nil
}

// ComputeServerSendBPS calculates the server's sending rate (server -> client)
// from the server's configured up_mbps cap (0 = unlimited) and the client's
// advertised download bandwidth (0 = client did not request Brutal download).
func ComputeServerSendBPS(serverUpBPS uint64, clientReceiveBPS uint64) uint64 {
	if clientReceiveBPS == 0 {
		return 0
	}
	if serverUpBPS > 0 && clientReceiveBPS > serverUpBPS {
		return serverUpBPS
	}
	return clientReceiveBPS
}

// ComputeClientSendBPS calculates the client's sending rate (client -> server)
// from the client's configured up_mbps (0 = client did not request Brutal upload)
// and the server's advertised download bandwidth cap (0 = unlimited).
func ComputeClientSendBPS(clientUpBPS uint64, serverReceiveBPS uint64) uint64 {
	if clientUpBPS == 0 {
		return 0
	}
	if serverReceiveBPS > 0 && clientUpBPS > serverReceiveBPS {
		return serverReceiveBPS
	}
	return clientUpBPS
}

// packParams serializes struct brutal_params (__packed, 20 bytes) in little-endian:
//
//	struct brutal_params {
//	    u64 rate;      // Send rate in bytes per second
//	    u32 cwnd_gain; // CWND gain in tenths (10 = 1.0)
//	    u64 group_id;  // 0 = per-socket (v1), non-zero = shared group (v2)
//	} __packed;
func packParams(rate uint64, cwndGain uint32, groupID uint64) [20]byte {
	var raw [20]byte
	binary.LittleEndian.PutUint64(raw[0:8], rate)
	binary.LittleEndian.PutUint32(raw[8:12], cwndGain)
	binary.LittleEndian.PutUint64(raw[12:20], groupID)
	return raw
}
