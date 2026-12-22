package deploy

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

// testSSHServer accepts any login unless told to refuse, and executes nothing. Its host keys can be
// replaced between connections.
type testSSHServer struct {
	port   int
	keys   atomic.Pointer[[]ssh.Signer]
	logins atomic.Int32
	refuse atomic.Bool
}

func startTestSSHServer(t *testing.T, keys ...ssh.Signer) *testSSHServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &testSSHServer{port: ln.Addr().(*net.TCPAddr).Port}
	s.keys.Store(&keys)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *testSSHServer) serve(conn net.Conn) {
	defer conn.Close()
	config := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) {
		s.logins.Add(1)
		if s.refuse.Load() {
			return nil, errors.New("login refused")
		}
		return nil, nil
	}}
	for _, key := range *s.keys.Load() {
		config.AddHostKey(key)
	}
	_, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for ch := range chans {
		ch.Reject(ssh.Prohibited, "test server") //nolint:errcheck
	}
}

func newSigner(t *testing.T, kind string) ssh.Signer {
	t.Helper()
	var key any
	var err error
	switch kind {
	case "ed25519":
		_, key, err = ed25519.GenerateKey(rand.Reader)
	case "ecdsa":
		key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case "rsa":
		key, err = rsa.GenerateKey(rand.Reader, 2048)
	}
	if err != nil {
		t.Fatalf("generate %s: %v", kind, err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	return signer
}

func hostKeyStore(t *testing.T, port int) *TargetStore {
	t.Helper()
	dir := t.TempDir()
	key := filepath.Join(dir, "id_ed25519")
	writeFixture(t, key, testEd25519Key)
	store := &TargetStore{path: filepath.Join(dir, targetsFile)}
	if err := store.Save(Target{Name: "deck", Host: "127.0.0.1", Port: port, User: "u", KeyPath: key, SavePath: "/save"}); err != nil {
		t.Fatalf("save target: %v", err)
	}
	return store
}

func rememberedKey(t *testing.T, store *TargetStore) string {
	t.Helper()
	reread := &TargetStore{path: store.path}
	if err := reread.load(); err != nil {
		t.Fatalf("reload targets: %v", err)
	}
	target, _ := reread.Get("deck")
	return target.HostKey
}

func TestHostKeyRememberedThenChangeRefusedUntilTrusted(t *testing.T) {
	first, second := newSigner(t, "ed25519"), newSigner(t, "ed25519")
	server := startTestSSHServer(t, first)
	store := hostKeyStore(t, server.port)
	manager := NewSSHManager(store)

	for range 2 { // the second connection meets the remembered key
		if _, err := manager.TestConnection("deck"); err != nil {
			t.Fatalf("connect: %v", err)
		}
	}
	if got := rememberedKey(t, store); got != formatHostKey(first.PublicKey()) {
		t.Fatalf("remembered %q, want the first key", got)
	}

	server.keys.Store(&[]ssh.Signer{second})
	logins := server.logins.Load()
	save := filepath.Join(t.TempDir(), "ER0000.sl2")
	writeFixture(t, save, "private")
	err := manager.UploadSave("deck", save)
	if err == nil {
		t.Fatal("upload to a server with another key succeeded")
	}
	for _, want := range []string{"[host-key-changed]", ssh.FingerprintSHA256(first.PublicKey()),
		ssh.FingerprintSHA256(second.PublicKey()), "key " + formatHostKey(second.PublicKey()) + ")"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if server.logins.Load() != logins {
		t.Error("the app tried to log in to a server with another key")
	}
	if got := rememberedKey(t, store); got != formatHostKey(first.PublicKey()) {
		t.Error("a refused key replaced the remembered one")
	}

	target, _ := store.Get("deck")
	target.HostKey = formatHostKey(second.PublicKey())
	if err := store.Save(target); err != nil {
		t.Fatalf("trust: %v", err)
	}
	if _, err := manager.TestConnection("deck"); err != nil {
		t.Fatalf("connect after trusting the new key: %v", err)
	}
}

// A server with several keys must not look changed: the remembered type is
// requested first, whatever the library prefers.
func TestHostKeyOfEachTypeIsRequestedAgain(t *testing.T) {
	signers := map[string]ssh.Signer{}
	for _, kind := range []string{"ed25519", "ecdsa", "rsa"} {
		signers[kind] = newSigner(t, kind)
	}
	for kind, signer := range signers {
		t.Run(kind, func(t *testing.T) {
			server := startTestSSHServer(t, signer)
			manager := NewSSHManager(hostKeyStore(t, server.port))
			if _, err := manager.TestConnection("deck"); err != nil {
				t.Fatalf("first connection: %v", err)
			}
			server.keys.Store(&[]ssh.Signer{signers["ed25519"], signers["ecdsa"], signers["rsa"]})
			if _, err := manager.TestConnection("deck"); err != nil {
				t.Errorf("same key among others: %v", err)
			}
			var others []ssh.Signer
			for other, s := range signers {
				if other != kind {
					others = append(others, s)
				}
			}
			server.keys.Store(&others)
			if _, err := manager.TestConnection("deck"); err == nil || !strings.Contains(err.Error(), "[host-key-changed]") {
				t.Errorf("the remembered key is gone: err = %v, want a changed host key", err)
			}
		})
	}
}

func TestSaveTargetKeepsHostKeyOnlyForSameAddress(t *testing.T) {
	known := formatHostKey(newSigner(t, "ed25519").PublicKey())
	cases := []struct {
		name string
		edit func(*Target)
		want string
	}{
		{"other field edited", func(t *Target) { t.HostKey, t.SavePath = "", "/other" }, known},
		{"host edited", func(t *Target) { t.Host = "192.0.2.1" }, ""},
		{"port edited", func(t *Target) { t.Port++ }, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := hostKeyStore(t, 2222)
			target, _ := store.Get("deck")
			target.HostKey = known
			if err := store.Save(target); err != nil {
				t.Fatalf("save: %v", err)
			}
			tc.edit(&target)
			if err := store.Save(target); err != nil {
				t.Fatalf("save: %v", err)
			}
			if got := rememberedKey(t, store); got != tc.want {
				t.Errorf("host key = %q, want %q", got, tc.want)
			}
		})
	}

	store := hostKeyStore(t, 2222)
	target, _ := store.Get("deck")
	target.HostKey = "not a key"
	if err := store.Save(target); err == nil {
		t.Error("an unreadable host key was accepted")
	}
}

func TestUnreadableRememberedHostKeyIsRefused(t *testing.T) {
	server := startTestSSHServer(t, newSigner(t, "ed25519"))
	store := hostKeyStore(t, server.port)
	store.targets[0].HostKey = "damaged"
	if _, err := NewSSHManager(store).TestConnection("deck"); err == nil || !strings.Contains(err.Error(), "[host-key]") {
		t.Fatalf("err = %v, want a host key error", err)
	}
}

// A server the user cannot log in to is probably not their device.
func TestHostKeyNotRememberedWhenLoginFails(t *testing.T) {
	server := startTestSSHServer(t, newSigner(t, "ed25519"))
	server.refuse.Store(true)
	store := hostKeyStore(t, server.port)
	if _, err := NewSSHManager(store).TestConnection("deck"); err == nil || !strings.Contains(err.Error(), "[ssh-handshake]") {
		t.Fatalf("err = %v, want a refused login", err)
	}
	if got := rememberedKey(t, store); got != "" {
		t.Errorf("remembered %q after a refused login", got)
	}
}
