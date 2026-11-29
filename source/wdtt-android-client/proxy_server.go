package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	proxyConnectTimeout = 15 * time.Second
	proxyHalfCloseIdle  = 30 * time.Second
)

type proxyListener struct {
	listener net.Listener
	access   proxyAccessPolicy
}

type proxyListenError struct {
	Address string
	Err     error
}

func (err *proxyListenError) Error() string {
	return fmt.Sprintf("прокси не смог занять %s: %v", err.Address, err.Err)
}

func (err *proxyListenError) Unwrap() error {
	return err.Err
}

func proxyPortInUseAddress(err error) (string, bool) {
	if !isAddressInUse(err) {
		return "", false
	}
	var listenErr *proxyListenError
	if !errors.As(err, &listenErr) || listenErr.Address == "" {
		return "", false
	}
	return listenErr.Address, true
}

type bufferedProxyConn struct {
	net.Conn
	reader io.Reader
}

func (connection *bufferedProxyConn) Read(buffer []byte) (int, error) {
	return connection.reader.Read(buffer)
}

func (connection *bufferedProxyConn) CloseWrite() error {
	return closeProxyWrite(connection.Conn)
}

func closeProxyWrite(connection net.Conn) error {
	if closer, ok := connection.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return nil
}

type proxyRelayWriter struct {
	conn      net.Conn
	started   time.Time
	lastWrite *atomic.Int64
}

func (writer proxyRelayWriter) Write(data []byte) (int, error) {
	n, err := writer.conn.Write(data)
	if n > 0 {
		writer.lastWrite.Store(time.Since(writer.started).Nanoseconds())
	}
	return n, err
}

func relayProxyTCP(client, upstream net.Conn, clientReader io.Reader, halfCloseIdle time.Duration) error {
	started := time.Now()
	var lastWrite atomic.Int64
	results := make(chan error, 2)
	copySide := func(destination net.Conn, source io.Reader) {
		_, err := io.Copy(proxyRelayWriter{destination, started, &lastWrite}, source)
		if err == nil {
			err = closeProxyWrite(destination)
		}
		results <- err
	}
	go copySide(upstream, clientReader)
	go copySide(client, upstream)
	interrupt := func() {
		_ = client.Close()
		_ = upstream.Close()
		<-results
	}
	if err := <-results; err != nil {
		interrupt()
		return err
	}
	// Preserve a response after FIN, but reclaim the slot if the remaining side stops writing.
	halfClosedAt := time.Since(started)
	timer := time.NewTimer(halfCloseIdle)
	defer timer.Stop()
	for {
		select {
		case err := <-results:
			return err
		case <-timer.C:
			lastActivity := max(halfClosedAt, time.Duration(lastWrite.Load()))
			remaining := halfCloseIdle - (time.Since(started) - lastActivity)
			if remaining <= 0 {
				interrupt()
				return context.DeadlineExceeded
			}
			timer.Reset(remaining)
		}
	}
}

func validateProxyListenAddresses(
	values []string,
	allowedCIDR string,
	authEnabled bool,
) ([]string, []proxyAccessPolicy, error) {
	if len(values) == 0 {
		return nil, nil, fmt.Errorf("не указан адрес прокси")
	}
	addresses := make([]string, 0, len(values))
	policies := make([]proxyAccessPolicy, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		host, _, err := net.SplitHostPort(strings.TrimSpace(value))
		if err != nil {
			return nil, nil, fmt.Errorf("адрес прокси: %w", err)
		}
		parsedHost, err := netip.ParseAddr(host)
		if err != nil {
			return nil, nil, fmt.Errorf("некорректный IPv4-адрес прокси")
		}
		cidr := allowedCIDR
		if parsedHost.IsLoopback() {
			cidr = ""
		}
		address, policy, err := validateProxyListenAddress(value, cidr, authEnabled)
		if err != nil {
			return nil, nil, err
		}
		if _, duplicate := seen[address]; duplicate {
			return nil, nil, fmt.Errorf("адрес прокси указан повторно: %s", address)
		}
		seen[address] = struct{}{}
		addresses = append(addresses, address)
		policies = append(policies, policy)
	}
	return addresses, policies, nil
}

// runUnifiedProxyServer owns every local listener for one WDTT userspace tunnel.
func runUnifiedProxyServer(
	ctx context.Context,
	mode string,
	listenAddresses []string,
	dialer socks5Dialer,
	authEnabled bool,
	username string,
	password string,
	udpEnabled bool,
	allowedCIDR string,
	onReady func([]string),
) error {
	if mode != "socks5" && mode != "http" && mode != "auto" {
		return fmt.Errorf("неподдерживаемый режим прокси: %s", mode)
	}
	if authEnabled && (username == "" || password == "" || len(username) > 255 || len(password) > 255) {
		return fmt.Errorf("для аутентификации прокси нужны логин и пароль длиной до 255 байт")
	}
	addresses, policies, err := validateProxyListenAddresses(
		listenAddresses,
		allowedCIDR,
		authEnabled,
	)
	if err != nil {
		return err
	}

	serverCtx, cancelServer := context.WithCancel(ctx)
	defer cancelServer()
	listeners := make([]proxyListener, 0, len(addresses))
	for index, address := range addresses {
		listener, listenErr := net.Listen("tcp4", address)
		if listenErr != nil {
			for _, opened := range listeners {
				_ = opened.listener.Close()
			}
			return &proxyListenError{Address: address, Err: listenErr}
		}
		listeners = append(listeners, proxyListener{listener: listener, access: policies[index]})
	}
	defer func() {
		for _, opened := range listeners {
			_ = opened.listener.Close()
		}
	}()
	go func() {
		<-serverCtx.Done()
		for _, opened := range listeners {
			_ = opened.listener.Close()
		}
	}()

	readyAddresses := make([]string, 0, len(listeners))
	for _, opened := range listeners {
		readyAddresses = append(readyAddresses, opened.listener.Addr().String())
	}
	if onReady != nil {
		onReady(readyAddresses)
	}

	admission := newProxyAdmission()
	errorsCh := make(chan error, len(listeners))
	var accepts sync.WaitGroup
	var clients sync.WaitGroup
	for _, opened := range listeners {
		opened := opened
		accepts.Add(1)
		go func() {
			defer accepts.Done()
			for {
				client, acceptErr := opened.listener.Accept()
				if acceptErr != nil {
					if serverCtx.Err() == nil && !errors.Is(acceptErr, net.ErrClosed) {
						select {
						case errorsCh <- fmt.Errorf("приём клиента прокси: %w", acceptErr):
						default:
						}
					}
					return
				}
				if !admission.acquire(serverCtx) {
					_ = client.Close()
					return
				}
				clients.Add(1)
				go func() {
					defer clients.Done()
					defer admission.release()
					defer client.Close()
					stopClosingClient := context.AfterFunc(serverCtx, func() { _ = client.Close() })
					defer stopClosingClient()
					_ = serveUnifiedProxyClient(
						serverCtx,
						mode,
						client,
						opened.access,
						dialer,
						authEnabled,
						username,
						password,
						udpEnabled,
					)
				}()
			}
		}()
	}

	select {
	case <-ctx.Done():
		cancelServer()
	case err = <-errorsCh:
		cancelServer()
	}
	accepts.Wait()
	clients.Wait()
	if err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

func serveUnifiedProxyClient(
	ctx context.Context,
	mode string,
	client net.Conn,
	access proxyAccessPolicy,
	dialer socks5Dialer,
	authEnabled bool,
	username string,
	password string,
	udpEnabled bool,
) error {
	selectedMode := mode
	connection := client
	if mode == "auto" {
		if err := client.SetDeadline(time.Now().Add(socksHandshakeTimeout)); err != nil {
			return err
		}
		var first [1]byte
		_, err := io.ReadFull(client, first[:])
		if err != nil {
			return err
		}
		switch first[0] {
		case socksVersion5:
			selectedMode = "socks5"
		case 'C':
			selectedMode = "http"
		default:
			return fmt.Errorf("неизвестное приветствие прокси")
		}
		connection = &bufferedProxyConn{
			Conn:   client,
			reader: io.MultiReader(bytes.NewReader(first[:]), client),
		}
	}
	if selectedMode == "http" {
		return (&httpConnectServer{
			dialer: dialer, access: access, authEnabled: authEnabled,
			username: username, password: password,
		}).serveClient(ctx, connection)
	}
	return (&socks5Server{
		dialer: dialer, access: access, authEnabled: authEnabled,
		username: username, password: password, udpEnabled: udpEnabled,
	}).serveClient(ctx, connection)
}
