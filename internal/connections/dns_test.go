package connections

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestDNSRecordScope(t *testing.T) {
	for _, tc := range []struct {
		host, kind, value string
		want              bool
	}{
		{"www.demo.test", "A", "192.0.2.1", true}, {"demo.test", "AAAA", "2001:db8::1", true},
		{"www.demo.test", "CNAME", "another.test", true}, {"demo.test", "CNAME", "another.test", false},
		{"evildemo.test", "A", "192.0.2.1", false}, {"demo.test", "A", "::1", false},
		{"bad.demo.test", "CNAME", "bad.demo.test", false}, {"*.demo.test", "A", "192.0.2.1", false},
	} {
		d := DNSRecord{"demo.test", tc.host, tc.kind, tc.value}
		if d.valid() != tc.want {
			t.Error(tc)
		}
	}
}

func TestAddDNS(t *testing.T) {
	d := DNSRecord{"demo.test", "api.demo.test", "A", "192.0.2.2"}
	for _, provider := range []string{"cloudflare", "tencent"} {
		for _, mode := range []string{"new", "same", "conflict", "denied"} {
			t.Run(provider+"/"+mode, func(t *testing.T) {
				writes := 0
				tr := boundedTransport{transportFunc(func(r *http.Request) (*http.Response, error) {
					if r.Header.Get("Authorization") == "" {
						t.Fatal("missing signature")
					}
					if mode == "denied" {
						return upstream(403, "forbidden"), nil
					}
					recs := "[]"
					if mode == "same" {
						recs = `[{"Name":"api","Type":"A","Content":"192.0.2.2","Value":"192.0.2.2"}]`
					}
					if mode == "conflict" {
						recs = `[{"Name":"api","Type":"CNAME","Content":"other.test","Value":"other.test"}]`
					}
					if provider == "cloudflare" {
						if r.URL.Host != "api.cloudflare.com" {
							t.Fatal("unexpected host")
						}
						if r.URL.Path == "/client/v4/zones" && r.URL.Query().Get("name") == d.Zone {
							return upstream(200, `{"success":true,"result":[{"id":"0123456789abcdef0123456789abcdef","name":"demo.test"}]}`), nil
						}
						if !strings.HasSuffix(r.URL.Path, "/dns_records") {
							t.Fatal("unexpected path")
						}
						if r.Method == "GET" && r.URL.Query().Get("name") == d.Host {
							return upstream(200, `{"success":true,"result":`+recs+`}`), nil
						}
						var body map[string]any
						if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || body["name"] != d.Host || body["content"] != d.Target {
							t.Fatal("bad record")
						}
						writes++
						return upstream(200, `{"success":true,"result":{"id":"created"}}`), nil
					}
					var body map[string]any
					if r.URL.Host != "dnspod.tencentcloudapi.com" || json.NewDecoder(r.Body).Decode(&body) != nil || body["Domain"] != d.Zone {
						t.Fatal("bad zone")
					}
					if r.Header.Get("X-TC-Action") == "DescribeRecordList" && body["Subdomain"] == "api" {
						return upstream(200, `{"Response":{"RequestId":"query","RecordList":`+recs+`}}`), nil
					}
					if r.Header.Get("X-TC-Action") != "CreateRecord" || body["SubDomain"] != "api" || body["Value"] != d.Target {
						t.Fatal("bad record")
					}
					writes++
					return upstream(200, `{"Response":{"RequestId":"new","RecordId":123}}`), nil
				})}
				var state string
				var err error
				if provider == "cloudflare" {
					state, err = d.cloudflare(t.Context(), "token", tr)
				} else {
					state, err = d.dnspod(t.Context(), map[string]string{"accessId": "demo", "secret": "demo"}, tr)
				}
				switch mode {
				case "new":
					if err != nil || state != "created" || writes != 1 {
						t.Errorf("write %s %v %d", state, err, writes)
					}
				case "same":
					if err != nil || state != "exists" || writes != 0 {
						t.Error("not idempotent")
					}
				default:
					if err == nil || writes != 0 {
						t.Error("unexpected write")
					}
				}
			})
		}
	}
}
