package brutal

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-mux"
	"github.com/sagernet/sing/common/debug"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type captureConnKey struct{}

type captureConnSlot struct {
	access sync.Mutex
	conn   net.Conn
}

func (s *captureConnSlot) Set(conn net.Conn) {
	s.access.Lock()
	s.conn = conn
	s.access.Unlock()
}

func (s *captureConnSlot) Get() net.Conn {
	s.access.Lock()
	conn := s.conn
	s.access.Unlock()
	return conn
}

func withCaptureConn(ctx context.Context) (context.Context, *captureConnSlot) {
	slot := &captureConnSlot{}
	return context.WithValue(ctx, captureConnKey{}, slot), slot
}

func captureConnFromContext(ctx context.Context) *captureConnSlot {
	slot, _ := ctx.Value(captureConnKey{}).(*captureConnSlot)
	return slot
}

type Client struct {
	logger       logger.ContextLogger
	dialExchange func(ctx context.Context, destination M.Socksaddr) (net.Conn, error)
	sendBPS      uint64
	receiveBPS   uint64
	groupID      uint64
	setOptions   func(conn net.Conn, sendBPS uint64, groupID uint64) error

	access            sync.Mutex
	exchanged         atomic.Bool
	negotiatedSendBPS atomic.Uint64
	exchanging        chan struct{}
}

func NewClientWithOptions(
	logger logger.ContextLogger,
	dialExchange func(ctx context.Context, destination M.Socksaddr) (net.Conn, error),
	upMbps int,
	downMbps int,
) (*Client, error) {
	sendBPS, receiveBPS, enabled, err := ValidateOptions(upMbps, downMbps)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, nil
	}
	if Available && sendBPS > 0 && !debug.Enabled {
		err = CheckKernelSupport()
		if err != nil {
			return nil, err
		}
	}
	return newClient(logger, dialExchange, sendBPS, receiveBPS, SetOptions), nil
}

func newClient(
	logger logger.ContextLogger,
	dialExchange func(ctx context.Context, destination M.Socksaddr) (net.Conn, error),
	sendBPS uint64,
	receiveBPS uint64,
	setOptions func(conn net.Conn, sendBPS uint64, groupID uint64) error,
) *Client {
	return &Client{
		logger:       logger,
		dialExchange: dialExchange,
		sendBPS:      sendBPS,
		receiveBPS:   receiveBPS,
		groupID:      NextGroupID(),
		setOptions:   setOptions,
	}
}

func (c *Client) GroupID() uint64 {
	return c.groupID
}

func (c *Client) NegotiatedSendBPS() uint64 {
	return c.negotiatedSendBPS.Load()
}

func (c *Client) WrapDialer(dialer N.Dialer) N.Dialer {
	if c == nil {
		return dialer
	}
	return &clientDialer{
		Dialer: dialer,
		client: c,
	}
}

func (c *Client) EnsureExchanged(ctx context.Context) error {
	if c == nil || c.exchanged.Load() {
		return nil
	}
	for {
		c.access.Lock()
		if c.exchanged.Load() {
			c.access.Unlock()
			return nil
		}
		if c.exchanging != nil {
			wait := c.exchanging
			c.access.Unlock()
			select {
			case <-wait:
				continue
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		done := make(chan struct{})
		c.exchanging = done
		c.access.Unlock()

		actualSendBPS, capturedConn, err := c.exchange(ctx)

		c.access.Lock()
		if err == nil {
			c.negotiatedSendBPS.Store(actualSendBPS)
			c.exchanged.Store(true)
		}
		c.exchanging = nil
		close(done)
		c.access.Unlock()

		if err != nil {
			return E.Cause(err, "brutal exchange")
		}
		if actualSendBPS > 0 && capturedConn != nil {
			c.Apply(capturedConn)
		}
		return nil
	}
}

func (c *Client) exchange(ctx context.Context) (uint64, net.Conn, error) {
	exchangeCtx, capture := withCaptureConn(ctx)
	conn, err := c.dialExchange(exchangeCtx, M.Socksaddr{Fqdn: ExchangeDomain})
	if err != nil {
		return 0, nil, err
	}
	stopClose := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer func() {
		stopClose()
		conn.Close()
	}()
	err = mux.WriteBrutalRequest(conn, c.receiveBPS)
	if err != nil {
		if !stopClose() {
			return 0, nil, ctx.Err()
		}
		return 0, nil, err
	}
	serverReceiveBPS, err := mux.ReadBrutalResponse(conn)
	if err != nil {
		if !stopClose() {
			return 0, nil, ctx.Err()
		}
		return 0, nil, err
	}
	return ComputeClientSendBPS(c.sendBPS, serverReceiveBPS), capture.Get(), nil
}

func (c *Client) Apply(conn net.Conn) {
	if c == nil || !Available {
		return
	}
	sendBPS := c.negotiatedSendBPS.Load()
	if sendBPS == 0 {
		return
	}
	err := c.setOptions(conn, sendBPS, c.groupID)
	if err != nil && !debug.Enabled {
		c.logger.Debug(E.Cause(err, "failed to enable TCP Brutal at client"))
	}
}

func (c *Client) Reset() {
	if c == nil {
		return
	}
	c.access.Lock()
	c.exchanged.Store(false)
	c.negotiatedSendBPS.Store(0)
	c.access.Unlock()
}

type clientDialer struct {
	N.Dialer
	client *Client
}

func (d *clientDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	if N.NetworkName(network) == N.NetworkTCP {
		if capture := captureConnFromContext(ctx); capture != nil {
			capture.Set(conn)
		} else {
			d.client.Apply(conn)
		}
	}
	return conn, nil
}

func (d *clientDialer) Upstream() any {
	return d.Dialer
}
