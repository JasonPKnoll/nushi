package remote

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/flynn/noise"
	"github.com/gorilla/websocket"

	"github.com/afrase/nushi/internal/model"
	"github.com/afrase/nushi/internal/store"
	"github.com/afrase/nushi/internal/testcheck"
	"github.com/afrase/nushi/noiseconn"
	"github.com/afrase/nushi/relay"
)

// echo stands in for the API: what a device sends comes back.
func echo(c net.Conn) {
	go func() {
		_, _ = io.Copy(c, c) // until the device goes
		_ = c.Close()
	}()
}

// startRelay is a relay with its own waits: a phone that dials while the
// daemon is between two waits (it listens again after each phone) is held
// until the daemon is back, as at a real relay.
func startRelay(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(relay.New(relay.Defaults))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// startRemote is remote access on, at relayURL, with the store in dir,
// and its waits as tune leaves them.
func startRemote(t *testing.T, dir, relayURL string, tune ...func(*timing)) *Service {
	t.Helper()
	tm := defaultTiming()
	for _, f := range tune {
		f(&tm)
	}
	s, err := newService(store.New(dir), &relay.Dialer{}, echo, func() func() { return func() {} }, func(model.Event) {}, tm)
	if err != nil {
		t.Fatal(err)
	}
	// A device's channel ends after the Service closes (the API closes it):
	// wait for that (this runs after Close, registered below), so no
	// goroutine of this test outlives it.
	t.Cleanup(func() {
		testcheck.Wait(t, "no device to show connected", func() bool {
			return !slices.ContainsFunc(s.Get().Devices, func(d model.Device) bool { return d.Connected })
		})
	})
	t.Cleanup(s.Close)
	if err := s.Set(true, relayURL); err != nil {
		t.Fatal(err)
	}
	testcheck.Wait(t, "the relay to connect", func() bool { return s.Get().State == "connected" })
	return s
}

// offer is what a phone reads from the QR code.
type offer struct {
	relay, id string
	key, psk  []byte
}

func parseQR(t *testing.T, qr string) offer {
	t.Helper()
	u, err := url.Parse(qr)
	if err != nil || u.Scheme != "nushi" || u.Host != "pair" {
		t.Fatalf("QR %q", qr)
	}
	q := u.Query()
	key, _ := base64.RawURLEncoding.DecodeString(q.Get("k"))
	psk, _ := base64.RawURLEncoding.DecodeString(q.Get("s"))
	return offer{q.Get("r"), q.Get("i"), key, psk}
}

func newKey(t *testing.T) noise.DHKey {
	t.Helper()
	k, err := noiseconn.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// phonePair is a phone pairing from o with key: the handshake, then its
// name; it returns the channel and the code it shows.
func phonePair(t *testing.T, o offer, key noise.DHKey, psk []byte) (*noiseconn.Conn, string, error) {
	t.Helper()
	var dl relay.Dialer
	c, err := dl.Dial(context.Background(), o.relay, o.id)
	if err != nil {
		return nil, "", err
	}
	conn, err := noiseconn.Initiate(c, noiseconn.Config{Static: key, Prologue: prologue(o.id), PSK: psk}, o.key)
	if err != nil {
		return nil, "", err
	}
	if _, err := conn.Write([]byte(`{"name":"Test\u0007 phone","kind":"web"}`)); err != nil {
		return nil, "", err
	}
	return conn, codeOf(conn.Hash()), nil
}

// reply is the daemon's answer to a pairing phone.
func reply(t *testing.T, conn *noiseconn.Conn) map[string]string {
	t.Helper()
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]string
	if err := json.Unmarshal(buf[:n], &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func phoneConnect(relayURL, daemonID string, daemonKey []byte, key noise.DHKey) (*noiseconn.Conn, error) {
	var dl relay.Dialer
	c, err := dl.Dial(context.Background(), relayURL, daemonID)
	if err != nil {
		return nil, err
	}
	return noiseconn.Initiate(c, noiseconn.Config{Static: key, Prologue: prologue(daemonID)}, daemonKey)
}

// unanswered says whether a phone with key that dials id, with psk when
// it's a pairing's, gets no handshake from a daemon. It hangs up after a
// moment rather than wait out the relay's DialWait where nothing listens:
// a daemon that waits there answers at once, and one too slow to only
// passes this, never fails it.
func unanswered(relayURL, id string, daemonKey []byte, key noise.DHKey, psk []byte) bool {
	var dl relay.Dialer
	c, err := dl.Dial(context.Background(), relayURL, id)
	if err != nil {
		return true
	}
	defer func() { _ = c.Close() }()
	hangUp := time.AfterFunc(300*time.Millisecond, func() { _ = c.Close() })
	defer hangUp.Stop()
	_, err = noiseconn.Initiate(c, noiseconn.Config{Static: key, Prologue: prologue(id), PSK: psk}, daemonKey)
	return err != nil
}

func talks(conn *noiseconn.Conn) bool {
	if _, err := conn.Write([]byte("ping")); err != nil {
		return false
	}
	buf := make([]byte, 4)
	_, err := io.ReadFull(conn, buf)
	return err == nil && string(buf) == "ping"
}

// pairOne pairs a phone with key, allowed in the Mac's own dialog, and
// returns the daemon's id it was told.
func pairOne(t *testing.T, s *Service, key noise.DHKey) (offer, string) {
	t.Helper()
	return pairWith(t, s, key, true)
}

// pairWith pairs a phone with key, allowed in the Mac's own dialog when
// here, else by something else holding the token.
func pairWith(t *testing.T, s *Service, key noise.DHKey, here bool) (offer, string) {
	t.Helper()
	qr, err := s.StartPairing()
	if err != nil {
		t.Fatal(err)
	}
	if link, err := PairingLink(qr); err != nil || !strings.HasSuffix(link, "/#pair?"+strings.TrimPrefix(qr, "nushi://pair?")) {
		t.Errorf("the link %q, %v, of %q", link, err, qr)
	}
	o := parseQR(t, qr)
	conn, code, err := phonePair(t, o, key, o.psk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	testcheck.Wait(t, "the pairing to show its code", func() bool { p := s.Get().Pairing; return p != nil && p.Code == code })
	if p := s.Get().Pairing; p.Name != "Test phone" {
		t.Fatalf("the Mac shows %q", p.Name)
	}
	if err := s.ConfirmPairing(code, true, here); err != nil {
		t.Fatal(err)
	}
	m := reply(t, conn)
	if m["daemon"] == "" {
		t.Fatalf("pairing answered %v", m)
	}
	if !talks(conn) {
		t.Fatal("the paired channel doesn't carry the API")
	}
	return o, m["daemon"]
}

func TestPairThenConnect(t *testing.T) {
	var log bytes.Buffer
	var logMu sync.Mutex
	defer slog.SetDefault(slog.Default())
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(p []byte) (int, error) {
		logMu.Lock()
		defer logMu.Unlock()
		return log.Write(p)
	}), nil)))
	url := startRelay(t)
	dir := t.TempDir()
	s := startRemote(t, dir, url)
	phone := newKey(t)
	o, id := pairOne(t, s, phone)
	logMu.Lock()
	logged := log.String()
	logMu.Unlock()
	// The pairing is in the log, its secret and the phone's name aren't
	// (ADR 0038).
	if !strings.Contains(logged, `msg="device paired"`) || strings.Contains(logged, base64.RawURLEncoding.EncodeToString(o.psk)) ||
		strings.Contains(logged, "Test phone") {
		t.Errorf("log:\n%s", logged)
	}
	// The pairing ends as pair returns, a moment after the phone heard
	// it was paired.
	testcheck.Wait(t, "the pairing to end", func() bool { return s.Get().Pairing == nil })
	r := s.Get()
	if len(r.Devices) != 1 || r.Devices[0].Name != "Test phone" || r.Pairing != nil {
		t.Fatalf("after pairing: %+v", r)
	}

	conn, err := phoneConnect(url, id, o.key, phone)
	if err != nil || !talks(conn) {
		t.Fatal("a paired phone couldn't connect", err)
	}
	testcheck.Wait(t, "the device to show connected", func() bool { return s.Get().Devices[0].Connected })
	_ = conn.Close()

	// The same QR code is used up.
	if !unanswered(o.relay, o.id, o.key, newKey(t), o.psk) {
		t.Fatal("a used QR code paired again")
	}

	for _, f := range []string{"remote.json", "remote-key.json", "devices.json"} {
		if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || (testcheck.ModeBits && fi.Mode().Perm() != 0o600) {
			t.Fatalf("%s: %v %v", f, fi.Mode(), err)
		}
	}

	// After a daemon restart the device is still paired, the key the same.
	s.Close()
	s2 := startRemote(t, dir, url)
	if conn, err := phoneConnect(url, id, o.key, phone); err != nil || !talks(conn) {
		t.Fatal("no connection after a restart", err)
	}
	if len(s2.Get().Devices) != 1 {
		t.Fatal("the device was lost")
	}
}

func TestWrongSecretThenRightOne(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	qr, err := s.StartPairing()
	if err != nil {
		t.Fatal(err)
	}
	o := parseQR(t, qr)
	if c, _, err := phonePair(t, o, newKey(t), make([]byte, 32)); err == nil {
		_ = c.Close()
		t.Fatal("a wrong secret got through")
	}
	if p := s.Get().Pairing; p == nil || p.Code != "" {
		t.Fatalf("pairing after a wrong secret: %+v", p)
	}
	testcheck.Wait(t, "the relay to connect", func() bool { return s.Get().State == "connected" })
	conn, code, err := phonePair(t, o, newKey(t), o.psk)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	testcheck.Wait(t, "the pairing to show its code", func() bool { p := s.Get().Pairing; return p != nil && p.Code == code })
}

func TestDeny(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	qr, _ := s.StartPairing()
	o := parseQR(t, qr)
	conn, code, err := phonePair(t, o, newKey(t), o.psk)
	if err != nil {
		t.Fatal(err)
	}
	testcheck.Wait(t, "the pairing to show its code", func() bool { p := s.Get().Pairing; return p != nil && p.Code == code })
	if s.ConfirmPairing("000 000", true, true) == nil && code != "000 000" {
		t.Fatal("confirmed another code")
	}
	if err := s.ConfirmPairing(code, false, true); err != nil {
		t.Fatal(err)
	}
	if m := reply(t, conn); m["error"] == "" {
		t.Fatalf("denied, answered %v", m)
	}
	if len(s.Get().Devices) != 0 {
		t.Fatal("a denied phone was paired")
	}
}

func TestPairingExpires(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url, func(tm *timing) { tm.pairing = 300 * time.Millisecond })
	qr, _ := s.StartPairing()
	testcheck.Wait(t, "the expired pairing to end", func() bool { return s.Get().Pairing == nil })
	o := parseQR(t, qr)
	if !unanswered(o.relay, o.id, o.key, newKey(t), o.psk) {
		t.Fatal("an expired QR code paired")
	}
}

func TestUnknownAndRevoked(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	phone := newKey(t)
	o, id := pairOne(t, s, phone)

	if c, err := phoneConnect(url, id, o.key, newKey(t)); err == nil {
		_ = c.Close()
		t.Fatal("an unpaired key got an answer")
	}

	testcheck.Wait(t, "the relay to connect", func() bool { return s.Get().State == "connected" })
	conn, err := phoneConnect(url, id, o.key, phone)
	if err != nil || !talks(conn) {
		t.Fatal(err)
	}
	if err := s.Revoke(s.Get().Devices[0].ID); err != nil {
		t.Fatal(err)
	}
	if talks(conn) {
		t.Fatal("a revoked device's connection stayed")
	}
	testcheck.Wait(t, "the relay to connect", func() bool { return s.Get().State == "connected" })
	if !unanswered(url, id, o.key, phone, nil) {
		t.Fatal("a revoked device got an answer")
	}
}

// A relay in the middle, with keys of its own, gets nowhere: the phone has
// the daemon's key pinned, and the daemon answers only paired keys and the
// pairing's secret.
func TestRelayInTheMiddle(t *testing.T) {
	realURL := startRelay(t)
	s := startRemote(t, t.TempDir(), realURL)
	phone := newKey(t)
	o, id := pairOne(t, s, phone)
	qr, _ := s.StartPairing()
	pairingOffer := parseQR(t, qr)

	mitm := newKey(t)
	results := make(chan error, 4)
	var up websocket.Upgrader
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		phoneSide := &wsTransport{ws}
		// Toward the phone: answer as the daemon, with the relay's key.
		_, err = noiseconn.Respond(phoneSide, noiseconn.Config{Static: mitm, Prologue: prologue(target)}, func([]byte) error { return nil })
		results <- err
		// Toward the daemon: dial it with the relay's key, and a guessed
		// secret on the pairing id.
		var dl relay.Dialer
		c, err := dl.Dial(r.Context(), realURL, target)
		if err != nil {
			results <- err
			return
		}
		var psk []byte
		if target == pairingOffer.id {
			psk = make([]byte, 32)
		}
		_, err = noiseconn.Initiate(c, noiseconn.Config{Static: mitm, Prologue: prologue(target), PSK: psk}, o.key)
		results <- err
	}))
	defer srv.Close()
	mitmURL := "ws" + strings.TrimPrefix(srv.URL, "http")

	if c, err := phoneConnect(mitmURL, id, o.key, phone); err == nil {
		_ = c.Close()
		t.Fatal("the phone took the relay's key for the daemon's")
	}
	pairingOffer.relay = mitmURL
	if c, _, err := phonePair(t, pairingOffer, newKey(t), pairingOffer.psk); err == nil {
		_ = c.Close()
		t.Fatal("the pairing phone took the relay's key")
	}
	for range 4 {
		if err := <-results; err == nil {
			t.Fatal("the relay completed a handshake")
		}
	}
	if r := s.Get(); len(r.Devices) != 1 || r.Pairing == nil || r.Pairing.Code != "" {
		t.Fatalf("the daemon took something from the relay: %+v", r)
	}
}

type wsTransport struct{ ws *websocket.Conn }

func (w *wsTransport) ReadMessage() ([]byte, error) { _, m, err := w.ws.ReadMessage(); return m, err }
func (w *wsTransport) WriteMessage(m []byte) error {
	return w.ws.WriteMessage(websocket.BinaryMessage, m)
}
func (w *wsTransport) Close() error { return w.ws.Close() }

func TestOffClosesEverything(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	phone := newKey(t)
	o, id := pairOne(t, s, phone)
	conn, err := phoneConnect(url, id, o.key, phone)
	if err != nil || !talks(conn) {
		t.Fatal(err)
	}
	if err := s.Set(false, url); err != nil {
		t.Fatal(err)
	}
	if talks(conn) {
		t.Fatal("a connection outlived remote access")
	}
	if r := s.Get(); r.State != "off" {
		t.Fatalf("state %q", r.State)
	}
	if !unanswered(url, id, o.key, phone, nil) {
		t.Fatal("connected while off")
	}
}

// When the relay ends the daemon's wait (its limit, a restart), the
// daemon waits again, and a phone still gets through.
func TestWaitsAgain(t *testing.T) {
	lim := relay.Defaults
	lim.MaxWait = 200 * time.Millisecond
	srv := httptest.NewUnstartedServer(relay.New(lim))
	tl := &tracked{Listener: srv.Listener}
	srv.Listener = tl
	srv.Start()
	defer srv.Close()
	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	// Waits this short back off, as flapping ones.
	s := startRemote(t, t.TempDir(), url, func(tm *timing) { tm.maxBackoff = 300 * time.Millisecond })
	phone := newKey(t)
	o, id := pairOne(t, s, phone)
	// Several waits ended: the daemon came back for two more.
	after := tl.accepted()
	testcheck.Wait(t, "the daemon to come back for two more waits", func() bool { return tl.accepted() >= after+2 })
	conn, err := phoneConnect(url, id, o.key, phone)
	if err != nil || !talks(conn) {
		t.Fatal("no connection after the relay ended waits", err)
	}
}

// A relay that restarts (the Pi's, to deploy) drops the daemon's wait:
// the Mac says it's reconnecting, and the daemon waits there again once
// the relay is back, however long it was gone, so a phone gets through.
// The listener stays open while the relay is "down", so no other process
// can take its port meanwhile; it ends each connection as it comes.
func TestRelayRestart(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tl := &tracked{Listener: ln}
	hs := &http.Server{Handler: relay.New(relay.Defaults), ReadHeaderTimeout: time.Second}
	go func() { _ = hs.Serve(tl) }()
	t.Cleanup(func() { _ = hs.Close(); tl.kill() })
	url := "ws://" + ln.Addr().String()
	s := startRemote(t, t.TempDir(), url, func(tm *timing) { tm.maxBackoff = 200 * time.Millisecond })
	phone := newKey(t)
	o, id := pairOne(t, s, phone)

	tl.kill() // as the process going: every connection ends, and new ones too
	testcheck.Wait(t, "the daemon to say it's reconnecting", func() bool { st := s.Get().State; return st == "reconnecting" || st == "error" })
	testcheck.Wait(t, "a try to fail", func() bool { return s.Get().State == "error" }) // a try failed
	refused := tl.refused()
	testcheck.Wait(t, "three more refused tries", func() bool { return tl.refused() >= refused+3 }) // several, backing off
	tl.revive()
	testcheck.Wait(t, "the relay to connect again", func() bool { return s.Get().State == "connected" })
	conn, err := phoneConnect(url, id, o.key, phone)
	if err != nil || !talks(conn) {
		t.Fatal("no connection after the relay came back", err)
	}
}

// tracked is a listener that counts what it accepts, and can end every
// connection it took, hijacked (WebSockets) or not, as a relay's process
// going would; until revived it then ends each new one at once, its port
// still held.
type tracked struct {
	net.Listener
	mu       sync.Mutex
	conns    []net.Conn
	down     bool
	accepts  int
	refusals int
}

func (l *tracked) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		if l.down {
			l.refusals++
			l.mu.Unlock()
			_ = c.Close()
			continue
		}
		l.accepts++
		l.conns = append(l.conns, c)
		l.mu.Unlock()
		return c, nil
	}
}

// kill ends every connection, and those to come until revive.
func (l *tracked) kill() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.down = true
	for _, c := range l.conns {
		_ = c.Close()
	}
	l.conns = nil
}

func (l *tracked) revive() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.down = false
}

func (l *tracked) accepted() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.accepts
}

func (l *tracked) refused() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.refusals
}

// The first handshake with the secret uses the pairing up, even with no
// name after it: someone with the QR code who sits on the path gets one
// code, not one per try until it matches the real phone's.
func TestOneHandshakePerPairing(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	qr, _ := s.StartPairing()
	o := parseQR(t, qr)
	var dl relay.Dialer
	c, err := dl.Dial(context.Background(), o.relay, o.id)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := noiseconn.Initiate(c, noiseconn.Config{Static: newKey(t), Prologue: prologue(o.id), PSK: o.psk}, o.key)
	if err != nil {
		t.Fatal(err)
	}
	if err := conn.Close(); err != nil { // no name
		t.Fatal(err)
	}
	testcheck.Wait(t, "the pairing to end", func() bool { return s.Get().Pairing == nil })
	if !unanswered(o.relay, o.id, o.key, newKey(t), o.psk) {
		t.Fatal("a second handshake on one pairing")
	}
}

// Revoking a device moves the daemon to a new id and a new Noise key,
// neither of which the revoked one knows (it may have read the old ones
// while paired); the others reach the old id, with the old key, until
// they've come to the new one, and the daemon then stops waiting there.
func TestRevokeMovesTheID(t *testing.T) {
	url := startRelay(t)
	dir := t.TempDir()
	s := startRemote(t, dir, url)
	a, b := newKey(t), newKey(t)
	o, old := pairOne(t, s, a)
	pairOne(t, s, b)
	var aID string
	for _, d := range s.Get().Devices {
		if bytes.Equal(d.Key, a.Public) {
			aID = d.ID
		}
	}
	if err := s.Revoke(aID); err != nil {
		t.Fatal(err)
	}
	moved, key := s.Get().Rendezvous, s.Get().Key
	if moved == old || moved == "" {
		t.Fatalf("the id stayed %q", moved)
	}
	if bytes.Equal(key, o.key) || len(key) != 32 {
		t.Fatal("the daemon's Noise key stayed")
	}

	// After a restart too, b still reaches the old id with the old key,
	// and learns the new id and key.
	s.Close()
	s = startRemote(t, dir, url)
	testcheck.Wait(t, "b to reach the old id after the restart", func() bool {
		c, err := phoneConnect(url, old, o.key, b)
		return err == nil && talks(c) && c.Close() == nil
	})
	if c, err := phoneConnect(url, old, o.key, a); err == nil {
		_ = c.Close()
		t.Fatal("the revoked device got an answer")
	}
	if got := s.Get(); got.Rendezvous != moved || !bytes.Equal(got.Key, key) {
		t.Fatalf("after a restart the id is %q", got.Rendezvous)
	}
	if c, err := phoneConnect(url, moved, o.key, b); err == nil {
		_ = c.Close()
		t.Fatal("the new id answered with the old key")
	}
	conn, err := phoneConnect(url, moved, key, b)
	if err != nil || !talks(conn) {
		t.Fatal("no connection at the new id", err)
	}
	_ = conn.Close()
	// b has moved: nothing waits at the old id any more.
	testcheck.Wait(t, "the old id to stop answering", func() bool { return unanswered(url, old, o.key, b, nil) })
	// A pairing after it gives the new key.
	qr, err := s.StartPairing()
	if err != nil || !bytes.Equal(parseQR(t, qr).key, key) {
		t.Fatal("a new pairing doesn't give the new key", err)
	}
}

// Ids given up before the daemon's key moved with them (remote-key.json
// from before) keep answering with the key they had.
func TestOldMovingKeepsItsKey(t *testing.T) {
	url := startRelay(t)
	dir := t.TempDir()
	st := store.New(dir)
	k := newKey(t)
	oldListen, listen := newListenKey(), newListenKey()
	b := newKey(t)
	testcheck.NoErr(t, st.SaveRemoteKey(model.RemoteKey{Private: k.Private, Public: k.Public, Listen: listen,
		Moving: []model.Moving{{Listen: oldListen, Devices: []string{"b"}, Since: time.Now()}}}))
	testcheck.NoErr(t, st.SaveDevices([]model.Device{{ID: "b", Name: "b", Key: b.Public, Paired: time.Now()}}))
	s := startRemote(t, dir, url)
	testcheck.Wait(t, "b to reach the oldest id with its key", func() bool {
		c, err := phoneConnect(url, listenID(oldListen), k.Public, b)
		return err == nil && talks(c) && c.Close() == nil
	})
	// Revoking another device moves the key; the oldest id keeps its own.
	s.mu.Lock()
	_, err := s.add("c", newKey(t).Public, false)
	s.mu.Unlock()
	testcheck.NoErr(t, err)
	var cID string
	for _, d := range s.Get().Devices {
		if d.Name == "c" {
			cID = d.ID
		}
	}
	testcheck.NoErr(t, s.Revoke(cID))
	testcheck.Wait(t, "b to reach the oldest id after the key moved", func() bool {
		c, err := phoneConnect(url, listenID(oldListen), k.Public, b)
		return err == nil && talks(c) && c.Close() == nil
	})
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Revokes in a row while a device stays away: the id it knows is waited
// at once, never again under each newer id it never heard of, and the
// waits stay few enough to leave the daemon's own id a slot at the relay.
// (A device connected meanwhile hears of each, so it's away from here.)
func TestRevokesInARowWaitOnlyWhereDevicesAre(t *testing.T) {
	url := startRelay(t)
	s := startRemote(t, t.TempDir(), url)
	away := newKey(t)
	o, first := pairOne(t, s, away)
	dropConns(t, s)
	for i := range maxMoving + 4 {
		s.mu.Lock()
		_, err := s.add(fmt.Sprintf("p%d", i), newKey(t).Public, false)
		s.mu.Unlock()
		testcheck.NoErr(t, err)
		var id string
		for _, d := range s.Get().Devices {
			if d.Name == fmt.Sprintf("p%d", i) {
				id = d.ID
			}
		}
		testcheck.NoErr(t, s.Revoke(id))
	}
	s.mu.Lock()
	n := len(s.moving)
	var lists int
	for _, m := range s.moving {
		lists += len(m.Devices)
	}
	s.mu.Unlock()
	if n != 1 || lists != 1 {
		t.Fatalf("%d ids waited at, %d device entries; want the first id alone", n, lists)
	}
	testcheck.Wait(t, "away to reach the first id", func() bool {
		c, err := phoneConnect(url, first, o.key, away)
		return err == nil && talks(c) && c.Close() == nil
	})
}
