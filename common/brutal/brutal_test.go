package brutal

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/debug"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestPackParams(t *testing.T) {
	t.Parallel()
	rate := uint64(12500000)
	gain := uint32(20)
	groupID := uint64(0x0102030405060708)

	raw := packParams(rate, gain, groupID)
	require.Len(t, raw, 20)
	require.Equal(t, rate, binary.LittleEndian.Uint64(raw[0:8]))
	require.Equal(t, gain, binary.LittleEndian.Uint32(raw[8:12]))
	require.Equal(t, groupID, binary.LittleEndian.Uint64(raw[12:20]))
}

func TestValidateOptions(t *testing.T) {
	t.Parallel()

	sendBPS, receiveBPS, enabled, err := ValidateOptions(0, 0)
	require.NoError(t, err)
	require.False(t, enabled)
	require.Zero(t, sendBPS)
	require.Zero(t, receiveBPS)

	sendBPS, receiveBPS, enabled, err = ValidateOptions(100, 0)
	require.NoError(t, err)
	require.True(t, enabled)
	require.Equal(t, uint64(100*C.MbpsToBps), sendBPS)
	require.Zero(t, receiveBPS)

	sendBPS, receiveBPS, enabled, err = ValidateOptions(0, 50)
	require.NoError(t, err)
	require.True(t, enabled)
	require.Zero(t, sendBPS)
	require.Equal(t, uint64(50*C.MbpsToBps), receiveBPS)

	sendBPS, receiveBPS, enabled, err = ValidateOptions(100, 200)
	require.NoError(t, err)
	require.True(t, enabled)
	require.Equal(t, uint64(100*C.MbpsToBps), sendBPS)
	require.Equal(t, uint64(200*C.MbpsToBps), receiveBPS)

	_, _, _, err = ValidateOptions(-1, 100)
	require.Error(t, err)

	_, _, _, err = ValidateOptions(100, -1)
	require.Error(t, err)

	_, _, _, err = ValidateOptions(1000001, 0)
	require.Error(t, err)

	_, _, _, err = ValidateOptions(0, 1000001)
	require.Error(t, err)
}

func TestComputeBandwidth(t *testing.T) {
	t.Parallel()
	mbps := func(v uint64) uint64 { return v * C.MbpsToBps }

	// Server sending rate (server -> client)
	require.Equal(t, uint64(0), ComputeServerSendBPS(mbps(100), 0))
	require.Equal(t, mbps(50), ComputeServerSendBPS(mbps(100), mbps(50)))
	require.Equal(t, mbps(100), ComputeServerSendBPS(mbps(100), mbps(200)))
	require.Equal(t, mbps(80), ComputeServerSendBPS(0, mbps(80)))

	// Client sending rate (client -> server)
	require.Equal(t, uint64(0), ComputeClientSendBPS(0, mbps(100)))
	require.Equal(t, mbps(50), ComputeClientSendBPS(mbps(50), mbps(100)))
	require.Equal(t, mbps(100), ComputeClientSendBPS(mbps(200), mbps(100)))
	require.Equal(t, mbps(80), ComputeClientSendBPS(mbps(80), 0))
}

func TestCheckKernelSupportAndStartupValidation(t *testing.T) {
	if runtime.GOOS != "linux" {
		err := CheckKernelSupport()
		require.Error(t, err)
		require.Contains(t, err.Error(), "only supported on Linux")
		return
	}
	if debug.Enabled {
		t.Skip("startup kernel check is bypassed when debug build tag is enabled")
	}

	origPath := rulesPath
	t.Cleanup(func() {
		rulesPath = origPath
	})

	// Missing rules file should fail with actionable error message.
	rulesPath = filepath.Join(t.TempDir(), "nonexistent-rules")
	err := CheckKernelSupport()
	require.Error(t, err)
	require.Contains(t, err.Error(), "tcp-brutal v2")
	require.Contains(t, err.Error(), rulesPath)

	// Inbound router with up_mbps or down_mbps fails at startup when rules file is missing.
	_, err = NewRouterWithOptions(&nopRouter{}, logger.NOP(), 100, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), rulesPath)

	_, err = NewRouterWithOptions(&nopRouter{}, logger.NOP(), 0, 100)
	require.Error(t, err)
	require.Contains(t, err.Error(), rulesPath)

	// Disabled inbound does not check rules file.
	r, err := NewRouterWithOptions(&nopRouter{}, logger.NOP(), 0, 0)
	require.NoError(t, err)
	require.NotNil(t, r)

	// Linux outbound with up_mbps > 0 fails at startup when rules file is missing.
	_, err = NewClientWithOptions(logger.NOP(), nil, 100, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), rulesPath)

	// Linux outbound with only down_mbps > 0 does not require local kernel module.
	c, err := NewClientWithOptions(logger.NOP(), nil, 0, 100)
	require.NoError(t, err)
	require.NotNil(t, c)

	// Present rules file succeeds for both inbound and outbound.
	fakeRules := filepath.Join(t.TempDir(), "rules")
	require.NoError(t, os.WriteFile(fakeRules, nil, 0o644))
	rulesPath = fakeRules

	require.NoError(t, CheckKernelSupport())
	_, err = NewRouterWithOptions(&nopRouter{}, logger.NOP(), 100, 100)
	require.NoError(t, err)
	_, err = NewClientWithOptions(logger.NOP(), nil, 100, 100)
	require.NoError(t, err)
}

type appliedRecord struct {
	conn    net.Conn
	sendBPS uint64
	groupID uint64
}

type mockRecorder struct {
	access  sync.Mutex
	records []appliedRecord
}

func (m *mockRecorder) set(conn net.Conn, sendBPS uint64, groupID uint64) error {
	m.access.Lock()
	m.records = append(m.records, appliedRecord{conn: conn, sendBPS: sendBPS, groupID: groupID})
	m.access.Unlock()
	return nil
}

func (m *mockRecorder) snapshot() []appliedRecord {
	m.access.Lock()
	defer m.access.Unlock()
	out := make([]appliedRecord, len(m.records))
	copy(out, m.records)
	return out
}

type nopRouter struct{}

func (n *nopRouter) RouteConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	return nil
}

func (n *nopRouter) RoutePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	return nil
}

func (n *nopRouter) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

func (n *nopRouter) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

func TestRouterAndClientNegotiationAndGroups(t *testing.T) {
	t.Parallel()
	mbps := func(v uint64) uint64 { return v * C.MbpsToBps }

	cases := []struct {
		name               string
		serverUp, serverDn int
		clientUp, clientDn int
		wantServerSend     uint64
		wantClientSend     uint64
	}{
		{
			name:           "bidirectional capped both ways",
			serverUp:       100,
			serverDn:       200,
			clientUp:       300,
			clientDn:       50,
			wantServerSend: mbps(50),
			wantClientSend: mbps(200),
		},
		{
			name:           "server up only and client down only",
			serverUp:       100,
			serverDn:       0,
			clientUp:       0,
			clientDn:       200,
			wantServerSend: mbps(100),
			wantClientSend: 0,
		},
		{
			name:           "server down only and client up only",
			serverUp:       0,
			serverDn:       100,
			clientUp:       200,
			clientDn:       0,
			wantServerSend: 0,
			wantClientSend: mbps(100),
		},
		{
			name:           "server down only with bidirectional client",
			serverUp:       0,
			serverDn:       100,
			clientUp:       50,
			clientDn:       80,
			wantServerSend: mbps(80),
			wantClientSend: mbps(50),
		},
		{
			name:           "server up only with bidirectional client",
			serverUp:       100,
			serverDn:       0,
			clientUp:       50,
			clientDn:       200,
			wantServerSend: mbps(100),
			wantClientSend: mbps(50),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			serverRec := &mockRecorder{}
			clientRec := &mockRecorder{}

			sUp, sDn, _, err := ValidateOptions(tc.serverUp, tc.serverDn)
			require.NoError(t, err)
			cUp, cDn, _, err := ValidateOptions(tc.clientUp, tc.clientDn)
			require.NoError(t, err)

			router := newRouter(&nopRouter{}, logger.NOP(), sUp, sDn, serverRec.set)
			clientAddr := M.SocksaddrFrom(netip.MustParseAddr("198.51.100.10"), 12345)

			var exchangeCount atomic.Int32
			client := newClient(logger.NOP(), func(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
				exchangeCount.Add(1)
				cConn, sConn := net.Pipe()
				go router.RouteConnectionEx(ctx, sConn, adapter.InboundContext{
					User:        "alice",
					Source:      clientAddr,
					Destination: destination,
				}, nil)
				return cConn, nil
			}, cUp, cDn, clientRec.set)

			// Concurrent EnsureExchanged calls should share a single exchange.
			var wg sync.WaitGroup
			for range 5 {
				wg.Go(func() {
					require.NoError(t, client.EnsureExchanged(context.Background()))
				})
			}
			wg.Wait()
			require.Equal(t, int32(1), exchangeCount.Load())
			require.Equal(t, tc.wantClientSend, client.NegotiatedSendBPS())

			// Simulate two data connections from the same client (alice, 198.51.100.10).
			for range 2 {
				cConn, sConn := net.Pipe()
				router.RouteConnectionEx(context.Background(), sConn, adapter.InboundContext{
					User:        "alice",
					Source:      clientAddr,
					Destination: M.ParseSocksaddrHostPort("example.com", 443),
				}, nil)
				cConn.Close()
			}

			sRecords := serverRec.snapshot()
			if tc.wantServerSend == 0 {
				require.Empty(t, sRecords)
			} else {
				require.Len(t, sRecords, 2)
				require.Equal(t, tc.wantServerSend, sRecords[0].sendBPS)
				require.Equal(t, tc.wantServerSend, sRecords[1].sendBPS)
				require.NotZero(t, sRecords[0].groupID)
				require.Equal(t, sRecords[0].groupID, sRecords[1].groupID, "connections from same (user, IP) must share group_id")
			}

			// Reset should trigger a fresh exchange on next EnsureExchanged.
			client.Reset()
			require.NoError(t, client.EnsureExchanged(context.Background()))
			require.Equal(t, int32(2), exchangeCount.Load())
		})
	}
}

func TestServerGroupIsolationByUserAndIP(t *testing.T) {
	t.Parallel()
	serverRec := &mockRecorder{}
	router := newRouter(&nopRouter{}, logger.NOP(), uint64(100*C.MbpsToBps), uint64(100*C.MbpsToBps), serverRec.set)

	exchangeAndConnect := func(user string, ip string, downMbps int) appliedRecord {
		src := M.SocksaddrFrom(netip.MustParseAddr(ip), 50000)
		_, cDn, _, err := ValidateOptions(0, downMbps)
		require.NoError(t, err)
		client := newClient(logger.NOP(), func(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
			cConn, sConn := net.Pipe()
			go router.RouteConnectionEx(ctx, sConn, adapter.InboundContext{
				User:        user,
				Source:      src,
				Destination: destination,
			}, nil)
			return cConn, nil
		}, 0, cDn, func(net.Conn, uint64, uint64) error { return nil })
		require.NoError(t, client.EnsureExchanged(context.Background()))

		before := len(serverRec.snapshot())
		cConn, sConn := net.Pipe()
		router.RouteConnectionEx(context.Background(), sConn, adapter.InboundContext{
			User:        user,
			Source:      src,
			Destination: M.ParseSocksaddrHostPort("example.com", 443),
		}, nil)
		cConn.Close()
		after := serverRec.snapshot()
		require.Len(t, after, before+1)
		return after[before]
	}

	recA1 := exchangeAndConnect("alice", "198.51.100.1", 50)
	recA1Again := exchangeAndConnect("alice", "198.51.100.1", 50)
	recA2 := exchangeAndConnect("alice", "198.51.100.2", 80)
	recB1 := exchangeAndConnect("bob", "198.51.100.1", 60)

	require.Equal(t, recA1.groupID, recA1Again.groupID, "same user and same IP share group_id")
	require.NotEqual(t, recA1.groupID, recA2.groupID, "same user on different IPs get distinct group_id")
	require.NotEqual(t, recA1.groupID, recB1.groupID, "different users on same IP get distinct group_id")
	require.NotEqual(t, recA2.groupID, recB1.groupID)
}

func TestClientExchangeFailureWhenServerUnsupported(t *testing.T) {
	t.Parallel()
	client := newClient(logger.NOP(), func(ctx context.Context, destination M.Socksaddr) (net.Conn, error) {
		cConn, sConn := net.Pipe()
		// Simulate server that doesn't support _BrutalBwExchange and closes immediately.
		go func() {
			var buf [8]byte
			_, _ = sConn.Read(buf[:])
			sConn.Close()
		}()
		return cConn, nil
	}, uint64(50*C.MbpsToBps), uint64(100*C.MbpsToBps), func(net.Conn, uint64, uint64) error { return nil })

	err := client.EnsureExchanged(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "brutal exchange")
}
