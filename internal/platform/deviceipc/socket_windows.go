package deviceipc

import (
	"context"
	"net"
	"os"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Listen grants access only to the agent's token user. Winio rejects remote clients.
func Listen(_ context.Context, path string) (net.Listener, error) {
	if path != pipeName(os.Getenv("USERNAME")) {
		return nil, os.ErrPermission
	}
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;" + u.User.Sid.String() + ")"})
}

// Dial prohibits remote UNC paths even when a socket override is present.
func Dial(ctx context.Context, path string) (net.Conn, error) {
	if path != pipeName(os.Getenv("USERNAME")) {
		return nil, os.ErrPermission
	}
	return winio.DialPipeContext(ctx, path)
}
