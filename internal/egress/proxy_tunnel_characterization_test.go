package egress

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const tunnelCharacterizationTimeout = 2 * time.Second

var errTunnelCopy = errors.New("tunnel copy failed")

type tunnelCloseCountingConn struct {
	net.Conn
	closes atomic.Int64
}

func (conn *tunnelCloseCountingConn) Close() error {
	conn.closes.Add(1)
	return conn.Conn.Close()
}

type tunnelHalfCloseRecorder struct {
	net.Conn
	closes      atomic.Int64
	closeWrites atomic.Int64
	halfClosed  chan struct{}
}

func newTunnelHalfCloseRecorder(conn net.Conn) *tunnelHalfCloseRecorder {
	return &tunnelHalfCloseRecorder{
		Conn:       conn,
		halfClosed: make(chan struct{}, 1),
	}
}

func (recorder *tunnelHalfCloseRecorder) Close() error {
	recorder.closes.Add(1)
	return recorder.Conn.Close()
}

func (recorder *tunnelHalfCloseRecorder) CloseWrite() error {
	recorder.closeWrites.Add(1)
	select {
	case recorder.halfClosed <- struct{}{}:
	default:
	}
	closeWriter, ok := recorder.Conn.(interface{ CloseWrite() error })
	if !ok {
		return nil
	}
	return closeWriter.CloseWrite()
}

type tunnelErrorConn struct {
	net.Conn
	closes atomic.Int64
}

func (*tunnelErrorConn) Read([]byte) (int, error) {
	return 0, errTunnelCopy
}

func (*tunnelErrorConn) Write([]byte) (int, error) {
	return 0, errTunnelCopy
}

func (conn *tunnelErrorConn) Close() error {
	conn.closes.Add(1)
	return conn.Conn.Close()
}

type tunnelDialFunc func(context.Context, string, string) (net.Conn, error)

func (dialer tunnelDialFunc) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return dialer(ctx, network, address)
}

type tunnelRecordingDialer struct {
	dials atomic.Int64
}

func (dialer *tunnelRecordingDialer) DialContext(context.Context, string, string) (net.Conn, error) {
	dialer.dials.Add(1)
	return nil, errors.New("unexpected dial")
}

func listenLoopback(t *testing.T, description string) net.Listener {
	t.Helper()
	listener, listenErr := (&net.ListenConfig{}).Listen(context.Background(), "tcp4", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatalf("listen %s: %v", description, listenErr)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func loopbackEphemeralTarget(t *testing.T) string {
	t.Helper()
	return listenLoopback(t, "loopback target").Addr().String()
}

func startTunnel(ctx context.Context, t *testing.T, client, upstream net.Conn) <-chan struct{} {
	t.Helper()
	done := make(chan struct{})
	go func() {
		tunnel(ctx, client, upstream)
		close(done)
	}()
	return done
}

func cleanupTunnelPeers(
	t *testing.T,
	cancel context.CancelFunc,
	done <-chan struct{},
	peers ...net.Conn,
) {
	t.Helper()
	t.Cleanup(func() {
		cancel()
		for _, peer := range peers {
			_ = peer.Close()
		}
		select {
		case <-done:
		case <-time.After(tunnelCharacterizationTimeout):
			t.Error("tunnel goroutine did not stop during cleanup")
		}
	})
}

func waitForTunnelEvent(t *testing.T, event <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-event:
	case <-time.After(tunnelCharacterizationTimeout):
		t.Fatalf("timed out waiting for %s", description)
	}
}

func waitForTunnelResult(t *testing.T, result <-chan error, description string) {
	t.Helper()
	select {
	case resultErr := <-result:
		if resultErr != nil {
			t.Fatalf("%s: %v", description, resultErr)
		}
	case <-time.After(tunnelCharacterizationTimeout):
		t.Fatalf("timed out waiting for %s", description)
	}
}

func dialLoopbackPair(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()
	listener := listenLoopback(t, "loopback pair")
	accepted := make(chan *net.TCPConn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, acceptFailure := listener.Accept()
		if acceptFailure != nil {
			acceptErr <- acceptFailure
			return
		}
		tcpConn, ok := conn.(*net.TCPConn)
		if !ok {
			_ = conn.Close()
			acceptErr <- fmt.Errorf("accepted connection type %T, want *net.TCPConn", conn)
			return
		}
		accepted <- tcpConn
	}()
	rawDial, dialErr := (&net.Dialer{}).DialContext(context.Background(), "tcp4", listener.Addr().String())
	if dialErr != nil {
		t.Fatalf("dial loopback pair: %v", dialErr)
	}
	dialConn, ok := rawDial.(*net.TCPConn)
	if !ok {
		_ = rawDial.Close()
		t.Fatalf("dialed connection type %T, want *net.TCPConn", rawDial)
	}
	var peer *net.TCPConn
	select {
	case peer = <-accepted:
	case acceptFailure := <-acceptErr:
		_ = dialConn.Close()
		t.Fatalf("accept loopback pair: %v", acceptFailure)
	case <-time.After(tunnelCharacterizationTimeout):
		_ = dialConn.Close()
		t.Fatal("timed out accepting loopback pair")
	}
	t.Cleanup(func() {
		_ = peer.Close()
		_ = dialConn.Close()
	})
	return dialConn, peer
}

func openConnectTunnel(
	ctx context.Context,
	proxyAddress string,
	target string,
) (net.Conn, *bufio.Reader, error) {
	conn, dialErr := (&net.Dialer{}).DialContext(ctx, "tcp4", proxyAddress)
	if dialErr != nil {
		return nil, nil, fmt.Errorf("dial proxy: %w", dialErr)
	}
	if deadlineErr := conn.SetDeadline(time.Now().Add(10 * time.Second)); deadlineErr != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("set proxy deadline: %w", deadlineErr)
	}
	request := fmt.Sprintf("CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
	if _, writeErr := io.WriteString(conn, request); writeErr != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("write CONNECT: %w", writeErr)
	}
	reader := bufio.NewReader(conn)
	statusLine, statusErr := reader.ReadString('\n')
	if statusErr != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("read CONNECT status: %w", statusErr)
	}
	if strings.TrimSpace(statusLine) != "HTTP/1.1 200 Connection Established" {
		_ = conn.Close()
		trimmed := strings.TrimSpace(statusLine)
		return nil, nil, fmt.Errorf("CONNECT status = %q, want 200 Connection Established", trimmed)
	}
	for {
		line, headerErr := reader.ReadString('\n')
		if headerErr != nil {
			_ = conn.Close()
			return nil, nil, fmt.Errorf("read CONNECT headers: %w", headerErr)
		}
		if line == "\r\n" {
			break
		}
	}
	return conn, reader, nil
}

func startLoopbackEcho(t *testing.T) (string, <-chan error) {
	t.Helper()
	listener := listenLoopback(t, "echo target")
	done := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			done <- acceptErr
			return
		}
		defer func() { _ = conn.Close() }()
		if _, copyErr := io.Copy(conn, conn); copyErr != nil {
			done <- copyErr
			return
		}
		done <- nil
	}()
	return listener.Addr().String(), done
}

func TestTunnelCharacterizationForwardsBothDirections(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	clientPipe, clientPeer := net.Pipe()
	upstreamPipe, upstreamPeer := net.Pipe()
	client := &tunnelCloseCountingConn{Conn: clientPipe}
	upstream := &tunnelCloseCountingConn{Conn: upstreamPipe}
	done := startTunnel(ctx, t, client, upstream)
	cleanupTunnelPeers(t, cancel, done, clientPeer, upstreamPeer)

	clientPayload := []byte("client-to-upstream")
	writeResult := make(chan error, 1)
	go func() {
		_, writeErr := clientPeer.Write(clientPayload)
		writeResult <- writeErr
	}()
	receivedUpstream := make([]byte, len(clientPayload))
	if _, readErr := io.ReadFull(upstreamPeer, receivedUpstream); readErr != nil {
		t.Fatalf("read upstream payload: %v", readErr)
	}
	if writeErr := <-writeResult; writeErr != nil {
		t.Fatalf("write client payload: %v", writeErr)
	}
	if !bytes.Equal(receivedUpstream, clientPayload) {
		t.Fatalf("upstream received %q, want %q", receivedUpstream, clientPayload)
	}

	upstreamPayload := []byte("upstream-to-client")
	go func() {
		_, writeErr := upstreamPeer.Write(upstreamPayload)
		writeResult <- writeErr
	}()
	receivedClient := make([]byte, len(upstreamPayload))
	if _, readErr := io.ReadFull(clientPeer, receivedClient); readErr != nil {
		t.Fatalf("read client payload: %v", readErr)
	}
	if writeErr := <-writeResult; writeErr != nil {
		t.Fatalf("write upstream payload: %v", writeErr)
	}
	if !bytes.Equal(receivedClient, upstreamPayload) {
		t.Fatalf("client received %q, want %q", receivedClient, upstreamPayload)
	}

	_ = clientPeer.Close()
	_ = upstreamPeer.Close()
	waitForTunnelEvent(t, done, "tunnel completion")
	if got := client.closes.Load(); got != 1 {
		t.Fatalf("client Close calls = %d, want 1", got)
	}
	if got := upstream.closes.Load(); got != 1 {
		t.Fatalf("upstream Close calls = %d, want 1", got)
	}
}

func TestTunnelCharacterizationPropagatesHalfClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	clientSide, clientPeer := dialLoopbackPair(t)
	upstreamSide, upstreamPeer := dialLoopbackPair(t)
	client := newTunnelHalfCloseRecorder(clientSide)
	upstream := newTunnelHalfCloseRecorder(upstreamSide)
	done := startTunnel(ctx, t, client, upstream)
	cleanupTunnelPeers(t, cancel, done, clientPeer, upstreamPeer)

	if closeErr := clientPeer.CloseWrite(); closeErr != nil {
		t.Fatalf("half-close client peer: %v", closeErr)
	}
	waitForTunnelEvent(t, upstream.halfClosed, "upstream CloseWrite")
	if got := upstream.closeWrites.Load(); got != 1 {
		t.Fatalf("upstream CloseWrite calls = %d, want 1", got)
	}
	if got := upstream.closes.Load(); got != 0 {
		t.Fatalf("upstream Close calls = %d before reverse direction drained, want 0", got)
	}

	if _, writeErr := upstreamPeer.Write([]byte("reply")); writeErr != nil {
		t.Fatalf("write reply from upstream: %v", writeErr)
	}
	reply := make([]byte, len("reply"))
	if _, readErr := io.ReadFull(clientPeer, reply); readErr != nil {
		t.Fatalf("read reply on client: %v", readErr)
	}
	if string(reply) != "reply" {
		t.Fatalf("client reply = %q, want reply", reply)
	}

	if closeErr := upstreamPeer.CloseWrite(); closeErr != nil {
		t.Fatalf("half-close upstream peer: %v", closeErr)
	}
	waitForTunnelEvent(t, client.halfClosed, "client CloseWrite")
	if got := client.closeWrites.Load(); got != 1 {
		t.Fatalf("client CloseWrite calls = %d, want 1", got)
	}
	waitForTunnelEvent(t, done, "tunnel completion")
	if got := client.closes.Load(); got != 1 {
		t.Fatalf("client Close calls = %d, want 1", got)
	}
	if got := upstream.closes.Load(); got != 1 {
		t.Fatalf("upstream Close calls = %d, want 1", got)
	}
}

func TestTunnelCharacterizationContextCancellationClosesBothOnce(t *testing.T) {
	tests := []struct {
		name        string
		preCanceled bool
	}{
		{name: "active cancellation"},
		{name: "pre-canceled context", preCanceled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			clientPipe, clientPeer := net.Pipe()
			upstreamPipe, upstreamPeer := net.Pipe()
			client := &tunnelCloseCountingConn{Conn: clientPipe}
			upstream := &tunnelCloseCountingConn{Conn: upstreamPipe}
			if tt.preCanceled {
				cancel()
			}
			done := startTunnel(ctx, t, client, upstream)
			cleanupTunnelPeers(t, cancel, done, clientPeer, upstreamPeer)
			if !tt.preCanceled {
				cancel()
			}
			waitForTunnelEvent(t, done, "tunnel cancellation")
			if got := client.closes.Load(); got != 1 {
				t.Fatalf("client Close calls = %d, want 1", got)
			}
			if got := upstream.closes.Load(); got != 1 {
				t.Fatalf("upstream Close calls = %d, want 1", got)
			}
		})
	}
}

func TestTunnelCharacterizationContextDeadlineUnblocksStalledCopy(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	clientPipe, clientPeer := net.Pipe()
	upstreamPipe, upstreamPeer := net.Pipe()
	client := &tunnelCloseCountingConn{Conn: clientPipe}
	upstream := &tunnelCloseCountingConn{Conn: upstreamPipe}
	done := startTunnel(ctx, t, client, upstream)
	cleanupTunnelPeers(t, cancel, done, clientPeer, upstreamPeer)

	writeResult := make(chan error, 1)
	go func() {
		_, writeErr := clientPeer.Write(make([]byte, 64*1024))
		writeResult <- writeErr
	}()
	waitForTunnelEvent(t, done, "tunnel deadline")
	if !errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("context error = %v, want DeadlineExceeded", ctx.Err())
	}
	select {
	case writeErr := <-writeResult:
		if writeErr == nil {
			t.Fatal("stalled write succeeded after tunnel deadline")
		}
	case <-time.After(tunnelCharacterizationTimeout):
		t.Fatal("stalled write did not unblock after tunnel deadline")
	}
	if client.closes.Load() != 1 || upstream.closes.Load() != 1 {
		t.Fatalf("Close calls = %d/%d, want 1/1", client.closes.Load(), upstream.closes.Load())
	}
}

func TestTunnelCharacterizationCopyErrorsCloseBoth(t *testing.T) {
	ctx := t.Context()
	clientPipe, clientPeer := net.Pipe()
	upstreamPipe, upstreamPeer := net.Pipe()
	t.Cleanup(func() {
		_ = clientPeer.Close()
		_ = upstreamPeer.Close()
	})
	client := &tunnelErrorConn{Conn: clientPipe}
	upstream := &tunnelErrorConn{Conn: upstreamPipe}
	done := startTunnel(ctx, t, client, upstream)
	waitForTunnelEvent(t, done, "tunnel copy error completion")
	if got := client.closes.Load(); got != 1 {
		t.Fatalf("client Close calls = %d, want 1", got)
	}
	if got := upstream.closes.Load(); got != 1 {
		t.Fatalf("upstream Close calls = %d, want 1", got)
	}
}

func TestTunnelCharacterizationLeavesNoResidualGoroutines(t *testing.T) {
	runCanceledCharacterizationTunnel(t)
	baseline := runtime.NumGoroutine()
	const iterations = 25
	for range iterations {
		runCanceledCharacterizationTunnel(t)
	}
	deadline := time.Now().Add(tunnelCharacterizationTimeout)
	for {
		current := runtime.NumGoroutine()
		if current <= baseline+2 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("goroutines after %d tunnels = %d, baseline = %d", iterations, current, baseline)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func runCanceledCharacterizationTunnel(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clientPipe, clientPeer := net.Pipe()
	upstreamPipe, upstreamPeer := net.Pipe()
	defer func() {
		_ = clientPeer.Close()
		_ = upstreamPeer.Close()
	}()
	client := &tunnelCloseCountingConn{Conn: clientPipe}
	upstream := &tunnelCloseCountingConn{Conn: upstreamPipe}
	done := startTunnel(ctx, t, client, upstream)
	cancel()
	waitForTunnelEvent(t, done, "tunnel cancellation")
	if client.closes.Load() != 1 || upstream.closes.Load() != 1 {
		t.Fatalf("Close calls = %d/%d, want 1/1", client.closes.Load(), upstream.closes.Load())
	}
}

func TestProxyCONNECTCharacterizationTunnelsBidirectionally(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	listener := listenLoopback(t, "connect target")
	target := listener.Addr().String()
	targetDone := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			targetDone <- acceptErr
			return
		}
		defer func() { _ = conn.Close() }()
		requestPayload := make([]byte, len("client-to-upstream"))
		if _, readErr := io.ReadFull(conn, requestPayload); readErr != nil {
			targetDone <- fmt.Errorf("target read payload: %w", readErr)
			return
		}
		if string(requestPayload) != "client-to-upstream" {
			targetDone <- fmt.Errorf("target payload = %q", requestPayload)
			return
		}
		if _, writeErr := io.WriteString(conn, "upstream-to-client"); writeErr != nil {
			targetDone <- fmt.Errorf("target write response: %w", writeErr)
			return
		}
		extra := make([]byte, 1)
		if _, readErr := conn.Read(extra); !errors.Is(readErr, io.EOF) {
			if readErr == nil {
				targetDone <- errors.New("target read after half-close = nil, want EOF")
				return
			}
			targetDone <- fmt.Errorf("target read after half-close: %w", readErr)
			return
		}
		if closeErr := conn.Close(); closeErr != nil {
			targetDone <- fmt.Errorf("target close: %w", closeErr)
			return
		}
		targetDone <- nil
	}()
	proxyServer := httptest.NewServer(&Proxy{Policy: *TestPolicy()})
	t.Cleanup(proxyServer.Close)
	conn, reader, openErr := openConnectTunnel(ctx, proxyServer.Listener.Addr().String(), target)
	if openErr != nil {
		t.Fatalf("open CONNECT tunnel: %v", openErr)
	}
	t.Cleanup(func() { _ = conn.Close() })
	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		t.Fatalf("proxy connection type %T, want *net.TCPConn", conn)
	}
	if _, writeErr := io.WriteString(conn, "client-to-upstream"); writeErr != nil {
		t.Fatalf("write tunnel payload: %v", writeErr)
	}
	if closeWriteErr := tcpConn.CloseWrite(); closeWriteErr != nil {
		t.Fatalf("half-close tunnel client: %v", closeWriteErr)
	}
	response := make([]byte, len("upstream-to-client"))
	if _, readErr := io.ReadFull(reader, response); readErr != nil {
		t.Fatalf("read tunnel response: %v", readErr)
	}
	if string(response) != "upstream-to-client" {
		t.Fatalf("tunnel response = %q, want upstream-to-client", response)
	}
	waitForTunnelResult(t, targetDone, "target completion")
	if _, eofErr := reader.ReadByte(); !errors.Is(eofErr, io.EOF) {
		t.Fatalf("client read after target close = %v, want EOF", eofErr)
	}
}

func TestProxyCONNECTCharacterizationErrorResponses(t *testing.T) {
	t.Run("invalid authority", func(t *testing.T) {
		request := httptest.NewRequestWithContext(context.Background(), http.MethodConnect, "http://proxy", nil)
		request.Host = ":443"
		request.URL.Host = ""
		recorder := httptest.NewRecorder()
		(&Proxy{Policy: *TestPolicy()}).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), "invalid CONNECT authority") {
			t.Fatalf("body = %q, want invalid CONNECT authority", recorder.Body.String())
		}
	})
	t.Run("blocked destination", func(t *testing.T) {
		target := loopbackEphemeralTarget(t)
		dialer := &tunnelRecordingDialer{}
		request := httptest.NewRequestWithContext(context.Background(), http.MethodConnect, "http://proxy", nil)
		request.Host = target
		request.URL.Host = ""
		recorder := httptest.NewRecorder()
		(&Proxy{Policy: DefaultPolicy(), Dialer: dialer}).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", recorder.Code)
		}
		if !IsBlockedDestinationText(recorder.Body.String()) {
			t.Fatalf("body = %q, want blocked destination", recorder.Body.String())
		}
		if dialer.dials.Load() != 0 {
			t.Fatalf("blocked destination dials = %d, want 0", dialer.dials.Load())
		}
	})
	t.Run("upstream unavailable", func(t *testing.T) {
		target := loopbackEphemeralTarget(t)
		var dials atomic.Int64
		proxy := &Proxy{
			Policy: *TestPolicy(),
			Dialer: tunnelDialFunc(func(context.Context, string, string) (net.Conn, error) {
				dials.Add(1)
				return nil, errors.New("dial refused")
			}),
		}
		request := httptest.NewRequestWithContext(context.Background(), http.MethodConnect, "http://proxy", nil)
		request.Host = target
		request.URL.Host = ""
		recorder := httptest.NewRecorder()
		proxy.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want 502", recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), "upstream unavailable") {
			t.Fatalf("body = %q, want upstream unavailable", recorder.Body.String())
		}
		if dials.Load() != 1 {
			t.Fatalf("dial attempts = %d, want 1", dials.Load())
		}
	})
	t.Run("hijack unavailable closes upstream", func(t *testing.T) {
		target := loopbackEphemeralTarget(t)
		clientPipe, clientPeer := net.Pipe()
		t.Cleanup(func() { _ = clientPeer.Close() })
		upstream := &tunnelCloseCountingConn{Conn: clientPipe}
		proxy := &Proxy{
			Policy: *TestPolicy(),
			Dialer: tunnelDialFunc(func(context.Context, string, string) (net.Conn, error) {
				return upstream, nil
			}),
		}
		request := httptest.NewRequestWithContext(context.Background(), http.MethodConnect, "http://proxy", nil)
		request.Host = target
		request.URL.Host = ""
		recorder := httptest.NewRecorder()
		proxy.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", recorder.Code)
		}
		if !strings.Contains(recorder.Body.String(), "proxy does not support CONNECT") {
			t.Fatalf("body = %q, want proxy does not support CONNECT", recorder.Body.String())
		}
		if got := upstream.closes.Load(); got != 1 {
			t.Fatalf("upstream Close calls = %d, want 1", got)
		}
	})
}

func TestProxyCONNECTCharacterizationConcurrentTunnels(t *testing.T) {
	const tunnelCount = 8
	listener := listenLoopback(t, "concurrent echo target")
	target := listener.Addr().String()
	acceptDone := make(chan error, 1)
	echoErrors := make(chan error, tunnelCount)
	var echoWait sync.WaitGroup
	go func() {
		for range tunnelCount {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				acceptDone <- acceptErr
				return
			}
			echoWait.Go(func() {
				defer func() { _ = conn.Close() }()
				if _, copyErr := io.Copy(conn, conn); copyErr != nil {
					echoErrors <- copyErr
				}
			})
		}
		acceptDone <- nil
	}()
	proxyServer := httptest.NewServer(&Proxy{Policy: *TestPolicy()})
	t.Cleanup(proxyServer.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	clientErrors := make(chan error, tunnelCount)
	var clientsWait sync.WaitGroup
	for index := range tunnelCount {
		clientsWait.Go(func() {
			payload := fmt.Sprintf("tunnel-%02d-payload", index)
			conn, reader, openErr := openConnectTunnel(ctx, proxyServer.Listener.Addr().String(), target)
			if openErr != nil {
				clientErrors <- fmt.Errorf("client %d open: %w", index, openErr)
				return
			}
			defer func() { _ = conn.Close() }()
			if _, writeErr := io.WriteString(conn, payload); writeErr != nil {
				clientErrors <- fmt.Errorf("client %d write: %w", index, writeErr)
				return
			}
			buffer := make([]byte, len(payload))
			if _, readErr := io.ReadFull(reader, buffer); readErr != nil {
				clientErrors <- fmt.Errorf("client %d read: %w", index, readErr)
				return
			}
			if string(buffer) != payload {
				clientErrors <- fmt.Errorf("client %d echo = %q, want %q", index, buffer, payload)
			}
		})
	}
	clientsWait.Wait()
	close(clientErrors)
	for clientErr := range clientErrors {
		t.Error(clientErr)
	}
	waitForTunnelResult(t, acceptDone, "concurrent target accepts")
	echoFinished := make(chan struct{})
	go func() {
		echoWait.Wait()
		close(echoFinished)
	}()
	waitForTunnelEvent(t, echoFinished, "echo targets completion")
	close(echoErrors)
	for echoErr := range echoErrors {
		t.Error(echoErr)
	}
}

func TestProxyCONNECTCharacterizationStreamsLargePayload(t *testing.T) {
	target, echoDone := startLoopbackEcho(t)
	proxyServer := httptest.NewServer(&Proxy{Policy: *TestPolicy()})
	t.Cleanup(proxyServer.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, reader, openErr := openConnectTunnel(ctx, proxyServer.Listener.Addr().String(), target)
	if openErr != nil {
		t.Fatalf("open CONNECT tunnel: %v", openErr)
	}
	t.Cleanup(func() { _ = conn.Close() })
	payload := bytes.Repeat([]byte("0123456789abcdef"), 16*1024)
	writeResult := make(chan error, 1)
	go func() {
		_, writeErr := conn.Write(payload)
		writeResult <- writeErr
	}()
	echoed := make([]byte, len(payload))
	if _, readErr := io.ReadFull(reader, echoed); readErr != nil {
		t.Fatalf("read echoed payload: %v", readErr)
	}
	if writeErr := <-writeResult; writeErr != nil {
		t.Fatalf("write payload: %v", writeErr)
	}
	if !bytes.Equal(echoed, payload) {
		t.Fatal("echoed payload mismatch")
	}
	if closeErr := conn.Close(); closeErr != nil {
		t.Fatalf("close tunnel: %v", closeErr)
	}
	waitForTunnelResult(t, echoDone, "echo target completion")
}
