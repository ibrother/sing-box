package brutal

import (
	"context"
	"net"
	"net/netip"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-mux"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/debug"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/contrab/freelru"
	"github.com/sagernet/sing/contrab/maphash"
)

const defaultClientGroupCapacity = 4096

var _ adapter.ConnectionRouterEx = (*Router)(nil)

type clientKey struct {
	user string
	addr netip.Addr
}

type clientGroup struct {
	groupID uint64
	sendBPS uint64
}

type Router struct {
	router     adapter.ConnectionRouterEx
	logger     logger.ContextLogger
	sendBPS    uint64
	receiveBPS uint64
	groups     *freelru.Cache[clientKey, clientGroup]
	setOptions func(conn net.Conn, sendBPS uint64, groupID uint64) error
}

func NewRouterWithOptions(router adapter.ConnectionRouterEx, logger logger.ContextLogger, upMbps int, downMbps int) (adapter.ConnectionRouterEx, error) {
	sendBPS, receiveBPS, enabled, err := ValidateOptions(upMbps, downMbps)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return router, nil
	}
	if !debug.Enabled {
		err = CheckKernelSupport()
		if err != nil {
			return nil, err
		}
	}
	return newRouter(router, logger, sendBPS, receiveBPS, SetOptions), nil
}

func newRouter(
	router adapter.ConnectionRouterEx,
	logger logger.ContextLogger,
	sendBPS uint64,
	receiveBPS uint64,
	setOptions func(conn net.Conn, sendBPS uint64, groupID uint64) error,
) *Router {
	return &Router{
		router:     router,
		logger:     logger,
		sendBPS:    sendBPS,
		receiveBPS: receiveBPS,
		groups:     common.Must1(freelru.New[clientKey, clientGroup](defaultClientGroupCapacity, maphash.NewHasher[clientKey]().Hash32, true)),
		setOptions: setOptions,
	}
}

func (r *Router) RouteConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	if metadata.Destination.Fqdn == ExchangeDomain {
		defer conn.Close()
		return r.handleExchange(ctx, conn, metadata)
	}
	r.applyToConn(ctx, conn, metadata)
	return r.router.RouteConnection(ctx, conn, metadata)
}

func (r *Router) RoutePacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) error {
	r.applyToPacketConn(ctx, conn, metadata)
	return r.router.RoutePacketConnection(ctx, conn, metadata)
}

func (r *Router) RouteConnectionEx(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	if metadata.Destination.Fqdn == ExchangeDomain {
		err := r.handleExchange(ctx, conn, metadata)
		if err != nil {
			N.CloseOnHandshakeFailure(conn, onClose, err)
			if E.IsClosedOrCanceled(err) {
				r.logger.DebugContext(ctx, "brutal exchange closed: ", err)
			} else {
				r.logger.ErrorContext(ctx, E.Cause(err, "brutal exchange from ", metadata.Source))
			}
			return
		}
		conn.Close()
		if onClose != nil {
			onClose(nil)
		}
		return
	}
	r.applyToConn(ctx, conn, metadata)
	r.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (r *Router) RoutePacketConnectionEx(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	r.applyToPacketConn(ctx, conn, metadata)
	r.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (r *Router) handleExchange(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) error {
	clientReceiveBPS, err := mux.ReadBrutalRequest(conn)
	if err != nil {
		return E.Cause(err, "read brutal request")
	}
	if clientReceiveBPS > 0 && (clientReceiveBPS < MinSpeedBPS || clientReceiveBPS > MaxSpeedBPS) {
		err = mux.WriteBrutalResponse(conn, 0, false, "brutal: invalid bandwidth")
		if err != nil {
			return E.Cause(err, "write brutal response")
		}
		return nil
	}
	serverSendBPS := ComputeServerSendBPS(r.sendBPS, clientReceiveBPS)
	key := makeClientKey(metadata)
	if serverSendBPS > 0 {
		group, loaded := r.groups.Get(key)
		if !loaded || group.groupID == 0 {
			group.groupID = NextGroupID()
		}
		group.sendBPS = serverSendBPS
		r.groups.Add(key, group)
		// If the exchange runs over a pooled/multiplexed transport connection
		// (e.g. AnyTLS or HTTP/2), apply Brutal to that underlying TCP socket now.
		if baseConn := ConnFromContext(ctx); baseConn != nil {
			err = r.setOptions(baseConn, group.sendBPS, group.groupID)
			if err != nil && !debug.Enabled {
				r.logger.DebugContext(ctx, E.Cause(err, "apply TCP Brutal to transport connection"))
			}
		}
	} else {
		r.groups.Remove(key)
	}
	err = mux.WriteBrutalResponse(conn, r.receiveBPS, true, "")
	if err != nil {
		return E.Cause(err, "write brutal response")
	}
	return nil
}

func (r *Router) applyToConn(ctx context.Context, conn net.Conn, metadata adapter.InboundContext) {
	group, loaded := r.groups.Get(makeClientKey(metadata))
	if !loaded || group.sendBPS == 0 {
		return
	}
	targetConn := ConnFromContext(ctx)
	if targetConn == nil {
		targetConn = conn
	}
	err := r.setOptions(targetConn, group.sendBPS, group.groupID)
	if err != nil && !debug.Enabled {
		r.logger.DebugContext(ctx, E.Cause(err, "apply TCP Brutal to inbound connection"))
	}
}

func (r *Router) applyToPacketConn(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext) {
	group, loaded := r.groups.Get(makeClientKey(metadata))
	if !loaded || group.sendBPS == 0 {
		return
	}
	targetConn := ConnFromContext(ctx)
	if targetConn == nil {
		netConn, ok := common.Cast[net.Conn](conn)
		if !ok {
			return
		}
		targetConn = netConn
	}
	err := r.setOptions(targetConn, group.sendBPS, group.groupID)
	if err != nil && !debug.Enabled {
		r.logger.DebugContext(ctx, E.Cause(err, "apply TCP Brutal to inbound packet connection"))
	}
}

func makeClientKey(metadata adapter.InboundContext) clientKey {
	return clientKey{
		user: metadata.User,
		addr: metadata.Source.Addr.Unmap(),
	}
}
