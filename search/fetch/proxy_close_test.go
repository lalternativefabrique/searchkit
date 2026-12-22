package fetch

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAProxiedFetchLeavesNoConnectionOpen(t *testing.T) {
	closed := make(chan struct{}, 1)
	proxy := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	proxy.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateClosed {
			select {
			case closed <- struct{}{}:
			default:
			}
		}
	}
	proxy.Start()
	defer proxy.Close()
	if err := UseProxy(proxy.URL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = UseProxy("") })

	resp, err := httpClient(time.Second, true).Get("http://example.com/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("the connection to the proxy is still open")
	}
}
