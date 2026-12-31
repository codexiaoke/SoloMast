package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"solomast/internal/access"
	"solomast/internal/appstore"
	"solomast/internal/ingress"
)

const panelGatewaySocket = "/run/solomast-panel/certificate.sock"

// Only the running panel owns the authenticated device connection. The timer
// can request a refresh, but cannot choose a workspace, device or challenge.
func requestPanelGateway(ctx context.Context, socket, host string) error {
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
	}
	client := http.Client{
		Transport: transport, Timeout: 150 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/", nil)
	if err != nil {
		return err
	}
	req.Host = host
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("port 80 in use, local panel gateway unavailable: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusNoContent {
		return errors.New("port 80 in use, check the local managed HTTP gateway and panel log")
	}
	return nil
}

func startPanelGateway(ctx context.Context, socket, host string, logger *slog.Logger, refresh func(context.Context) error) (func(), error) {
	// systemd creates a private runtime directory only for local automatic issuance.
	ln, err := (&net.ListenConfig{}).Listen(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	var busy sync.Mutex
	srv := &http.Server{
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ReadHeaderTimeout: 3 * time.Second,
		MaxHeaderBytes:    4096,
		WriteTimeout:      150 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.Host != host || r.RequestURI != "/" || r.ContentLength != 0 {
				http.NotFound(w, r)
				return
			}
			if !busy.TryLock() {
				w.WriteHeader(http.StatusConflict)
				return
			}
			defer busy.Unlock()
			// Leave 25s for proof removal and 5s for releasing the gateway before the timer gives up.
			order, cancel := context.WithTimeout(r.Context(), 115*time.Second)
			defer cancel()
			if err := refresh(order); err != nil {
				logger.Warn("panel certificate gateway refresh failed", "error", err)
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		}),
	}
	srv.SetKeepAlivesEnabled(false)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Warn("panel certificate gateway stopped", "error", err)
		}
	}()
	return func() {
		stop, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		if err := srv.Shutdown(stop); err != nil {
			_ = srv.Close()
		}
		<-done
	}, nil
}

func refreshThroughGateway(ctx context.Context, host string, store access.Store, hosting *ingress.Service) error {
	file, err := panelCertificatePath(host)
	if err != nil || panelCertificateCurrent(file, host) {
		return err
	}
	cfg, err := store.GetSystemSettings(ctx)
	if err != nil {
		return err
	}
	actor := appstore.Actor{Workspace: cfg.DefaultWorkspaceID, User: cfg.BootstrappedBy}
	bundle, err := hosting.WithPanelGateway(ctx, actor, host, panelOrder(host))
	if err != nil {
		return err
	}
	return publishPanelCertificate(file, host, bundle, nil)
}
