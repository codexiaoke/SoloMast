package hostops

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	proto "solomast/internal/platform/deviceproto"
)

// Console starts a fresh PTY only for the matching socket-activated unit.
func Console(admin bool) error {
	if (os.Geteuid() == 0) != admin || os.Getenv("SOLOMAST_CONSOLE") != "1" {
		return errDenied
	}
	cmd := exec.CommandContext(context.Background(), "/bin/bash", "--noprofile", "--norc", "-i")
	home, search, account := "/srv/solomast", "/usr/bin:/bin", "solomast-console"
	if admin {
		home, search, account = "/root", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "root"
		cmd.Dir = "/"
	}
	// Shells must never inherit the credentials or environment of a service process.
	cmd.Env = []string{"HOME=" + home, "PATH=" + search, "USER=" + account, "LOGNAME=" + account, "SHELL=/bin/bash", "LANG=C.UTF-8", "TERM=xterm-256color", "HISTFILE=/dev/null", "PS1=\\u@\\h:\\w\\$ "}
	terminal, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 28, Cols: 100})
	if err != nil {
		return err
	}
	defer func() { _ = terminal.Close() }()
	done := make(chan struct{})
	// Exiting either half ends the PTY, including on device disconnect.
	go func() {
		defer close(done)
		_, _ = io.Copy(os.Stdout, terminal)
		// Closing the descriptor may not interrupt an in-flight socket read.
		_ = unix.Shutdown(0, unix.SHUT_RD)
	}()
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var f proto.Frame
		if json.Unmarshal(scanner.Bytes(), &f) != nil {
			break
		}
		if f.Cols >= 10 && f.Lines >= 2 && f.Cols <= 500 && f.Lines <= 200 {
			_ = pty.Setsize(terminal, &pty.Winsize{Cols: f.Cols, Rows: f.Lines})
		}
		if len(f.Data) > 0 {
			if _, err := terminal.Write(f.Data); err != nil {
				break
			}
		}
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	_ = terminal.Close()
	<-done
	return nil
}
