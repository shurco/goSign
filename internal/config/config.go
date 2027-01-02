package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"sync"

	"github.com/shurco/firmisto/internal/secrets"
	"github.com/shurco/firmisto/pkg/storage/postgres"
	"github.com/shurco/firmisto/pkg/storage/redis"
)

const envPrefix = "FIRMISTO_"

var (
	cfg   *Config
	cfgMu sync.Mutex
)

// Config is the application configuration (infrastructure only; app settings are in DB).
// All values are read from environment variables with FIRMISTO_ prefix.
type Config struct {
	HTTPAddr string
	// WorkerGRPCAddr is the internal gRPC endpoint of the worker: the worker
	// listens on it, the server dials it. It must never be exposed publicly.
	// The server side also accepts a comma-separated list of addresses or a
	// dns:/// target for load balancing across worker replicas.
	WorkerGRPCAddr string
	// WorkerGRPCToken authenticates server->worker gRPC calls (bearer token).
	// Defaults to JWTSecret so auth is always on.
	WorkerGRPCToken    string
	DevMode            bool
	JWTSecret          string
	SecretKey          [secrets.KeySize]byte // encrypts the secrets in the database
	CORSAllowedOrigins []string
	// TrustedProxies are the proxies that X-Forwarded-For is accepted from. Empty: from nobody.
	TrustedProxies []netip.Prefix
	// AllowedPrivateNets are the internal networks where users may send webhooks. Empty: none.
	AllowedPrivateNets []netip.Prefix
	// AppURL is the public URL of the web app (e.g. https://app.example.com).
	// Used for links that leave the API origin: signing links in emails and in the QR code,
	// the way back from the sign-in provider, the /embed iframe. Never taken from a request:
	// anybody can choose its Host.
	AppURL string
	// SourceURL is where the source code of this build is. The license (AGPL, section 13) asks to
	// offer it to everybody who uses a changed version over a network: its author sets their own.
	SourceURL string
	// The two calls to hosts that nobody has entered, both on unless turned off: the worker
	// downloads the trust lists of Adobe, and the check of a PDF asks the issuers of its
	// certificates whether they are revoked.
	TrustListDownload bool
	RevocationCheck   bool
	Postgres          postgres.Config
	Redis             redis.Config
}

// AppLink joins the configured app URL with a path.
func (c *Config) AppLink(path string) string {
	return c.AppURL + path
}

// Default returns config with default values (used when env vars are not set).
func Default() *Config {
	return &Config{
		TrustListDownload: true,
		RevocationCheck:   true,
		DevMode:           false,
		HTTPAddr:          "0.0.0.0:8088",
		WorkerGRPCAddr:    "127.0.0.1:8089",
		JWTSecret:         "",
		SourceURL:         defaultSourceURL,
		Postgres: postgres.Config{
			URL: "postgres://firmisto:postgresPassword@localhost:5432/firmisto?pool_max_conns=10",
		},
		Redis: redis.Config{
			Address:  "localhost:6379",
			Password: "redisPassword",
		},
	}
}

func getenv(key, defaultVal string) string {
	if v := os.Getenv(envPrefix + key); v != "" {
		return v
	}
	return defaultVal
}

func getenvBool(key string, defaultVal bool) bool {
	v := os.Getenv(envPrefix + key)
	if v == "" {
		return defaultVal
	}
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "yes"
}

func splitCommaNonEmpty(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// defaultDevCORSOrigins covers typical local frontends (Vite, Next, etc.).
var defaultDevCORSOrigins = []string{
	"http://localhost:3000",
	"http://127.0.0.1:3000",
	"http://localhost:5173",
	"http://127.0.0.1:5173",
	"http://localhost:4173",
	"http://127.0.0.1:4173",
	"http://localhost:8080",
	"http://127.0.0.1:8080",
}

// defaultSourceURL is the source code of Firmisto itself.
const defaultSourceURL = "https://github.com/shurco/firmisto"

// defaultDevAppURL is the Vite dev server (bun run dev).
const defaultDevAppURL = "http://localhost:5173"

func isWebAddress(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

// loadAppURL reads the public address of the web app.
func loadAppURL(devMode bool) (string, error) {
	defaultVal := ""
	if devMode {
		defaultVal = defaultDevAppURL
	}
	appURL := strings.TrimRight(getenv("APP_URL", defaultVal), "/")
	if appURL == "" {
		return "", fmt.Errorf("FIRMISTO_APP_URL environment variable is required, for example https://app.example.com")
	}
	if !isWebAddress(appURL) {
		return "", fmt.Errorf("FIRMISTO_APP_URL must be an http or https address like https://app.example.com, got %q", appURL)
	}
	return appURL, nil
}

// loadNets reads addresses and subnets, separated by commas. A subnet of all addresses is
// an error, and why tells the reason.
func loadNets(key, why string) ([]netip.Prefix, error) {
	var nets []netip.Prefix
	for _, value := range splitCommaNonEmpty(getenv(key, "")) {
		subnet, err := netip.ParsePrefix(value)
		if addr, addrErr := netip.ParseAddr(value); addrErr == nil {
			addr = addr.Unmap()
			subnet, err = netip.PrefixFrom(addr, addr.BitLen()), nil
		}
		if err != nil || subnet.Addr().Is4In6() {
			return nil, fmt.Errorf("%s must have addresses and subnets like 192.0.2.7 or 192.0.2.0/24, separated by commas, got %q", envPrefix+key, value)
		}
		if subnet.Bits() == 0 {
			return nil, fmt.Errorf("%s must not have %q: %s", envPrefix+key, value, why)
		}
		nets = append(nets, subnet)
	}
	return nets, nil
}

// loadSecretKey reads the key of the secrets in the database. There is no default, and the server
// does not make a key itself: it would be lost together with the container.
func loadSecretKey() ([secrets.KeySize]byte, error) {
	key, err := base64.StdEncoding.DecodeString(getenv("SECRET_KEY", ""))
	if err != nil || len(key) != secrets.KeySize {
		return [secrets.KeySize]byte{}, errors.New("FIRMISTO_SECRET_KEY environment variable must have 32 bytes in base64. Make a key once with `openssl rand -base64 32` and keep it: the secrets in the database cannot be read without it")
	}
	return [secrets.KeySize]byte(key), nil
}

// Load reads configuration from environment variables and sets global config.
func Load() error {
	config := Default()
	config.HTTPAddr = getenv("HTTP_ADDR", config.HTTPAddr)
	config.WorkerGRPCAddr = getenv("WORKER_GRPC_ADDR", config.WorkerGRPCAddr)
	config.DevMode = getenvBool("DEV_MODE", config.DevMode)
	config.TrustListDownload = getenvBool("TRUST_LIST_DOWNLOAD", config.TrustListDownload)
	config.RevocationCheck = getenvBool("REVOCATION_CHECK", config.RevocationCheck)
	config.Postgres.URL = getenv("POSTGRES_URL", config.Postgres.URL)
	config.Redis.Address = getenv("REDIS_ADDRESS", config.Redis.Address)
	config.Redis.Password = getenv("REDIS_PASSWORD", config.Redis.Password)
	config.JWTSecret = getenv("JWT_SECRET", config.JWTSecret)
	if config.JWTSecret == "" {
		return fmt.Errorf("FIRMISTO_JWT_SECRET environment variable is required")
	}
	secretKey, err := loadSecretKey()
	if err != nil {
		return err
	}
	config.SecretKey = secretKey
	config.WorkerGRPCToken = getenv("WORKER_GRPC_TOKEN", config.JWTSecret)
	appURL, err := loadAppURL(config.DevMode)
	if err != nil {
		return err
	}
	config.AppURL = appURL
	config.SourceURL = getenv("SOURCE_URL", config.SourceURL)
	if !isWebAddress(config.SourceURL) { // it becomes a link on every page
		return fmt.Errorf("FIRMISTO_SOURCE_URL must be an http or https address like %s, got %q", defaultSourceURL, config.SourceURL)
	}
	config.TrustedProxies, err = loadNets("TRUSTED_PROXIES", "it trusts everybody, and every client could forge its address")
	if err != nil {
		return err
	}
	config.AllowedPrivateNets, err = loadNets("ALLOWED_PRIVATE_NETS", "it opens the whole internal network and the server itself to every user")
	if err != nil {
		return err
	}
	if raw := getenv("CORS_ALLOWED_ORIGINS", ""); raw != "" {
		config.CORSAllowedOrigins = splitCommaNonEmpty(raw)
	} else if config.DevMode {
		config.CORSAllowedOrigins = append([]string(nil), defaultDevCORSOrigins...)
	}

	cfgMu.Lock()
	cfg = config
	cfgMu.Unlock()
	return nil
}

// Data returns the loaded config (or default if Load was not called).
func Data() *Config {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if cfg == nil {
		cfg = Default()
	}
	return cfg
}
