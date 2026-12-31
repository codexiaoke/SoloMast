package gitserver

import (
	"net"
	"testing"
	"testing/synctest"

	"golang.org/x/crypto/ssh"
)

type closingChannel struct {
	ssh.Channel
	closed bool
}

func (ch *closingChannel) Close() error {
	ch.closed = true
	return nil
}

func TestSSHWaitsForPeerClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		conn, peer := net.Pipe()
		defer func() { _ = peer.Close() }()
		stream := &closingChannel{}
		requests := make(chan *ssh.Request)
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = conn.Close() }()
			closeSSHChannel(conn, stream, requests)
		}()
		synctest.Wait()
		if !stream.closed {
			t.Fatal("client needs the channel close before it can acknowledge")
		}
		select {
		case <-done:
			t.Fatal("transport closed with pack data still in flight")
		default:
		}
		// The SSH multiplexer closes the request queue on the peer's channel close.
		close(requests)
		<-done
	})
}
