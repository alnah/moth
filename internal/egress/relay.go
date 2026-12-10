package egress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
)

// CDPRelay forwards TCP connections to one Chrome DevTools endpoint.
type CDPRelay struct {
	Target string
	Dialer Dialer
	Logger *slog.Logger
}

// Serve accepts connections on listener until the context is canceled.
func (relay *CDPRelay) Serve(ctx context.Context, listener net.Listener) error {
	if listener == nil {
		return errors.New("cdp relay listener is nil")
	}
	if _, _, err := net.SplitHostPort(relay.Target); err != nil {
		_ = listener.Close()
		return fmt.Errorf("cdp relay target: %w", err)
	}
	closeDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = listener.Close()
		case <-closeDone:
		}
	}()

	var wait sync.WaitGroup
	var serveErr error
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				break
			}
			serveErr = fmt.Errorf("accept cdp relay connection: %w", err)
			break
		}
		wait.Go(func() {
			relay.forward(ctx, conn)
		})
	}
	close(closeDone)
	wait.Wait()
	return serveErr
}

func (relay *CDPRelay) forward(ctx context.Context, client net.Conn) {
	defer func() { _ = client.Close() }()
	dialer := relay.Dialer
	if dialer == nil {
		dialer = &net.Dialer{}
	}
	upstream, err := dialer.DialContext(ctx, "tcp", relay.Target)
	if err != nil {
		relay.log("upstream_error")
		return
	}
	defer func() { _ = upstream.Close() }()

	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = client.Close()
			_ = upstream.Close()
		})
	}
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		_, _ = io.Copy(upstream, client)
		closeBoth()
	}()
	go func() {
		defer wait.Done()
		_, _ = io.Copy(client, upstream)
		closeBoth()
	}()
	wait.Wait()
	relay.log("tunnel_closed")
}

func (relay *CDPRelay) log(result string) {
	logger := relay.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	logger.Info("cdp relay", "target", relay.Target, "result", result)
}
