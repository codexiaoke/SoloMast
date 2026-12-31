// Package webspec defines validated hosting declarations shared by panel and device.
package webspec

// Route maps a URL prefix to a service independent of the default site handler.
type Route struct {
	Path   string `json:"path"`
	Target string `json:"target"`
	Strip  bool   `json:"strip"`
}

// Spec is the editable public configuration. Private keys travel separately.
type Spec struct {
	Name               string   `json:"name"`
	Kind               string   `json:"kind"`
	DeviceID           string   `json:"deviceId,omitempty"`
	Group              string   `json:"group,omitempty"`
	Note               string   `json:"note,omitempty"`
	Type               string   `json:"type,omitempty"`
	ProjectID          string   `json:"projectId,omitempty"`
	Environment        string   `json:"environment,omitempty"`
	AppID              string   `json:"appId,omitempty"`
	RuntimeID          string   `json:"runtimeId,omitempty"`
	CertificateID      string   `json:"certificateId,omitempty"`
	ParentID           string   `json:"parentId,omitempty"`
	TemplateID         string   `json:"templateId,omitempty"`
	Engine             string   `json:"engine,omitempty"`
	Mode               string   `json:"mode,omitempty"`
	Target             string   `json:"target,omitempty"`
	Directory          string   `json:"directory,omitempty"`
	Index              string   `json:"index,omitempty"`
	Entry              string   `json:"entry,omitempty"`
	Version            string   `json:"version,omitempty"`
	AccountID          string   `json:"accountId,omitempty"`
	AuthorityID        string   `json:"authorityId,omitempty"`
	Validation         string   `json:"validation,omitempty"`
	ValidationDeviceID string   `json:"validationDeviceId,omitempty"`
	DNSZone            string   `json:"dnsZone,omitempty"`
	ConnectionRevision int      `json:"connectionRevision,omitempty"`
	Algorithm          string   `json:"algorithm,omitempty"`
	Issuer             string   `json:"issuer,omitempty"`
	Fingerprint        string   `json:"fingerprint,omitempty"`
	HSTS               bool     `json:"hsts,omitempty"`
	HSTSSubdomains     bool     `json:"hstsSubdomains,omitempty"`
	HTTP3              bool     `json:"http3,omitempty"`
	TLSPolicy          string   `json:"tlsPolicy,omitempty"`
	ACMEEmail          string   `json:"acmeEmail,omitempty"`
	ACMETerms          bool     `json:"acmeTerms,omitempty"`
	AutoRenew          bool     `json:"autoRenew,omitempty"`
	TLS                string   `json:"tls,omitempty"`
	Content            string   `json:"content,omitempty"`
	Format             string   `json:"format,omitempty"`
	Pem                string   `json:"pem,omitempty"`
	Expires            string   `json:"expires,omitempty"`
	Registrar          string   `json:"registrar,omitempty"`
	Provider           string   `json:"provider,omitempty"`
	ConnectionID       string   `json:"connectionId,omitempty"`
	Price              string   `json:"price,omitempty"`
	Currency           string   `json:"currency,omitempty"`
	Allow              string   `json:"allow,omitempty"`
	Origin             string   `json:"origin,omitempty"`
	Username           string   `json:"username,omitempty"`
	Port               int      `json:"port,omitempty"`
	HTTPSPort          int      `json:"httpsPort,omitempty"`
	Timeout            int      `json:"timeout,omitempty"`
	UploadLimitMiB     int      `json:"uploadLimitMiB,omitempty"`
	RateLimit          int      `json:"rateLimit,omitempty"`
	Gzip               bool     `json:"gzip,omitempty"`
	Spa                bool     `json:"spa,omitempty"`
	Ipv6               bool     `json:"ipv6,omitempty"`
	ForceHTTPS         bool     `json:"forceHttps,omitempty"`
	Websocket          bool     `json:"websocket,omitempty"`
	Permanent          bool     `json:"permanent,omitempty"`
	Hosts              []string `json:"hosts,omitempty"`
	Backends           []string `json:"backends,omitempty"`
	Args               []string `json:"args,omitempty"`
	Routes             []Route  `json:"routes,omitempty"`
}
