package mock

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"net/http"
	"testing"
)

// ServeRawHTTPResponse starts a local TCP server that can send status lines that net/http servers
// can't to produce, e.g. "HTTP/1.1 099 X".
func ServeRawHTTPResponse(t *testing.T, statusLine string, headers http.Header, body []byte) string {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			t.Log("failed to accept connection")
			return
		}
		defer func() { _ = conn.Close() }()

		if _, err := http.ReadRequest(bufio.NewReader(conn)); err != nil {
			t.Log("failed to read request")
			return
		}

		var resp bytes.Buffer
		fmt.Fprintf(&resp, "%s\r\n", statusLine)
		_ = headers.Write(&resp)
		fmt.Fprintf(&resp, "Content-Length: %d\r\nConnection: close\r\n\r\n", len(body))
		resp.Write(body)
		_, _ = conn.Write(resp.Bytes())
	}()

	return "http://" + ln.Addr().String()
}
