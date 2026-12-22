package deploy

import (
	"bytes"
	"fmt"
	"net"
	"slices"
	"strings"

	"golang.org/x/crypto/ssh"
)

// The host key of a target is remembered on the first successful connection and
// has to match on every later one. A target that starts to present another key is
// refused during the handshake, before login and before any data is sent.

// hostKeyChecker verifies the key a server presents against the remembered one.
type hostKeyChecker struct {
	addr      string
	known     ssh.PublicKey // nil before the first connection
	presented ssh.PublicKey
	changed   error
}

func newHostKeyChecker(t Target, addr string) (*hostKeyChecker, error) {
	c := &hostKeyChecker{addr: addr}
	if t.HostKey == "" {
		return c, nil
	}
	known, err := parseHostKey(t.HostKey)
	if err != nil {
		return nil, fmt.Errorf("[host-key] the remembered host key of target %q is not readable: %w", t.Name, err)
	}
	c.known = known
	return c, nil
}

// check is an ssh.HostKeyCallback.
func (c *hostKeyChecker) check(_ string, _ net.Addr, key ssh.PublicKey) error {
	c.presented = key
	if c.known != nil && !bytes.Equal(c.known.Marshal(), key.Marshal()) {
		c.changed = hostKeyChangedError(c.addr, c.known, key)
	}
	return c.changed
}

// hostKeyChangedError is parsed by frontend/src/lib/hostKey.ts, which offers to
// trust the new key.
func hostKeyChangedError(addr string, known, presented ssh.PublicKey) error {
	return fmt.Errorf("[host-key-changed] %s does not have the host key it had before (known %s, now %s, key %s)",
		addr, ssh.FingerprintSHA256(known), ssh.FingerprintSHA256(presented), formatHostKey(presented))
}

// algorithms asks for the remembered key's type first: a server usually has
// several keys, and another type would look like a changed key. The other types
// stay on the list, so a server that lost the old key is reported as changed.
// Host certificates are left out, because the plain key is what is remembered.
func (c *hostKeyChecker) algorithms() []string {
	all := slices.Concat(ssh.SupportedAlgorithms().HostKeys, ssh.InsecureAlgorithms().HostKeys)
	all = slices.DeleteFunc(all, func(algo string) bool { return strings.Contains(algo, "-cert-") })
	if c.known == nil {
		return all
	}
	var first, rest []string
	for _, algo := range all {
		keyType := algo
		if algo == ssh.KeyAlgoRSASHA256 || algo == ssh.KeyAlgoRSASHA512 {
			keyType = ssh.KeyAlgoRSA
		}
		if keyType == c.known.Type() {
			first = append(first, algo)
		} else {
			rest = append(rest, algo)
		}
	}
	return append(first, rest...)
}

func parseHostKey(line string) (ssh.PublicKey, error) {
	key, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	return key, err
}

func formatHostKey(key ssh.PublicKey) string {
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
}
