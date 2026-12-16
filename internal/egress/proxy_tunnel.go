package egress

import (
	"context"
	"io"
	"net"
	"sync"
)

func tunnel(ctx context.Context, client net.Conn, upstream net.Conn) {
	var closeOnce sync.Once
	closeBoth := func() {
		closeOnce.Do(func() {
			_ = client.Close()
			_ = upstream.Close()
		})
	}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			closeBoth()
		case <-done:
		}
	}()
	copyDirection := func(destination net.Conn, source net.Conn) {
		_, _ = io.Copy(destination, source)
		if closeWriter, ok := destination.(interface{ CloseWrite() error }); ok {
			_ = closeWriter.CloseWrite()
		}
	}
	var copies sync.WaitGroup
	copies.Add(2)
	go func() {
		defer copies.Done()
		copyDirection(upstream, client)
	}()
	go func() {
		defer copies.Done()
		copyDirection(client, upstream)
	}()
	copies.Wait()
	close(done)
	closeBoth()
}
