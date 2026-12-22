package deploy

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// pipeSFTP serves the local filesystem over in-memory pipes: no SSH, no network.
func pipeSFTP(t *testing.T) *sftp.Client {
	t.Helper()
	serverRead, clientWrite := io.Pipe()
	clientRead, serverWrite := io.Pipe()
	server, err := sftp.NewServer(struct {
		io.Reader
		io.WriteCloser
	}{serverRead, serverWrite})
	if err != nil {
		t.Fatalf("sftp server: %v", err)
	}
	go server.Serve() //nolint:errcheck
	client, err := sftp.NewClientPipe(clientRead, clientWrite)
	if err != nil {
		t.Fatalf("sftp client: %v", err)
	}
	t.Cleanup(func() {
		serverWrite.Close()
		client.Close()
	})
	return client
}

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
}

func assertContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", filepath.Base(path), err)
	}
	if string(got) != want {
		t.Errorf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}

// makeReadOnly blocks new files in dir while existing ones stay writable.
func makeReadOnly(t *testing.T, dir string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions are not enforced")
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) }) //nolint:errcheck
}

func backups(t *testing.T, dir string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(dir, "*.bak"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	return found
}

func upload(client *sftp.Client, savePath, content string) error {
	return uploadOverSFTP(client, savePath, bytes.NewReader([]byte(content)), int64(len(content)))
}

func TestUploadOverSFTPAbortsWhenBackupFails(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "ER0000.sl2")
	writeFixture(t, save, "original")
	client := pipeSFTP(t)
	makeReadOnly(t, dir)

	err := upload(client, save, "replacement")
	if err == nil || !strings.Contains(err.Error(), "[remote-backup]") {
		t.Fatalf("err = %v, want a [remote-backup] failure", err)
	}
	assertContent(t, save, "original")
}

func TestUploadOverSFTPWithoutExistingSave(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "new", "ER0000.sl2")

	if err := upload(pipeSFTP(t), save, "replacement"); err != nil {
		t.Fatalf("upload: %v", err)
	}
	assertContent(t, save, "replacement")
	if got := backups(t, filepath.Dir(save)); len(got) != 0 {
		t.Errorf("unexpected backups: %v", got)
	}
}

func setActiveImplementations(t *testing.T) map[string]func(savePath, backupName string) error {
	t.Helper()
	return map[string]func(string, string) error{
		"local": func(savePath, backupName string) error {
			store := storeWith(Target{Name: "t", SavePath: savePath})
			return NewLocalManager(store).SetActiveBackup("t", backupName)
		},
		"ssh": func(savePath, backupName string) error {
			return setActiveRemote(pipeSFTP(t), savePath, backupName)
		},
	}
}

func TestSetActiveBackupPreservesCurrentSave(t *testing.T) {
	for name, setActive := range setActiveImplementations(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			save := filepath.Join(dir, "ER0000.sl2")
			writeFixture(t, save, "progress")
			writeFixture(t, filepath.Join(dir, "old.bak"), "older")

			if err := setActive(save, "old.bak"); err != nil {
				t.Fatalf("SetActiveBackup: %v", err)
			}
			assertContent(t, save, "older")
			preserved := backups(t, dir)
			if len(preserved) != 2 {
				t.Fatalf("backups = %v, want the chosen one and a copy of the save", preserved)
			}
			for _, path := range preserved {
				if filepath.Base(path) != "old.bak" {
					assertContent(t, path, "progress")
				}
			}
		})
	}
}

func TestSetActiveBackupAbortsWhenBackupFails(t *testing.T) {
	for name, setActive := range setActiveImplementations(t) {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			save := filepath.Join(dir, "ER0000.sl2")
			writeFixture(t, save, "progress")
			writeFixture(t, filepath.Join(dir, "old.bak"), "older")
			makeReadOnly(t, dir)

			if err := setActive(save, "old.bak"); err == nil {
				t.Fatal("expected an error")
			}
			assertContent(t, save, "progress")
		})
	}
}

func TestDialBoundsSilentHandshake(t *testing.T) {
	previous := handshakeTimeout
	handshakeTimeout = 200 * time.Millisecond
	t.Cleanup(func() { handshakeTimeout = previous })

	// A loopback listener that accepts and never speaks.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	key := filepath.Join(t.TempDir(), "id_ed25519")
	writeFixture(t, key, testEd25519Key)
	target := Target{Name: "t", Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "u", KeyPath: key}

	done := make(chan error, 1)
	go func() {
		_, err := NewSSHManager(storeWith(target)).TestConnection("t")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "[ssh-handshake]") {
			t.Fatalf("err = %v, want a handshake failure", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("handshake did not time out")
	}
}

func TestIdleConnTimesOutOnlyWhenSilent(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	conn := idleConn{Conn: a, timeout: 200 * time.Millisecond}

	go b.Write([]byte("x")) //nolint:errcheck
	if _, err := conn.Read(make([]byte, 1)); err != nil {
		t.Fatalf("read with data: %v", err)
	}
	if _, err := conn.Read(make([]byte, 1)); !os.IsTimeout(err) {
		t.Fatalf("silent read err = %v, want a timeout", err)
	}
}
