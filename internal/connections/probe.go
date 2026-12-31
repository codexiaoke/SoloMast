package connections

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	tcerrors "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/errors"
	tchttp "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/http"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	cos "github.com/tencentyun/cos-go-sdk-v5"
)

// ReadProbe permits only fixed upstream hosts and read-only operations.
func ReadProbe(ctx context.Context, s Settings, f map[string]string) []Check {
	return probe(ctx, s, f, http.DefaultTransport)
}

type boundedTransport struct{ next http.RoundTripper }

func (b boundedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// SDK-owned clients must obey the same origin, redirect and body policy.
	switch req.URL.Host {
	case "dnspod.tencentcloudapi.com", "service.cos.myqcloud.com", "api.github.com", "api.cloudflare.com":
	default:
		return nil, errors.New("unknown service")
	}
	if req.URL.Scheme != "https" {
		return nil, errors.New("invalid scheme")
	}
	resp, err := b.next.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, errors.New("unexpected redirect")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(body) > 1<<20 {
		return nil, errors.New("invalid response size")
	}
	clone := *resp
	clone.Body = io.NopCloser(bytes.NewReader(body))
	return &clone, nil
}

func probe(ctx context.Context, s Settings, f map[string]string, rt http.RoundTripper) []Check {
	if !valid(s) {
		return []Check{{"account", "unknown"}}
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	tr := boundedTransport{rt}
	client := &http.Client{Transport: tr, Timeout: 6 * time.Second}
	read := func(address string) string {
		req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
		if err != nil {
			return "unknown"
		}
		if s.Provider == "tencent" {
			cos.AddAuthorizationHeader(f["accessId"], f["secret"], "", req, cos.NewAuthTime(5*time.Minute))
		} else {
			req.Header.Set("Authorization", "Bearer "+f["token"])
		}
		resp, err := client.Do(req)
		if err != nil {
			return "network"
		}
		defer func() { _ = resp.Body.Close() }()
		switch resp.StatusCode {
		case 401:
			return "invalid"
		case 403:
			return "denied"
		case 429:
			return "limited"
		case 200:
		default:
			return "unknown"
		}
		if s.Provider == "tencent" {
			var b struct {
				XMLName xml.Name `xml:"ListAllMyBucketsResult"`
			}
			if xml.NewDecoder(resp.Body).Decode(&b) == nil {
				return "ok"
			}
			return "unknown"
		}
		var result struct {
			Success bool
			Login   string
		}
		if json.NewDecoder(resp.Body).Decode(&result) != nil {
			return "unknown"
		}
		if s.Provider == "github" && result.Login != "" || s.Provider == "cloudflare" && result.Success {
			return "ok"
		}
		return "unknown"
	}
	out := []Check{}
	if s.Provider == "github" {
		return []Check{{"identity", read("https://api.github.com/user")}}
	}
	if s.Provider == "cloudflare" {
		if s.Service != "r2" {
			out = append(out, Check{"zones", read("https://api.cloudflare.com/client/v4/zones?per_page=5")})
		}
		if s.Service != "dns" {
			out = append(out, Check{"r2", read("https://api.cloudflare.com/client/v4/accounts/" + s.Target + "/r2/buckets")})
		}
	} else {
		if s.Service != "cos" {
			out = append(out, Check{"dnspod", dnspod(ctx, tr, f)})
		}
		if s.Service != "dnspod" {
			out = append(out, Check{"cos", read("https://service.cos.myqcloud.com/")})
		}
	}
	return out
}

func dnspod(ctx context.Context, tr boundedTransport, f map[string]string) string {
	p := profile.NewClientProfile()
	p.HttpProfile.ReqTimeout = 6
	p.HttpProfile.Endpoint = "dnspod.tencentcloudapi.com"
	client := new(common.Client).Init("").WithCredential(common.NewCredential(f["accessId"], f["secret"])).WithProfile(p).WithHttpTransport(tr)
	req := tchttp.NewCommonRequest("dnspod", "2021-03-23", "DescribeDomainList")
	req.SetContext(ctx)
	if req.SetActionParameters(map[string]any{"Limit": 1}) != nil {
		return "unknown"
	}
	res := tchttp.NewCommonResponse()
	if err := client.Send(req, res); err != nil {
		if e, ok := errors.AsType[*tcerrors.TencentCloudSDKError](err); ok {
			switch {
			case strings.HasPrefix(e.Code, "AuthFailure"):
				return "invalid"
			case strings.HasPrefix(e.Code, "UnauthorizedOperation"):
				return "denied"
			case strings.HasPrefix(e.Code, "RequestLimitExceeded"):
				return "limited"
			}
		}
		return "unknown"
	}
	var data struct {
		Response struct {
			RequestID string
			Error     json.RawMessage
		}
	}
	if json.Unmarshal(res.GetBody(), &data) != nil || data.Response.RequestID == "" || len(data.Response.Error) > 0 {
		return "unknown"
	}
	return "ok"
}
