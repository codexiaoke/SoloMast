package config

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestWatch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, err := New("https://panel.test/config-runtime", "test")
		if err != nil {
			t.Fatal(err)
		}
		v1, v2 := strings.Repeat("a", 64), strings.Repeat("b", 64)
		var calls, applies int
		c.http.Transport = transport(func(r *http.Request) (*http.Response, error) {
			var req map[string]string
			_ = json.NewDecoder(r.Body).Decode(&req)
			_ = r.Body.Close()
			calls++
			w := httptest.NewRecorder()
			version := v1
			if calls >= 5 {
				version = v2
			}
			if calls == 2 {
				w.WriteHeader(503)
			}
			if calls == 9 {
				w.WriteHeader(401)
			}
			if calls == 6 && req["action"] != "failed" {
				t.Fatal(req)
			}
			_ = json.NewEncoder(w).Encode(Snapshot{Version: version, Unchanged: req["version"] == version, PollSeconds: 5})
			return w.Result(), nil
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		err = c.Watch(ctx, func(s Snapshot) error {
			applies++
			if applies == 2 {
				return errors.New("invalid application settings")
			}
			return nil
		}, nil)
		if !errors.Is(err, ErrAccess) || applies != 3 {
			t.Fatal(err, applies, calls)
		}
	})
}
