package httpapi

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"github.com/go-chi/chi/v5"
	"golang.org/x/sync/errgroup"

	"solomast/internal/access"
	"solomast/internal/devices"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/id"
)

type secureDeviceRequest struct{}

func deviceRequestGuard(trustProxy bool) func(http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "/virtual-networks") || strings.HasSuffix(r.URL.Path, "/drift") || strings.HasSuffix(r.URL.Path, "/topology") || strings.HasSuffix(r.URL.Path, "/hosting") || strings.Contains(r.URL.Path, "/app-store") || strings.Contains(r.URL.Path, "/configurations") || strings.Contains(r.URL.Path, "/config-runtime") || strings.Contains(r.URL.Path, "/devices") || strings.Contains(r.URL.Path, "/vault") || strings.Contains(r.URL.Path, "/connections") {
				if protection.Check(r) != nil {
					http.Error(w, "invalid origin", http.StatusForbidden)
					return
				}
				peer, _, _ := net.SplitHostPort(r.RemoteAddr)
				host := (&url.URL{Host: r.Host}).Hostname()
				// A loopback TCP proxy must not turn a public HTTP origin into a trusted console.
				local := net.ParseIP(peer).IsLoopback() && (host == "localhost" || net.ParseIP(host).IsLoopback())
				secure := local || isSecureRequest(r, false, trustProxy)
				w.Header().Set("Cache-Control", "no-store")
				r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
				r = r.WithContext(context.WithValue(r.Context(), secureDeviceRequest{}, secure))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func (h *apiHandler) deviceAccess(ctx context.Context, actor access.Actor, ws string) error {
	if h.devices == nil || h.access == nil {
		return apperr.Unavailable("DEVICES_DISABLED", "Device registry unavailable.", nil)
	}
	wid, err := id.ParseWorkspace(ws)
	if err != nil || actor.Role != access.RoleSuperAdmin {
		return apperr.Forbidden("DEVICE_OWNER_REQUIRED", "Owner access required.")
	}
	member, err := h.access.CheckWorkspaceAccess(ctx, actor.UserID, wid)
	if err != nil || member.Role != access.WorkspaceRoleOwner {
		return apperr.Forbidden("DEVICE_OWNER_REQUIRED", "Owner access required.")
	}
	return nil
}

// ListDevices returns only hosts in the authenticated owner's workspace.
func (h *apiHandler) ListDevices(ctx context.Context, in generated.ListDevicesRequestObject) (generated.ListDevicesResponseObject, error) {
	actor, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, actor, in.WorkspaceId); err != nil {
		return nil, err
	}
	hosts, err := h.devices.List(ctx, in.WorkspaceId)
	if err != nil {
		return nil, err
	}
	out := generated.ListDevices200JSONResponse{Secure: ctx.Value(secureDeviceRequest{}) == true, Enrollment: h.devices.Address != "", Items: []generated.DeviceHost{}}
	for _, host := range hosts {
		s := host.Snapshot
		mode := generated.Restricted
		if s.HostingMode == string(generated.Full) {
			mode = generated.Full
		}
		row := generated.DeviceHost{HostingMode: mode, RootAccess: mode == generated.Full && s.RootAccess, Id: host.ID, Local: host.Local, Online: host.Online, Host: s.Host, System: s.System, Arch: s.Arch, Cores: s.Cores, Uptime: s.Uptime, Cpu: s.CPU, Memory: s.Memory, Available: s.Available, Disk: s.Disk, Free: s.Free, Rx: s.Rx, Tx: s.Tx, Addresses: append([]string{}, s.Addresses...), Paused: s.Paused, Terminal: s.Terminal, Samples: []generated.DeviceSample{}}
		// This is a display path only. Restricted operations must stay relative.
		if root := s.RestrictedRoot; mode == generated.Restricted && len(root) <= 1024 && path.IsAbs(root) && root != "/" && path.Clean(root) == root && !strings.ContainsAny(root, "\\\x00\r\n") {
			row.RestrictedRoot = &root
		}
		if host.Seen != nil {
			row.LastSeen = host.Seen.UTC().Format(time.RFC3339)
		}
		for _, p := range s.Samples {
			row.Samples = append(row.Samples, generated.DeviceSample{At: p.At, Cpu: p.CPU, Memory: p.Memory, Rx: p.Rx, Tx: p.Tx})
		}
		out.Items = append(out.Items, row)
	}
	return out, nil
}

// InviteDevice returns a one-use credential on a trusted management origin.
func (h *apiHandler) InviteDevice(ctx context.Context, in generated.InviteDeviceRequestObject) (generated.InviteDeviceResponseObject, error) {
	actor, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, actor, in.WorkspaceId); err != nil {
		return nil, err
	}
	if ctx.Value(secureDeviceRequest{}) != true {
		return nil, insecureDevice()
	}
	code, end, err := h.devices.Invite(ctx, in.WorkspaceId)
	if err != nil {
		return nil, err
	}
	return generated.InviteDevice200JSONResponse{Code: code, ExpiresAt: end}, nil
}

func insecureDevice() error {
	return apperr.Forbidden("SECURE_DEVICE_CHANNEL_REQUIRED", "Use HTTPS or local forwarding.")
}

func fieldValue(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

// OperateDevice rejects arbitrary commands and limits mutable operations to trusted origins.
func (h *apiHandler) OperateDevice(ctx context.Context, in generated.OperateDeviceRequestObject) (generated.OperateDeviceResponseObject, error) {
	actor, _ := actorFromContext(ctx)
	if err := h.deviceAccess(ctx, actor, in.WorkspaceId); err != nil {
		return nil, err
	}
	if _, err := id.ParseDevice(in.DeviceId); err != nil || in.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_DEVICE", "Invalid device request.")
	}
	k := devices.Key{Workspace: in.WorkspaceId, ID: in.DeviceId}
	f := proto.Frame{RootAccess: in.Body.RootAccess != nil && *in.Body.RootAccess, Action: string(in.Body.Action), Target: fieldValue(in.Body.Target), Content: fieldValue(in.Body.Content), Revision: fieldValue(in.Body.Revision), Destination: fieldValue(in.Body.Destination), Payload: fieldValue(in.Body.Payload)}
	if len(f.Target) > 1024 || len(f.Content) > 262144 || len(f.Revision) > 64 || len(f.Destination) > 1024 || len(f.Payload) > 1398104 || (f.Payload != "" && f.Action != "upload") || (f.Content != "" && f.Action != "save") {
		return nil, apperr.InvalidArgument("INVALID_DEVICE", "Device request exceeds limits.")
	}
	switch f.Action {
	case "services", "processes", "ports":
	case "terminals", "terminalNew", "terminalRename", "terminalEnd":
		return h.manageTerminals(ctx, k, actor, f, fieldValue(in.Body.Title))
	case "read", "files", "save", "mkdir", "remove", "move", "copy", "upload", "download", "fileRevision", "start", "stop", "restart", "revoke":
		if ctx.Value(secureDeviceRequest{}) != true {
			return nil, insecureDevice()
		}
		if err := h.devices.Store.Audit(ctx, k, actor.UserID.String(), f.Action, "requested"); err != nil {
			return nil, err
		}
	default:
		return nil, apperr.InvalidArgument("INVALID_ACTION", "Unsupported device action.")
	}
	res, err := h.devices.Operate(ctx, k, f)
	if f.Action != "services" && f.Action != "processes" && f.Action != "ports" {
		status := "completed"
		if err != nil {
			status = "unconfirmed"
		}
		if auditErr := h.devices.Store.Audit(ctx, k, actor.UserID.String(), f.Action, status); auditErr != nil && err == nil {
			return nil, auditErr
		}
	}
	if err != nil {
		return nil, err
	}
	out := generated.OperateDevice200JSONResponse{Rows: []generated.DeviceRow{}, Content: res.Content, Revision: res.Revision, Writable: res.Writable}
	if f.Action == "download" {
		out.Payload = &res.Payload
	}
	for _, row := range res.Rows {
		out.Rows = append(out.Rows, generated.DeviceRow{Name: row.Name, Value: row.Value, Detail: row.Detail, Extra: row.Extra, Allowed: row.Allowed, ReadOnly: &row.ReadOnly, Permissions: &row.Permissions})
	}
	return out, nil
}

func (h *apiHandler) deviceTerminal(w http.ResponseWriter, r *http.Request) {
	k := devices.Key{Workspace: chi.URLParam(r, "workspaceId"), ID: chi.URLParam(r, "deviceId")}
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || r.Context().Value(secureDeviceRequest{}) != true || r.Header.Get("Origin") == "" {
		http.Error(w, "secure session required", http.StatusForbidden)
		return
	}
	actor, err := h.access.AuthenticateSession(r.Context(), cookie.Value)
	if err != nil || h.deviceAccess(r.Context(), actor, k.Workspace) != nil {
		http.Error(w, "access denied", http.StatusForbidden)
		return
	}
	target := r.URL.Query().Get("session")
	rootAccess := r.URL.Query().Get("rootAccess") == "true"
	var st *devices.Stream
	var history []byte
	if target != "" {
		st, history, err = h.devices.AttachTerminal(k, actor.UserID.String(), target, rootAccess)
	} else {
		st, err = h.devices.Open(k)
	}
	if err != nil {
		http.Error(w, "offline", http.StatusConflict)
		return
	}
	defer st.Release()
	browser, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = browser.CloseNow() }()
	browser.SetReadLimit(32 << 10)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	if h.devices.Store.Audit(ctx, k, actor.UserID.String(), "terminal", "attached") != nil {
		return
	}
	if target != "" {
		if wsjson.Write(ctx, browser, struct {
			History []byte `json:"history"`
		}{history}) != nil {
			return
		}
	} else if st.Send(ctx, proto.Frame{Kind: "open", RootAccess: rootAccess}) != nil {
		return
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer stop()
		result := "detached"
		if target == "" {
			_ = st.Send(cleanup, proto.Frame{Kind: "close"})
			result = "closed"
		}
		_ = h.devices.Store.Audit(cleanup, k, actor.UserID.String(), "terminal", result)
	}()
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		for {
			var input struct {
				Data  string `json:"data"`
				Cols  uint16 `json:"cols"`
				Lines uint16 `json:"lines"`
			}
			if err := wsjson.Read(ctx, browser, &input); err != nil {
				return err
			}
			if err := st.Send(ctx, proto.Frame{Kind: "input", Data: []byte(input.Data), Cols: input.Cols, Lines: input.Lines}); err != nil {
				return err
			}
		}
	})
	g.Go(func() error {
		for {
			f, err := st.Next(ctx)
			if err != nil {
				return err
			}
			if f.Kind != "output" {
				return context.Canceled
			}
			if err := browser.Write(ctx, websocket.MessageBinary, f.Data); err != nil {
				return err
			}
		}
	})
	// Interactive sessions outlive the HTTP handshake, so periodically recheck revocation.
	g.Go(func() error {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				a, err := h.access.AuthenticateSession(ctx, cookie.Value)
				if err != nil || a.SessionID != actor.SessionID || h.deviceAccess(ctx, a, k.Workspace) != nil {
					return context.Canceled
				}
			}
		}
	})
	_ = g.Wait()
}

func (h *apiHandler) manageTerminals(ctx context.Context, k devices.Key, actor access.Actor, frame proto.Frame, title string) (generated.OperateDeviceResponseObject, error) {
	action := frame.Action
	if ctx.Value(secureDeviceRequest{}) != true {
		return nil, insecureDevice()
	}
	user := actor.UserID.String()
	if action != "terminals" {
		if err := h.devices.Store.Audit(ctx, k, user, action, "requested"); err != nil {
			return nil, err
		}
	}
	items, err := h.devices.ManageTerminals(ctx, k, user, frame, title, func(check context.Context) bool {
		if h.deviceAccess(check, actor, k.Workspace) != nil {
			return false
		}
		sessions, err := h.access.ListSessions(check, actor)
		if err != nil {
			return false
		}
		for _, session := range sessions {
			if session.Current {
				return true
			}
		}
		return false
	})
	if err != nil {
		return nil, err
	}
	sessions := make([]generated.DeviceTerminal, 0, len(items))
	for _, term := range items {
		sessions = append(sessions, generated.DeviceTerminal{Id: term.ID, Title: term.Title, Attached: term.Attached, ExpiresAt: term.ExpiresAt})
	}
	return generated.OperateDevice200JSONResponse{Rows: []generated.DeviceRow{}, Sessions: &sessions}, nil
}
