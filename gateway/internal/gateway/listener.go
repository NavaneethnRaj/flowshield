package gateway

import (
	"net"
	"sync"

	"flowshield/gateway/internal/telemetry"
)

// limitListener caps concurrent client connections. Connections beyond the
// limit are accepted and closed immediately (rather than left in the kernel
// backlog), so clients fail fast and the gateway's file descriptors stay bounded.
type limitListener struct {
	net.Listener
	sem     chan struct{}
	metrics *telemetry.Metrics
}

func newLimitListener(l net.Listener, max int, m *telemetry.Metrics) *limitListener {
	return &limitListener{Listener: l, sem: make(chan struct{}, max), metrics: m}
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		select {
		case l.sem <- struct{}{}:
			l.metrics.ConnActive.Inc()
			return &limitConn{Conn: c, l: l}, nil
		default:
			l.metrics.ConnRejected.Inc()
			_ = c.Close()
		}
	}
}

type limitConn struct {
	net.Conn
	l    *limitListener
	once sync.Once
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() {
		<-c.l.sem
		c.l.metrics.ConnActive.Dec()
	})
	return err
}
