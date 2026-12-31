package connections

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tcerrors "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	tchttp "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/http"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"

	"solomast/internal/access"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/webspec"
)

// DNSRecord expresses one explicit addition under a registered zone.
type DNSRecord struct {
	Zone, Host, Type, Target string
}

func (d DNSRecord) valid() bool {
	if !webspec.Hostname(d.Zone) || !strings.Contains(d.Zone, ".") || !webspec.Hostname(d.Host) || (d.Host != d.Zone && !strings.HasSuffix(d.Host, "."+d.Zone)) {
		return false
	}
	if _, err := netip.ParseAddr(d.Zone); err == nil {
		return false
	}
	addr, err := netip.ParseAddr(d.Target)
	switch d.Type {
	case "CNAME":
		return err != nil && d.Host != d.Zone && d.Host != d.Target && webspec.Hostname(d.Target) && strings.Contains(d.Target, ".")
	case "A":
		return err == nil && addr.Is4()
	case "AAAA":
		return err == nil && addr.Is6() && !addr.Is4In6() && addr.Zone() == ""
	}
	return false
}

func dnsError() error {
	return apperr.Conflict("HOSTING_DNS", "Check DNS provider permissions, zone and record status before retrying.")
}
func dnsConflict() error {
	return apperr.Conflict("HOSTING_DNS_CONFLICT", "Conflicting record already exists.")
}

// AddDNS rechecks the exact workspace binding before using a credential.
func (s *Service) AddDNS(ctx context.Context, a access.VaultActor, key string, revision int, d DNSRecord) (string, error) {
	if !d.valid() {
		return "", invalid()
	}
	links, err := s.List(ctx, a)
	if err != nil {
		return "", err
	}
	for _, l := range links {
		if l.ID != key {
			continue
		}
		capability := map[string]string{"cloudflare": "zones", "tencent": "dnspod"}[l.Provider]
		if l.Revision != revision || l.Disabled || !valid(l.Settings) || l.ProjectID != "" || l.Environment != "" || capability == "" || !slices.Contains(l.Checks, Check{capability, "ok"}) || !slices.Contains([]string{"cloud", "dns", "dnspod"}, l.Service) {
			return "", dnsError()
		}
		entry, fields, e := s.Vault.ConnectionCredential(ctx, a, l.SecretID, "", "", true)
		if e != nil {
			return "", e
		}
		if entry.Provider != l.Provider || entry.Revision != l.CredentialRevision {
			return "", dnsError()
		}
		op, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		tr := boundedTransport{http.DefaultTransport}
		if l.Provider == "cloudflare" {
			return d.cloudflare(op, fields["token"], tr)
		}
		return d.dnspod(op, fields, tr)
	}
	return "", dnsError()
}

type dnsEntry struct{ Name, Type, Content, Value string }

func (d DNSRecord) existing(entries []dnsEntry) (string, error) {
	same := false
	for _, r := range entries {
		if r.Type != d.Type && r.Type != "CNAME" && d.Type != "CNAME" {
			continue
		}
		val := r.Content
		if val == "" {
			val = r.Value
		}
		if r.Type != d.Type || !strings.EqualFold(strings.TrimSuffix(val, "."), d.Target) {
			a, ea := netip.ParseAddr(val)
			b, eb := netip.ParseAddr(d.Target)
			if ea != nil || eb != nil || r.Type != d.Type || a != b {
				return "", dnsConflict()
			}
		}
		same = true
	}
	if same {
		return "exists", nil
	}
	return "", nil
}

func (d DNSRecord) cloudflare(ctx context.Context, token string, tr boundedTransport) (string, error) {
	client := &http.Client{Timeout: 5 * time.Second, Transport: tr}
	call := func(method, path, body string, output any) bool {
		req, err := http.NewRequestWithContext(ctx, method, "https://api.cloudflare.com/client/v4/zones"+path, strings.NewReader(body))
		if err != nil {
			return false
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		var envelope struct {
			Success bool
			Result  json.RawMessage
			Info    struct {
				Pages int `json:"total_pages"`
			} `json:"result_info"`
		}
		return resp.StatusCode >= 200 && resp.StatusCode < 300 && json.NewDecoder(resp.Body).Decode(&envelope) == nil && envelope.Success && envelope.Info.Pages <= 1 && json.Unmarshal(envelope.Result, output) == nil
	}
	var zones []struct{ ID, Name string }
	if !call("GET", "?name="+url.QueryEscape(d.Zone), "", &zones) || len(zones) != 1 || zones[0].Name != d.Zone || !accountID.MatchString(zones[0].ID) {
		return "", dnsError()
	}
	path := "/" + zones[0].ID + "/dns_records"
	var records []dnsEntry
	if !call("GET", path+"?name="+url.QueryEscape(d.Host), "", &records) || records == nil {
		return "", dnsError()
	}
	if state, err := d.existing(records); state != "" || err != nil {
		return state, err
	}
	raw, _ := json.Marshal(map[string]any{"name": d.Host, "type": d.Type, "content": d.Target, "ttl": 1, "proxied": false})
	var created struct{ ID string }
	if !call("POST", path, string(raw), &created) || created.ID == "" {
		return "", dnsError()
	}
	return "created", nil
}

func (d DNSRecord) dnspod(ctx context.Context, f map[string]string, tr boundedTransport) (string, error) {
	p := profile.NewClientProfile()
	p.HttpProfile.ReqTimeout = 6
	p.HttpProfile.Endpoint = "dnspod.tencentcloudapi.com"
	client := new(common.Client).Init("").WithCredential(common.NewCredential(f["accessId"], f["secret"])).WithProfile(p).WithHttpTransport(tr)
	type result struct {
		Response struct {
			RecordID        int64
			RecordList      []dnsEntry
			RecordCountInfo struct{ TotalCount int }
			RequestID       string
			Error           json.RawMessage
		}
	}
	call := func(action string, params map[string]any) (result, error) {
		req := tchttp.NewCommonRequest("dnspod", "2021-03-23", action)
		req.SetContext(ctx)
		var r result
		if req.SetActionParameters(params) != nil {
			return r, dnsError()
		}
		resp := tchttp.NewCommonResponse()
		if err := client.Send(req, resp); err != nil {
			if e, ok := errors.AsType[*tcerrors.TencentCloudSDKError](err); ok && action == "DescribeRecordList" && e.Code == "ResourceNotFound.NoDataOfRecord" {
				r.Response.RecordList = []dnsEntry{}
				return r, nil
			}
			return r, dnsError()
		}
		if json.Unmarshal(resp.GetBody(), &r) != nil || r.Response.RequestID == "" || len(r.Response.Error) > 0 {
			return r, dnsError()
		}
		return r, nil
	}
	sub := "@"
	if d.Zone != d.Host {
		sub = strings.TrimSuffix(d.Host, "."+d.Zone)
	}
	found, err := call("DescribeRecordList", map[string]any{"Domain": d.Zone, "Subdomain": sub, "Limit": 100})
	records := found.Response.RecordList
	if err != nil || records == nil || found.Response.RecordCountInfo.TotalCount > len(records) {
		return "", dnsError()
	}
	if state, err := d.existing(records); state != "" || err != nil {
		return state, err
	}
	created, err := call("CreateRecord", map[string]any{"Domain": d.Zone, "SubDomain": sub, "RecordType": d.Type, "Value": d.Target, "RecordLine": "默认"})
	if err != nil || created.Response.RecordID == 0 {
		return "", dnsError()
	}
	return "created", nil
}
