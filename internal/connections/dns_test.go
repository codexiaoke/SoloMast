package connections

import (
	"context"
	"encoding/json"
	"net/http"
	"solomast/internal/platform/webspec"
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
					state, err = d.cloudflare(t.Context(), "token", tr, "")
				} else {
					state, err = d.dnspod(t.Context(), map[string]string{"accessId": "demo", "secret": "demo"}, tr, "")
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

func TestACMERecordCleanup(t *testing.T) {
	v := webspec.Spec{Hosts: []string{"demo.test", "*.demo.test"}, DNSZone: "demo.test"}
	first, second := strings.Repeat("a", 43), strings.Repeat("b", 43)
	d := DNSRecord{Zone: v.DNSZone, Host: "_acme-challenge.demo.test", Type: "TXT", Target: first}
	if state, err := d.existing([]dnsEntry{{Type: "TXT", Content: second}}); err != nil || state != "" {
		t.Fatal("unrelated TXT rejected")
	}
	var deleted int
	cleanup, err := stageTXT(t.Context(), v, []webspec.HTTPProof{{Host: "demo.test", Value: first}, {Host: "demo.test", Value: second}, {Host: "other.test", Value: first}}, func(_ context.Context, entry DNSRecord, id string) (string, error) {
		if entry.Host != d.Host || entry.Type != "TXT" {
			t.Fatal("invalid record")
		}
		if id != "" {
			if id != "owned" || entry.Target != second {
				t.Fatal("deleted a pre-existing record")
			}
			deleted++
			return "deleted", nil
		}
		if entry.Target == first {
			return "exists", nil
		}
		return "owned", nil
	})
	if err == nil || cleanup() != nil || deleted != 1 {
		t.Fatal("failed to clean up after partial write")
	}
}

func TestACMEProviderLifecycle(t *testing.T) {
	const cfID = "abcd1234abcd1234abcd1234abcd1234"
	const zoneID = "1234abcd1234abcd1234abcd1234abcd"
	d := DNSRecord{Zone: "demo.test", Host: "_acme-challenge.demo.test", Type: "TXT", Target: strings.Repeat("x", 43)}
	for _, provider := range []string{"cloudflare", "tencent"} {
		t.Run(provider, func(t *testing.T) {
			writes, deletes := 0, 0
			tr := boundedTransport{transportFunc(func(req *http.Request) (*http.Response, error) {
				if req.Header.Get("Authorization") == "" {
					t.Fatal("missing provider authorization")
				}
				var body map[string]any
				if req.Method == "POST" && json.NewDecoder(req.Body).Decode(&body) != nil {
					t.Fatal("bad payload")
				}
				if provider == "cloudflare" {
					if req.URL.Host != "api.cloudflare.com" {
						t.Fatal("unexpected provider")
					}
					path := "/client/v4/zones/" + zoneID + "/dns_records"
					switch {
					case req.Method == "GET" && req.URL.Path == "/client/v4/zones" && req.URL.Query().Get("name") == d.Zone:
						return upstream(200, `{"success":true,"result":[{"name":"demo.test","id":"`+zoneID+`"}]}`), nil
					case req.Method == "GET" && req.URL.Path == path && req.URL.Query().Get("name") == d.Host:
						return upstream(200, `{"success":true,"result":[{"type":"TXT","content":"unrelated"}]}`), nil
					case req.Method == "POST" && req.URL.Path == path && body["type"] == "TXT" && body["name"] == d.Host && body["content"] == d.Target:
						writes++
					case req.Method == "DELETE" && req.URL.Path == path+"/"+cfID:
						deletes++
					default:
						t.Fatal("unexpected Cloudflare record mutation")
					}
					return upstream(200, `{"success":true,"result":{"id":"`+cfID+`"}}`), nil
				}
				if req.URL.Host != "dnspod.tencentcloudapi.com" || body["Domain"] != d.Zone {
					t.Fatal("unexpected DNSPod zone")
				}
				switch req.Header.Get("X-TC-Action") {
				case "DescribeRecordList":
					if body["Subdomain"] != "_acme-challenge" {
						t.Fatal("queried wrong name")
					}
					return upstream(200, `{"Response":{"RequestId":"query","RecordList":[{"Type":"TXT","Value":"unrelated"}]}}`), nil
				case "CreateRecord":
					if body["SubDomain"] != "_acme-challenge" || body["RecordType"] != "TXT" || body["Value"] != d.Target {
						t.Fatal("wrong TXT record")
					}
					writes++
				case "DeleteRecord":
					if body["RecordId"] != float64(321) {
						t.Fatal("wrong record deleted")
					}
					deletes++
				default:
					t.Fatal("unexpected DNSPod operation")
				}
				return upstream(200, `{"Response":{"RequestId":"ok","RecordId":321}}`), nil
			})}
			write := func(remove string) (string, error) {
				if provider == "cloudflare" {
					return d.cloudflare(t.Context(), "demo", tr, remove)
				}
				return d.dnspod(t.Context(), map[string]string{"accessId": "demo", "secret": "demo"}, tr, remove)
			}
			id, err := write("")
			if err != nil || id == "" {
				t.Fatalf("create: %v", err)
			}
			if _, err = write(id); err != nil || writes != 1 || deletes != 1 {
				t.Fatalf("cleanup: %v, writes=%d deletes=%d", err, writes, deletes)
			}
		})
	}
}
