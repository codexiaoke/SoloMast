//go:build linux || darwin

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"

	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitserver"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/platform/pgdb"
)

func runGit(ctx context.Context, args []string) error {
	root := os.Getenv("SOLOMAST_GIT_ROOT")
	if len(args) > 0 && args[0] == "hook" {
		return gitexec.RunHook(ctx, args[1:], os.Stdin)
	}
	if len(args) == 2 && args[0] == "backup-verify" {
		return gitBackupVerify(ctx, root, args[1])
	}
	if len(args) != 1 {
		return errors.New(gitUsage)
	}
	switch args[0] {
	case "init":
		return gitexec.Initialize(root)
	case "doctor":
		return gitDoctor(ctx, root)
	case "status":
		return gitStatus(ctx)
	case "serve":
	default:
		return errors.New(gitUsage)
	}
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, os.Interrupt)
	defer stop()
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		return err
	}
	storageRoot, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = storageRoot.Close() }()
	lock, err := storageRoot.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return errors.New("git root is in use or not lockable")
	}
	dsn := os.Getenv("SOLOMAST_GIT_DATABASE_URL")
	if dsn == "" {
		return errors.New("SOLOMAST_GIT_DATABASE_URL is required")
	}
	pool, err := pgdb.Open(ctx, dsn)
	if err != nil {
		return errors.New("git database connection failed")
	}
	defer pool.Close()
	if _, err = pool.Exec(ctx, "SELECT id FROM delivery.repositories WHERE false"); err != nil {
		return errors.New("git database migration or grants required")
	}
	store := deliverypg.New(pool, accesspg.New(pool).InsertAuditLogTx)
	policy, err := importPolicy()
	if err != nil {
		return err
	}
	host := gitserver.NewWithOutboundPolicy(store, disk, policy)
	limit := delivery.DefaultLFSMaxObjectSize
	if raw := os.Getenv("SOLOMAST_GIT_LFS_MAX_OBJECT_BYTES"); raw != "" {
		limit, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || limit <= 0 {
			return errors.New("SOLOMAST_GIT_LFS_MAX_OBJECT_BYTES must be positive")
		}
	}
	if err = host.ConfigureLFS(storageRoot, os.Getenv("SOLOMAST_GIT_LFS_BASE_URL"), limit); err != nil {
		return err
	}
	var listeners gitserver.Listeners
	if addr := os.Getenv("SOLOMAST_GIT_HTTP_ADDR"); addr != "" {
		listeners.HTTP, err = listenGitHTTP(ctx, addr)
		if err != nil {
			return err
		}
		defer func() { _ = listeners.HTTP.Close() }()
	}
	if addr := os.Getenv("SOLOMAST_GIT_SSH_ADDR"); addr != "" {
		keyPath := os.Getenv("SOLOMAST_GIT_HOST_KEY")
		if !filepath.IsAbs(keyPath) {
			return errors.New("absolute SSH host key path required")
		}
		parent, e := os.OpenRoot(filepath.Dir(keyPath))
		if e != nil {
			return e
		}
		defer func() { _ = parent.Close() }()
		info, e := parent.Lstat(filepath.Base(keyPath))
		if e != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return errors.New("a private SSH host key file is required")
		}
		key, e := parent.ReadFile(filepath.Base(keyPath))
		if e != nil {
			return e
		}
		listeners.HostKey, e = ssh.ParsePrivateKey(key)
		if e != nil {
			return errors.New("invalid SSH host key")
		}
		listeners.SSH, err = (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
		if err != nil {
			return err
		}
		defer func() { _ = listeners.SSH.Close() }()
	}
	if listeners.HTTP == nil && os.Getenv("SOLOMAST_GIT_LFS_BASE_URL") != "" {
		return errors.New("an HTTP listener is required for Git LFS")
	}
	if listeners.HTTP == nil && listeners.SSH == nil {
		return errors.New("enable at least one Git protocol")
	}
	listeners.Local, err = listenGitLocal(ctx, os.Getenv("SOLOMAST_GIT_SOCKET"))
	if err != nil {
		return err
	}
	defer func() { _ = listeners.Local.Close() }()
	return host.Serve(ctx, listeners)
}

func listenGitLocal(ctx context.Context, path string) (net.Listener, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("absolute clean socket path required")
	}
	parent, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer func() { _ = parent.Close() }()
	dir, err := parent.Stat(".")
	if err != nil || !filepath.IsAbs(path) || !dir.IsDir() || dir.Mode().Perm()&0077 != 0 {
		return nil, errors.New("git socket requires an absolute path in a private directory")
	}
	if old, e := parent.Lstat(filepath.Base(path)); e == nil && old.Mode()&os.ModeSocket != 0 {
		// The storage lock is held, but an unrelated service could own this socket.
		conn, dialErr := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", path)
		if dialErr == nil {
			_ = conn.Close()
			return nil, errors.New("git socket in use")
		}
		if errors.Is(dialErr, syscall.ECONNREFUSED) {
			if err = parent.Remove(filepath.Base(path)); err != nil {
				return nil, err
			}
		}
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "unix", path)
	if err != nil {
		return nil, err
	}
	return controlListener{l}, nil
}

func listenGitHTTP(ctx context.Context, addr string) (net.Listener, error) {
	cert, key := os.Getenv("SOLOMAST_GIT_TLS_CERT"), os.Getenv("SOLOMAST_GIT_TLS_KEY")
	if cert != "" || key != "" {
		pair, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return nil, fmt.Errorf("load Git TLS certificate: %w", err)
		}
		return tls.Listen("tcp", addr, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12})
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("git HTTP without TLS requires a numeric loopback address")
	}
	return (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
}

// The filesystem ACL and the peer UID must both agree before a client can invoke control operations.
type controlListener struct{ net.Listener }

func (l controlListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if local, ok := conn.(*net.UnixConn); ok {
			raw, e := local.SyscallConn()
			allowed := false
			if e == nil && raw.Control(func(fd uintptr) { allowed = sameGitUser(fd) }) == nil && allowed {
				return conn, nil
			}
		}
		_ = conn.Close()
	}
}

func importPolicy() (delivery.OutboundPolicy, error) {
	var policy delivery.OutboundPolicy
	for raw := range strings.SplitSeq(os.Getenv("SOLOMAST_GIT_ALLOWED_IMPORT_CIDRS"), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return policy, errors.New("invalid Git import network")
		}
		policy.AllowedCIDRs = append(policy.AllowedCIDRs, prefix)
	}
	for raw := range strings.SplitSeq(os.Getenv("SOLOMAST_GIT_ALLOWED_IMPORT_HOSTS"), ",") {
		if host := strings.TrimSpace(raw); host != "" {
			policy.AllowedHosts = append(policy.AllowedHosts, host)
		}
	}
	return policy, nil
}
