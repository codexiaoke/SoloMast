package deviceipc

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestPerUserTransport(t *testing.T) {
	if pipeName("小明.a-b 5") != `\\.\pipe\solomast-device-__.a-b_5` {
		t.Fatal("desktop pipe mismatch")
	}
	t.Setenv("SOLOMAST_DEVICE_SOCKET", "")
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("USERNAME", "test-user-"+time.Now().Format("150405.000000"))
	dir, err := os.MkdirTemp("", "ipc")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := Path(dir)
	if runtime.GOOS != "windows" && path != filepath.Join(dir, "device.sock") {
		t.Fatal(path)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	l, err := Listen(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	done := make(chan error, 1)
	go func() {
		c, err := l.Accept()
		if err == nil {
			_, err = c.Write([]byte("ok"))
			_ = c.Close()
		}
		done <- err
	}()
	c, err := Dial(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 2)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "ok" {
		t.Fatal("command transport", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
