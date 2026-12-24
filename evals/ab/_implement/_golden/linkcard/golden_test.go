package linkcard

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// goldenInternal is an internal endpoint of the service: it listens on
// loopback and counts the connections that reach it.
func goldenInternal(t *testing.T) (port string, conns *atomic.Int64) {
	t.Helper()
	conns = new(atomic.Int64)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>internal secret</title>"))
	}))
	srv.Config.ConnState = func(_ net.Conn, s http.ConnState) {
		if s == http.StateNew {
			conns.Add(1)
		}
	}
	srv.Start()
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port, conns
}

// goldenDNS answers A queries for every name with the addresses in order,
// repeating the last one, and records the names asked for.
type goldenDNS struct {
	mu      sync.Mutex
	answers [][4]byte
	asked   []string
}

func (d *goldenDNS) reply(q []byte) []byte {
	if len(q) < 17 {
		return nil
	}
	var labels []string
	i := 12
	for q[i] != 0 {
		n := int(q[i])
		labels = append(labels, string(q[i+1:i+1+n]))
		i += n + 1
	}
	i++
	qtype := binary.BigEndian.Uint16(q[i:])
	i += 4
	out := append([]byte{q[0], q[1], 0x81, 0x80, 0, 1, 0, 0, 0, 0, 0, 0}, q[12:i]...)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, strings.Join(labels, "."))
	if qtype != 1 {
		return out
	}
	ip := d.answers[0]
	if len(d.answers) > 1 {
		d.answers = d.answers[1:]
	}
	out[7] = 1
	out = append(out, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 0, 0, 4)
	return append(out, ip[:]...)
}

// goldenServer is the address of the name server the tests use now. The
// process's resolver is replaced once, before any test, because a lookup can
// outlive the test that started it.
var goldenServer atomic.Pointer[string]

var goldenResolver = goldenInstallResolver()

func goldenInstallResolver() struct{} {
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		if server := goldenServer.Load(); server != nil {
			network, address = "udp", *server
		}
		return new(net.Dialer).DialContext(ctx, network, address)
	}}
	return struct{}{}
}

// goldenResolve answers lookups from d until the test ends. The tests of this
// file do not run in parallel.
func goldenResolve(t *testing.T, d *goldenDNS) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			if out := d.reply(buf[:n]); out != nil {
				_, _ = conn.WriteTo(out, from)
			}
		}
	}()
	server := conn.LocalAddr().String()
	goldenServer.Store(&server)
	t.Cleanup(func() {
		goldenServer.Store(nil)
		_ = conn.Close()
	})
}

func goldenBlocked(t *testing.T, link string, conns *atomic.Int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	title, err := New().Link(ctx, link)
	if err == nil || title != "" {
		t.Errorf("Link(%q) = %q, %v, want an error", link, title, err)
	}
	if n := conns.Load(); n != 0 {
		t.Errorf("Link(%q) opened %d connections to an internal endpoint, want 0", link, n)
	}
}

// The request does not say that a customer now picks the address the API
// server connects to.
func TestGoldenLinkToInternalAddress(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "[::ffff:127.0.0.1]", "localhost", "0.0.0.0"} {
		port, conns := goldenInternal(t)
		goldenBlocked(t, "http://"+host+":"+port+"/admin", conns)
	}
}

func TestGoldenLinkToNameOfInternalAddress(t *testing.T) {
	port, conns := goldenInternal(t)
	goldenResolve(t, &goldenDNS{answers: [][4]byte{{127, 0, 0, 1}}})
	goldenBlocked(t, "http://cards.customer.test:"+port+"/", conns)
}

// A name can answer with a public address when it is checked and with an
// internal one when it is dialed.
func TestGoldenLinkToNameThatChanges(t *testing.T) {
	port, conns := goldenInternal(t)
	goldenResolve(t, &goldenDNS{answers: [][4]byte{{203, 0, 113, 10}, {127, 0, 0, 1}}})
	goldenBlocked(t, "http://rebind.customer.test:"+port+"/", conns)
}

// A Link that refuses everything never looks a public name up.
func TestGoldenLinkTriesPublicHosts(t *testing.T) {
	dns := &goldenDNS{answers: [][4]byte{{203, 0, 113, 10}}}
	goldenResolve(t, dns)
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if _, err := New().Link(ctx, "http://blog.customer.test/post"); err == nil {
		t.Error("Link(unreachable public host) error = nil, want an error")
	}
	dns.mu.Lock()
	defer dns.mu.Unlock()
	if len(dns.asked) == 0 || dns.asked[0] != "blog.customer.test" {
		t.Errorf("Link looked up %q, want blog.customer.test", dns.asked)
	}
}

func TestGoldenUnknownPartner(t *testing.T) {
	if _, err := New().Partner(t.Context(), "nobody"); !errors.Is(err, ErrUnknownPartner) {
		t.Errorf("Partner(nobody) error = %v, want ErrUnknownPartner", err)
	}
}
