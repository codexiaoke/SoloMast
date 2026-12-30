package gitserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Listeners separates the local control socket from the two Git transports.
type Listeners struct {
	Local, HTTP, SSH net.Listener
	HostKey          ssh.Signer
}

type connKey struct{}

func withConn(ctx context.Context, conn net.Conn) context.Context {
	return context.WithValue(ctx, connKey{}, conn)
}

func requestConn(req *http.Request) net.Conn {
	conn, _ := req.Context().Value(connKey{}).(net.Conn)
	return conn
}

// Serve stops admitting operations on cancellation but keeps accepted pushes alive until their receipts settle.
func (s *Server) Serve(ctx context.Context, l Listeners) error {
	if l.Local == nil || l.HTTP == nil && l.SSH == nil || l.SSH != nil && l.HostKey == nil {
		return errors.New("missing Git listener or host key")
	}
	s.status.HTTPEnabled = l.HTTP != nil
	s.status.SSHEnabled = l.SSH != nil
	local := &http.Server{Handler: s.ControlHandler(), ConnContext: withConn, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 10 * time.Second}
	web := &http.Server{
		Handler:           s,
		ConnContext:       withConn,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       30 * time.Second,
		ReadTimeout:       30 * time.Minute,
		WriteTimeout:      30 * time.Minute,
	}
	failures := make(chan error, 3)
	var loops sync.WaitGroup
	loops.Go(func() { failures <- local.Serve(l.Local) })
	if l.HTTP != nil {
		loops.Go(func() { failures <- web.Serve(l.HTTP) })
	}
	if l.SSH != nil {
		config := sshConfig(l.HostKey)
		loops.Go(func() {
			var clients sync.WaitGroup
			defer clients.Wait()
			slots := make(chan struct{}, 64)
			for {
				conn, err := l.SSH.Accept()
				if err != nil {
					failures <- err
					return
				}
				select {
				case slots <- struct{}{}:
					clients.Go(func() { defer func() { <-slots }(); s.serveSSH(conn, config) })
				default:
					_ = conn.Close()
				}
			}
		})
	}
	var err error
	select {
	case <-ctx.Done():
	case err = <-failures:
	}
	// Both admission paths hold this lock before adding to their wait groups.
	s.mu.Lock()
	s.status.State = "draining"
	s.mu.Unlock()
	grace, cancel := context.WithTimeout(context.Background(), s.readGrace)
	defer cancel()
	defer s.cancelReads()
	stop := context.AfterFunc(grace, s.cancelReads)
	defer stop()
	if l.SSH != nil {
		_ = l.SSH.Close()
	}
	webErr := web.Shutdown(grace)
	s.reads.Wait()
	s.writes.Wait()
	// Give net/http time to flush a completed writer's response before closing idle sockets.
	flush, finish := context.WithTimeout(context.Background(), s.readGrace)
	defer finish()
	if webErr != nil && web.Shutdown(flush) != nil {
		_ = web.Close()
	}
	if local.Shutdown(flush) != nil {
		_ = local.Close()
	}
	loops.Wait()
	return err
}
