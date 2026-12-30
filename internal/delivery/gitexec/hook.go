package gitexec

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/delivery"
)

type check struct {
	Prepared   bool
	Quarantine string
	Changes    []delivery.Change
}

// RunHook asks the parent process for a fresh decision without inheriting its database credentials.
func RunHook(ctx context.Context, args []string, in io.Reader) error {
	if len(args) == 1 && (args[0] == "committed" || args[0] == "aborted" || args[0] == "preparing") {
		return nil
	}
	if len(args) > 1 || len(args) == 1 && args[0] != "prepared" {
		return errors.New("invalid Git hook stage")
	}
	request := check{Prepared: len(args) == 1}
	if q := os.Getenv("GIT_QUARANTINE_PATH"); q != "" {
		request.Quarantine = filepath.Base(q)
	}
	data, err := io.ReadAll(io.LimitReader(in, 1<<20+1))
	if err != nil || len(data) > 1<<20 || !utf8.Valid(data) {
		return errors.New("invalid push metadata")
	}
	for line := range strings.Lines(string(data)) {
		parts := strings.Fields(line)
		if len(parts) != 3 || len(request.Changes) >= 1024 {
			return errors.New("invalid or excessive Git ref changes")
		}
		request.Changes = append(request.Changes, delivery.Change{Old: parts[0], New: parts[1], Ref: parts[2]})
	}
	conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "unix", os.Getenv("SOLOMAST_PUSH_SOCKET"))
	if err != nil {
		return errors.New("git authorization unavailable")
	}
	defer func() { _ = conn.Close() }()
	if err = conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	if err = json.NewEncoder(conn).Encode(request); err != nil {
		return err
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if oid, ok := strings.CutPrefix(strings.TrimSpace(reply), "missing "); ok && delivery.ValidLFSOID(oid) {
		return errors.New("missing LFS object: " + oid)
	}
	if err != nil || reply != "ok\n" {
		return errors.New("git update rejected by repository policy")
	}
	return nil
}

// WithHooks provides a private, single-push callback channel for the native hooks.
func WithHooks(ctx context.Context, checkRefs func(bool, []delivery.Change, string) error, run func(string) error) error {
	const prefix = "sm-push-"
	base := os.TempDir()
	// Leave room for MkdirTemp's random suffix and the terminator in Darwin's 104-byte sun_path.
	if len(filepath.Join(base, prefix+"0000000000", "check")) > 96 {
		base = "/tmp"
	}
	dir, err := os.MkdirTemp(base, prefix)
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	socket := filepath.Join(dir, "check")
	listener, err := (&net.ListenConfig{}).Listen(ctx, "unix", socket)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			var req check
			if json.NewDecoder(io.LimitReader(conn, 2<<20)).Decode(&req) == nil {
				e := checkRefs(req.Prepared, req.Changes, req.Quarantine)
				if e == nil {
					_, _ = io.WriteString(conn, "ok\n")
				} else if missing, ok := errors.AsType[*missingLFSError](e); ok {
					_, _ = io.WriteString(conn, "missing "+missing.oid+"\n")
				}
			}
			_ = conn.Close()
		}
	}()
	defer func() { _ = listener.Close(); <-done }()
	return run(socket)
}
