package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"regexp"
	"time"

	"golang.org/x/crypto/ssh"

	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/apperr"
)

// The signed key identifies a candidate credential. Its repository is only known at exec time.
func sshConfig(signer ssh.Signer) *ssh.ServerConfig {
	config := &ssh.ServerConfig{MaxAuthTries: 3, PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if meta.User() != "git" {
			return nil, errDenied
		}
		return &ssh.Permissions{Extensions: map[string]string{"fingerprint": ssh.FingerprintSHA256(key)}}, nil
	}}
	config.AddHostKey(signer)
	return config
}

var gitCommand = regexp.MustCompile(`^(git-upload-pack|git-receive-pack) '(/?wks_[a-z0-9]{26}/[a-z0-9._-]+\.git)'$`)

func (s *Server) serveSSH(conn net.Conn, config *ssh.ServerConfig) {
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	stopRead, running := s.watchRead(cancel, conn)
	if !running {
		return
	}
	defer stopRead()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	server, channels, requests, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer func() { _ = server.Close() }()
	for {
		select {
		case req, ok := <-requests:
			if !ok {
				return
			}
			_ = req.Reply(false, nil)
		case ch, ok := <-channels:
			if !ok {
				return
			}
			if ch.ChannelType() != "session" {
				_ = ch.Reject(ssh.Prohibited, "Only Git is available")
				return
			}
			stream, commands, e := ch.Accept()
			if e != nil {
				return
			}
			var inputDone <-chan struct{}
			defer func() {
				closeSSHChannel(conn, stream, commands)
				if inputDone != nil {
					<-inputDone
				}
			}()
			for req := range commands {
				if req.Type != "exec" {
					_ = req.Reply(false, nil)
					continue
				}
				var payload struct{ Command string }
				if ssh.Unmarshal(req.Payload, &payload) != nil {
					_ = req.Reply(false, nil)
					return
				}
				fingerprint := server.Permissions.Extensions["fingerprint"]
				if _, _, ok := ParseSSHAuthCommand(payload.Command); ok {
					if req.Reply(true, nil) != nil {
						return
					}
					action, err := s.AuthenticateLFS(ctx, payload.Command, fingerprint, s.lfsBaseURL)
					switch {
					case s.lfsBaseURL == "":
						sshFailure(stream, "Git LFS is not enabled.")
					case err != nil:
						sshFailure(stream, "Git LFS access denied.")
					case json.NewEncoder(stream).Encode(action) == nil:
						_, _ = stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
					default:
						sshFailure(stream, "Git LFS discovery failed.")
					}
					return
				}
				match := gitCommand.FindStringSubmatch(payload.Command)
				// The session may have been opened before draining without starting an operation.
				if match == nil || s.snapshot().State != "running" {
					_ = req.Reply(false, nil)
					return
				}
				write := match[1] == "git-receive-pack"
				ss, e := s.authorize(ctx, match[2], "ssh", fingerprint, write)
				if app, ok := apperr.As(e); ok && app.Code == "REPOSITORY_PULL_MIRROR_READONLY" {
					if req.Reply(true, nil) == nil {
						sshFailure(stream, app.Code+" "+app.Message)
					}
					return
				}
				if write && e == nil {
					stopRead()
				}
				if e != nil || !s.enter(ss.repo.ID, write) {
					_ = req.Reply(false, nil)
					return
				}
				defer s.leave(ss.repo.ID, write)
				_ = conn.SetDeadline(time.Now().Add(30 * time.Minute))
				if req.Reply(true, nil) != nil {
					return
				}
				inputDone = s.runSSH(ctx, ss, write, stream)
				return
			}
			return
		}
	}
}

func (s *Server) runSSH(ctx context.Context, ss session, write bool, stream ssh.Channel) <-chan struct{} {
	// Git clients can wait for exit-status before closing stdin, so exec.Wait must not wait on the channel.
	rd, wr, err := os.Pipe()
	if err != nil {
		return nil
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = wr.Close() }()
		_, _ = io.Copy(wr, stream)
	}()
	err = s.transfer(ctx, ss, gitexec.Transfer{Write: write, In: rd, Out: stream})
	_ = rd.Close()
	var status uint32
	if err != nil && !errors.Is(err, io.EOF) {
		status = 1
	}
	_, _ = stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{status}))
	return done
}

func closeSSHChannel(conn net.Conn, stream ssh.Channel, commands <-chan *ssh.Request) {
	// Closing TCP while the client is still sending window updates can reset the
	// connection and truncate a queued pack. Wait for its channel close instead.
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_ = stream.Close()
	for range commands {
		// No more requests are accepted after exit-status.
	}
}

func sshFailure(stream ssh.Channel, message string) {
	_, _ = io.WriteString(stream.Stderr(), message+"\n")
	_, _ = stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{1}))
}
