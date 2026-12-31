package connections

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func upstream(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestReadProbes(t *testing.T) {
	const account = "0123456789abcdef0123456789abcdef"
	for _, tc := range []struct {
		settings Settings
		want     []Check
	}{
		{Settings{Provider: "tencent", Service: "cloud"}, []Check{{"dnspod", "ok"}, {"cos", "ok"}}},
		{Settings{Provider: "tencent", Service: "cos"}, []Check{{"cos", "ok"}}},
		{Settings{Provider: "tencent", Service: "dnspod"}, []Check{{"dnspod", "ok"}}},
		{Settings{Provider: "cloudflare", Service: "cloud", Target: account}, []Check{{"zones", "ok"}, {"r2", "denied"}}},
		{Settings{Provider: "cloudflare", Service: "dns"}, []Check{{"zones", "ok"}}},
		{Settings{Provider: "cloudflare", Service: "r2", Target: account}, []Check{{"r2", "denied"}}},
		{Settings{Provider: "github", Service: "repos"}, []Check{{"identity", "ok"}}},
	} {
		t.Run(tc.settings.Provider+"/"+tc.settings.Service, func(t *testing.T) {
			rt := transportFunc(func(r *http.Request) (*http.Response, error) {
				auth := r.Header.Get("Authorization")
				if r.URL.Scheme != "https" || auth == "" {
					t.Error("missing HTTPS or authorization")
				}
				if r.URL.Host == "dnspod.tencentcloudapi.com" {
					if r.Method != "POST" || r.Header.Get("X-TC-Action") != "DescribeDomainList" || !strings.HasPrefix(auth, "TC3-HMAC-SHA256") {
						t.Error("unexpected DNSPod request")
					}
					return upstream(200, `{"Response":{"RequestId":"synthetic","DomainList":[]}}`), nil
				}
				if r.Method != "GET" {
					t.Error("unexpected write")
				}
				if r.URL.Host == "service.cos.myqcloud.com" {
					if !strings.Contains(auth, "q-signature=") {
						t.Error("unsigned COS request")
					}
					return upstream(200, `<ListAllMyBucketsResult><Buckets/></ListAllMyBucketsResult>`), nil
				}
				if auth != "Bearer example-token" {
					t.Error("missing token")
				}
				switch r.URL.Host + r.URL.Path {
				case "api.cloudflare.com/client/v4/zones":
					return upstream(200, `{"success":true,"result":[]}`), nil
				case "api.cloudflare.com/client/v4/accounts/" + account + "/r2/buckets":
					return upstream(403, `{}`), nil
				case "api.github.com/user":
					return upstream(200, `{"login":"synthetic"}`), nil
				}
				t.Error("unexpected probe endpoint")
				return upstream(404, ""), nil
			})
			got := probe(t.Context(), tc.settings, map[string]string{"accessId": "example-id", "secret": "example-secret", "token": "example-token"}, rt)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestProbeErrors(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, want string
	}{
		{401, "", "invalid"}, {429, "", "limited"}, {200, `{"error":"bad"}`, "unknown"}, {302, "", "network"}, {200, strings.Repeat(" ", (1<<20)+1), "network"},
	} {
		got := probe(t.Context(), Settings{Provider: "github", Service: "repos"}, nil, transportFunc(func(*http.Request) (*http.Response, error) { return upstream(tc.status, tc.body), nil }))
		if len(got) != 1 || got[0].State != tc.want {
			t.Errorf("status %d: got %+v", tc.status, got)
		}
	}
	probe(t.Context(), Settings{Provider: "cloudflare", Service: "r2", Target: "other/account"}, nil, transportFunc(func(*http.Request) (*http.Response, error) {
		t.Error("accepted invalid account")
		return upstream(200, ""), nil
	}))
}
