package driftprobe

import (
	"strings"
	"testing"
)

func TestListenPorts(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"server { listen 9090; listen [::]:443; listen 80; }", "80,443,9090"},
		{"# listen 22;\nlisten 127.0.0.1:8080; # listen 123;\n listen [::]:443 ssl;", "443,8080"},
		{"listen 65536;\nlisten unix:/tmp/socket;\nlisten $PORT;\nset $x 'listen 123;';", ""},
		{"proxy_pass http://127.0.0.1:9999;\n listen 8443 ssl;", "8443"},
	} {
		if got := ListenPorts([]byte(tc.raw)); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestReadingValidation(t *testing.T) {
	r := Reading{Kind: "nginx", Name: "conf.d/test.conf", Key: "conf.d/test.conf", Actual: Digest(nil), Ports: "80,443"}
	if !r.Valid() {
		t.Fatal("valid file rejected")
	}
	for _, bad := range []string{"65536", "1,1", "8080,80", "0", "80,abc", "80\nsecret"} {
		r.Ports = bad
		if r.Valid() {
			t.Fatal("accepted", bad)
		}
	}
	r = Reading{Kind: "docker", Name: "redis", Key: strings.Repeat("a", 64), Actual: "always"}
	if !r.Valid() {
		t.Fatal("valid Docker item rejected")
	}
	for _, bad := range []string{"always --restart=no", "no\n", "on-failure:0", "on-failure:-5", "foo"} {
		r.Actual = bad
		if r.Valid() {
			t.Fatal("accepted policy", bad)
		}
	}
}
