package config

type Gin struct {
	ApiAddr       string `mapstructure:"api-addr"`
	AdminAddr     string `mapstructure:"admin-addr"`
	Mode          string
	ResourcesPath string `mapstructure:"resources-path"`
	TrustProxy    string `mapstructure:"trust-proxy"`
}

// TrustProxyNone as gin.trust-proxy trusts no proxy: the client IP is always
// the TCP peer and X-Forwarded-For / X-Real-IP are ignored.
const TrustProxyNone = "none"

// DefaultTrustProxy is used when gin.trust-proxy is empty: forwarding headers
// are honoured only from loopback and private networks (e.g. a reverse proxy
// or the admin UI container on the same docker network), never from public
// addresses.
const DefaultTrustProxy = DefaultShareQueryAllow
