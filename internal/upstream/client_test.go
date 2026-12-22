package upstream

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestHTTPProxyAndExclusions(t *testing.T) {
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !r.URL.IsAbs() {
			t.Error("proxy request lacked an absolute URI")
		}
		io.WriteString(w, "proxy")
	}))
	defer proxy.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "direct")
	}))
	defer origin.Close()
	endpoint, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	client := ClientWithProxy(true, 2, endpoint, []string{"127.0.0.1", "localhost"})
	client.Timeout = 3 * time.Second
	defer client.CloseIdleConnections()
	for _, tc := range []struct{ url, want string }{
		{"http://notlocalhost/a", "proxy"},
		{origin.URL, "direct"},
		{strings.Replace(origin.URL, "127.0.0.1", "localhost", 1), "direct"},
	} {
		if got := readResponse(t, client, tc.url); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.url, got, tc.want)
		}
	}
	blocked := ClientWithProxy(false, 2, endpoint, nil)
	blocked.Timeout = 3 * time.Second
	defer blocked.CloseIdleConnections()
	response, err := blocked.Get(origin.URL)
	if err == nil {
		response.Body.Close()
		t.Fatal("proxied private origin was permitted")
	}
}

func TestSOCKS5Proxy(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(5 * time.Second))
		done <- serveSOCKSTest(conn)
	}()
	client := ClientWithProxy(true, 1, &url.URL{Scheme: "socks5", Host: listener.Addr().String()}, nil)
	client.Timeout = 5 * time.Second
	defer client.CloseIdleConnections()
	if got := readResponse(t, client, "http://apt.example.invalid/archive"); got != "socks" {
		t.Fatalf("got %q", got)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func serveSOCKSTest(conn net.Conn) error {
	greeting := make([]byte, 3)
	if _, err := io.ReadFull(conn, greeting); err != nil {
		return err
	}
	if _, err := conn.Write([]byte{5, 0}); err != nil {
		return err
	}
	header := make([]byte, 5)
	if _, err := io.ReadFull(conn, header); err != nil {
		return err
	}
	if header[3] != 3 {
		return io.ErrUnexpectedEOF
	}
	address := make([]byte, int(header[4])+2)
	if _, err := io.ReadFull(conn, address); err != nil {
		return err
	}
	if string(address[:len(address)-2]) != "apt.example.invalid" {
		return io.ErrUnexpectedEOF
	}
	if _, err := conn.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 80}); err != nil {
		return err
	}
	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return err
	}
	defer request.Body.Close()
	_, err = io.WriteString(conn, "HTTP/1.1 200 OK\r\nContent-Length: 5\r\nConnection: close\r\n\r\nsocks")
	return err
}

func readResponse(t *testing.T, client *http.Client, address string) string {
	t.Helper()
	response, err := client.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
