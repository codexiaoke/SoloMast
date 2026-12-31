package hostagent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"syscall"
	"time"

	"solomast/internal/platform/webspec"
)

// A successful reload only acknowledges the signal. Old workers may still redirect the CA.
func waitForHTTPProofs(ctx context.Context, data []byte, present bool, transport http.RoundTripper) error {
	var plan webspec.Plan
	if err := json.Unmarshal(data, &plan); err != nil {
		return err
	}
	// Older panels omit the challenge when restoring the previous site.
	if !present && len(plan.Proofs) == 0 {
		return nil
	}
	if err := plan.CheckHTTPProofs(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client := &http.Client{
		Transport: transport, Timeout: time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for _, proof := range plan.Proofs {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1/.well-known/acme-challenge/"+proof.Token, nil)
		if err != nil {
			return err
		}
		req.Host = proof.Host
		for {
			match, err := matchesHTTPProof(client, req, proof.Value)
			// Removing the last temporary site can also remove the listener.
			if err == nil && match == present || !present && errors.Is(err, syscall.ECONNREFUSED) {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	return nil
}

func matchesHTTPProof(client *http.Client, req *http.Request, expected string) (bool, error) {
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return false, nil
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(len(expected)+1)))
	return string(body) == expected, err
}
