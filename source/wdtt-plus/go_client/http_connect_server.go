package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const httpConnectMaxHeaderBytes = 16 * 1024

type httpConnectServer struct {
	dialer      socks5Dialer
	access      proxyAccessPolicy
	authEnabled bool
	username    string
	password    string
}

func (server *httpConnectServer) serveClient(ctx context.Context, client net.Conn) error {
	if !server.access.allows(client.RemoteAddr()) {
		return fmt.Errorf("HTTP-клиент вне разрешённой подсети")
	}
	if err := client.SetDeadline(time.Now().Add(socksHandshakeTimeout)); err != nil {
		return err
	}
	limited := &boundedHeaderReader{reader: client, remaining: httpConnectMaxHeaderBytes}
	reader := bufio.NewReaderSize(limited, 4096)
	request, err := http.ReadRequest(reader)
	if err != nil {
		_ = writeHTTPProxyResponse(client, http.StatusBadRequest, "Некорректный запрос")
		return fmt.Errorf("некорректный HTTP-запрос: %w", err)
	}
	defer request.Body.Close()
	if request.Method != http.MethodConnect {
		_ = writeHTTPProxyResponse(client, http.StatusMethodNotAllowed, "Поддерживается только CONNECT")
		return fmt.Errorf("HTTP-метод %s не поддерживается", request.Method)
	}
	if server.authEnabled && !server.validAuthorization(request.Header.Get("Proxy-Authorization")) {
		_, _ = io.WriteString(
			client,
			"HTTP/1.1 407 Proxy Authentication Required\r\n"+
				"Proxy-Authenticate: Basic realm=\"WDTT Plus\"\r\n"+
				"Connection: close\r\nContent-Length: 0\r\n\r\n",
		)
		return fmt.Errorf("неверный логин или пароль HTTP-прокси")
	}
	upstream, err := server.dialTarget(ctx, request.Host)
	if err != nil {
		_ = writeHTTPProxyResponse(client, http.StatusBadGateway, "Узел недоступен")
		return err
	}
	defer upstream.Close()
	stopUpstream := context.AfterFunc(ctx, func() { _ = upstream.Close() })
	defer stopUpstream()
	if err := client.SetDeadline(time.Time{}); err != nil {
		return err
	}
	if _, err := io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return err
	}
	// Drain early payload already buffered by the header parser before reading the raw tunnel.
	clientReader := io.MultiReader(io.LimitReader(reader, int64(reader.Buffered())), client)
	return relayProxyTCP(client, upstream, clientReader, proxyHalfCloseIdle)
}

func (server *httpConnectServer) dialTarget(ctx context.Context, authority string) (net.Conn, error) {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(authority))
	if err != nil || host == "" {
		return nil, fmt.Errorf("CONNECT требует адрес вида host:port")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("некорректный порт CONNECT")
	}
	return (&socks5Server{dialer: server.dialer}).dialTCP(ctx, host, uint16(port))
}

func (server *httpConnectServer) validAuthorization(value string) bool {
	parts := strings.Fields(value)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Basic") {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	username, password, ok := strings.Cut(string(decoded), ":")
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(username), []byte(server.username)) == 1 &&
		subtle.ConstantTimeCompare([]byte(password), []byte(server.password)) == 1
}

func writeHTTPProxyResponse(writer io.Writer, status int, message string) error {
	body := message + "\n"
	_, err := fmt.Fprintf(
		writer,
		"HTTP/1.1 %d %s\r\nConnection: close\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\n\r\n%s",
		status,
		http.StatusText(status),
		len([]byte(body)),
		body,
	)
	return err
}

type boundedHeaderReader struct {
	reader    io.Reader
	remaining int
}

func (reader *boundedHeaderReader) Read(buffer []byte) (int, error) {
	if reader.remaining <= 0 {
		return 0, fmt.Errorf("HTTP-заголовок превышает %d байт", httpConnectMaxHeaderBytes)
	}
	if len(buffer) > reader.remaining {
		buffer = buffer[:reader.remaining]
	}
	read, err := reader.reader.Read(buffer)
	reader.remaining -= read
	return read, err
}
