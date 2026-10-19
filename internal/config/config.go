package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/joho/godotenv"
)

// Fixed values from the source spec §10. Tests shorten them through
// constructor options, never through the environment (S-01).
const (
	AdminPort                   = 9090
	HealthPollInterval          = 30 * time.Second
	HealthCheckTimeout          = 5 * time.Second
	APIKeyCacheTTL              = 60 * time.Second
	RateLimitWindow             = 60 * time.Second
	CORSMaxAge                  = 3600 * time.Second
	ShutdownGrace               = 15 * time.Second
	PublicReadTimeout           = 10 * time.Second // CA-26.7
	PublicWriteTimeout          = 60 * time.Second
	PublicIdleTimeout           = 120 * time.Second
	MaxPathBytes                = 8192     // longer raw paths are 414 before the lookup (CA-07.4, S-38)
	PublicMaxHeaderBytes        = 64 << 10 // request line and headers of the public port; net/http reads up to ~8 KiB more before its 431 (CA-07.5)
	AdminReadTimeout            = 5 * time.Second
	UpstreamMaxIdleConns        = 200
	UpstreamMaxIdleConnsPerHost = 20
	UpstreamIdleConnTimeout     = 90 * time.Second
	// The Postgres pool: query connections plus one each for the LISTEN of tables and health, which
	// hold theirs for good (H-41). With 12 per instance, max_connections 100 fits 8 replicas.
	PostgresQueryConns    = 10
	PostgresListenConns   = 2
	LastUsedFlushInterval = 15 * time.Second // API key uses are written in one UPDATE per interval (CA-09.5)
)

const (
	minTokenChars   = 32
	minSecretBytes  = 32
	defaultPort     = 8080
	defaultRedis    = "localhost:6379"
	defaultMaxBody  = 10 << 20
	defaultDeadline = 15000 * time.Millisecond
	maxDeadline     = time.Hour // keeps the ms→Duration conversion far from overflow
	defaultSampling = 0.1
)

// Sentinel errors; every returned error also names the variable.
var (
	ErrMissing   = errors.New("missing required variable")
	ErrInvalid   = errors.New("invalid value")
	ErrTooShort  = errors.New("value too short")
	ErrDuplicate = errors.New("token reused from another variable")
)

// Config is the validated process configuration.
type Config struct {
	PostgresDSN        string
	AdminToken         string
	AdminReadonlyToken string // empty = role disabled
	RegisterToken      string // empty = role disabled

	JWTSecret   []byte // nil when JWTJWKSURL is set (CA-27.4)
	JWTJWKSURL  string
	JWTIssuer   string
	JWTAudience string

	Port      int
	RedisAddr string
	RedisPass string

	CORSOrigins      []string // "*" = any origin, without credentials
	CORSAllowHeaders []string
	MaxBodyBytes     int64
	RequestDeadline  time.Duration
	TrustedProxies   []netip.Prefix

	OTLPEndpoint     string // empty = tracing disabled
	TraceSampleRatio float64
}

// plain has Config's fields but not its methods, so formatting it cannot recurse into String.
type plain Config

// redacted returns a copy that is safe to print: secrets replaced, URL credentials hidden.
func (c Config) redacted() plain {
	mask := func(s string) string {
		if s == "" {
			return ""
		}
		return hidden
	}
	c.AdminToken = mask(c.AdminToken)
	c.AdminReadonlyToken = mask(c.AdminReadonlyToken)
	c.RegisterToken = mask(c.RegisterToken)
	c.RedisPass = mask(c.RedisPass)
	if len(c.JWTSecret) > 0 {
		c.JWTSecret = []byte(hidden)
	}
	dsn := c.PostgresDSN
	c.PostgresDSN = hidden // key=value DSNs and odd URLs: hide it all
	// An unescaped password with digits, '/' or '?' moves into the port, path or query (H-03).
	if u, ok := parseURL(dsn, "postgres", "postgresql"); ok &&
		!strings.ContainsAny(strings.TrimPrefix(u.Path, "/"), "/@") && !strings.Contains(u.RawQuery+u.Fragment, "@") {
		c.PostgresDSN = hostAndPath(dsn)
	}
	c.JWTJWKSURL = hostAndPath(c.JWTJWKSURL)
	c.OTLPEndpoint = hostAndPath(c.OTLPEndpoint)
	return plain(c)
}

const hidden = "[REDACTED]"

// hostAndPath keeps scheme, host and path; userinfo, query and fragment may hold credentials.
func hostAndPath(s string) string {
	u, err := url.Parse(s)
	switch {
	case s == "":
		return ""
	case err != nil || u.Opaque != "":
		return hidden
	}
	out := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path, RawPath: u.RawPath}).String()
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		out += "?" + hidden
	}
	return out
}

// String implements fmt.Stringer; Format and LogValue print the same.
func (c Config) String() string { return fmt.Sprintf("%+v", c.redacted()) }

// Format implements fmt.Formatter so no verb (%v, %#v, %d, %t…) prints secrets (RNF-07).
func (c Config) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, c.String()) }

// MarshalJSON keeps secrets out of json.Marshal too (RNF-07).
func (c Config) MarshalJSON() ([]byte, error) { return json.Marshal(c.redacted()) }

// LogValue implements slog.LogValuer so logging a Config never prints secrets (RNF-07).
func (c Config) LogValue() slog.Value { return slog.AnyValue(c.redacted()) }

// Load reads envFile (if it exists) and the process environment, where real
// variables win (CA-27.5), and validates the result.
func Load(envFile string) (Config, error) {
	return load(envFile, os.LookupEnv)
}

// load takes the environment lookup so tests do not depend on the machine's.
func load(envFile string, lookupEnv func(string) (string, bool)) (Config, error) {
	fileEnv, err := godotenv.Read(envFile)
	var pathErr *fs.PathError
	switch {
	case err == nil || errors.Is(err, fs.ErrNotExist):
	case errors.As(err, &pathErr):
		// Open or read failure (permissions, a directory): path and cause, no contents.
		return Config{}, fmt.Errorf("config: %w", err)
	default:
		// godotenv quotes the rest of the file in its error, secrets included.
		return Config{}, fmt.Errorf("read %s: %w: malformed file (details hidden to avoid leaking values)", envFile, ErrInvalid)
	}
	return parse(func(k string) (string, bool) {
		// Empty counts as unset, as everywhere else in parse (B-04).
		if v, ok := lookupEnv(k); ok && v != "" {
			return v, true
		}
		v, ok := fileEnv[k]
		return v, ok
	})
}

func parse(lookup func(string) (string, bool)) (Config, error) {
	r := reader{lookup: lookup}
	c := Config{
		PostgresDSN:        r.dsn("POSTGRES_DSN"),
		AdminToken:         r.token("ADMIN_TOKEN", true),
		AdminReadonlyToken: r.token("ADMIN_READONLY_TOKEN", false),
		RegisterToken:      r.token("REGISTER_TOKEN", false),
		JWTJWKSURL:         r.webURL("JWT_JWKS_URL", "https"),
		JWTIssuer:          r.get("JWT_ISSUER"),
		JWTAudience:        r.get("JWT_AUDIENCE"),
		Port:               r.port("PORT"),
		RedisAddr:          r.hostPort("REDIS_ADDR", defaultRedis),
		RedisPass:          r.get("REDIS_PASS"),
		CORSOrigins:        r.origins("CORS_ORIGINS"),
		CORSAllowHeaders:   list(r.get("CORS_ALLOW_HEADERS")),
		MaxBodyBytes:       r.positiveInt("MAX_BODY_BYTES", defaultMaxBody, math.MaxInt64),
		RequestDeadline:    time.Duration(r.positiveInt("REQUEST_DEADLINE_MS", defaultDeadline.Milliseconds(), maxDeadline.Milliseconds())) * time.Millisecond,
		TrustedProxies:     r.prefixes("TRUSTED_PROXIES"),
		OTLPEndpoint:       r.webURL("OTEL_EXPORTER_OTLP_ENDPOINT", "http", "https"),
		TraceSampleRatio:   r.ratio("OTEL_TRACES_SAMPLER_ARG", defaultSampling),
	}

	secret := r.get("JWT_SECRET")
	switch {
	case c.JWTJWKSURL != "":
		// JWKS wins; the secret is ignored (CA-27.4). A shared IdP signs tokens
		// for other apps too, so iss and aud must be pinned (CA-27.9).
		for _, name := range []string{"JWT_ISSUER", "JWT_AUDIENCE"} {
			if r.get(name) == "" {
				r.fail(name, ErrMissing, "must be set when JWT_JWKS_URL is")
			}
		}
	case secret == "":
		r.fail("JWT_SECRET or JWT_JWKS_URL", ErrMissing, "set one of them")
	case len(secret) < minSecretBytes:
		r.fail("JWT_SECRET", ErrTooShort, fmt.Sprintf("needs at least %d bytes", minSecretBytes))
	default:
		c.JWTSecret = []byte(secret)
	}

	r.distinct(
		[2]string{"ADMIN_TOKEN", c.AdminToken},
		[2]string{"ADMIN_READONLY_TOKEN", c.AdminReadonlyToken},
		[2]string{"REGISTER_TOKEN", c.RegisterToken},
		[2]string{"JWT_SECRET", string(c.JWTSecret)},
	)

	if err := errors.Join(r.errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

// reader collects every validation error so one start-up shows them all.
type reader struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (r *reader) fail(name string, sentinel error, detail string) {
	r.errs = append(r.errs, fmt.Errorf("%s: %w: %s", name, sentinel, detail))
}

func (r *reader) get(name string) string {
	v, _ := r.lookup(name)
	return v
}

func (r *reader) required(name string) string {
	v := r.get(name)
	if v == "" {
		r.fail(name, ErrMissing, "must be set")
	}
	return v
}

func (r *reader) token(name string, required bool) string {
	v := r.get(name)
	switch {
	case v == "" && required:
		r.fail(name, ErrMissing, "must be set")
	case v != "" && len([]rune(v)) < minTokenChars:
		r.fail(name, ErrTooShort, fmt.Sprintf("needs at least %d characters", minTokenChars))
	case strings.ContainsFunc(v, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }):
		r.fail(name, ErrInvalid, "must not contain blanks or control characters")
	}
	return v
}

func (r *reader) distinct(tokens ...[2]string) {
	seen := map[string]string{}
	for _, t := range tokens {
		name, value := t[0], t[1]
		if value == "" {
			continue
		}
		if other, ok := seen[value]; ok {
			r.fail(name, ErrDuplicate, "must differ from "+other)
			continue
		}
		seen[value] = name
	}
}

func (r *reader) port(name string) int {
	v := r.get(name)
	if v == "" {
		return defaultPort
	}
	p, err := strconv.Atoi(v)
	if err != nil || p < 1 || p > 65535 {
		r.fail(name, ErrInvalid, "must be an integer between 1 and 65535")
		return 0
	}
	if p == AdminPort {
		r.fail(name, ErrInvalid, fmt.Sprintf("must differ from the admin port %d", AdminPort))
		return 0
	}
	return p
}

func (r *reader) positiveInt(name string, def, maxValue int64) int64 {
	v := r.get(name)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 || n > maxValue {
		r.fail(name, ErrInvalid, fmt.Sprintf("must be an integer between 1 and %d", maxValue))
		return 0
	}
	return n
}

func (r *reader) ratio(name string, def float64) float64 {
	v := r.get(name)
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || !(f >= 0 && f <= 1) { // also rejects NaN
		r.fail(name, ErrInvalid, "must be a number between 0 and 1")
		return 0
	}
	return f
}

func (r *reader) hostPort(name, def string) string {
	v := r.get(name)
	if v == "" {
		return def
	}
	host, port, err := net.SplitHostPort(v)
	if p, perr := strconv.Atoi(port); err != nil || host == "" || perr != nil || p < 1 || p > 65535 {
		r.fail(name, ErrInvalid, "must be host:port with a port between 1 and 65535")
	}
	return v
}

// dsn accepts key=value DSNs and postgres(ql):// URLs with a host; any other URL
// (a missing scheme or slash) would reach pgx and the logs half-parsed (H-03).
func (r *reader) dsn(name string) string {
	v := r.required(name)
	// A URL has its scheme's ':' before any '=' or blank; a key=value DSN does not.
	if i := strings.IndexAny(v, ":= "); i >= 0 && v[i] == ':' {
		if _, ok := parseURL(v, "postgres", "postgresql"); !ok {
			r.fail(name, ErrInvalid, "must be key=value or a postgres:// URL with a host")
		}
	}
	return v
}

// webURL with only "https" keeps keys fetched over the network away from tampering (CA-27.8).
func (r *reader) webURL(name string, schemes ...string) string {
	v := r.get(name)
	if _, ok := parseWebURL(v, schemes...); v != "" && !ok {
		r.fail(name, ErrInvalid, "must be an absolute "+strings.Join(schemes, " or ")+" URL")
	}
	return v
}

func (r *reader) origins(name string) []string {
	origins := list(r.get(name))
	for _, o := range origins {
		if o == "*" {
			continue
		}
		u, ok := parseWebURL(o, "http", "https")
		if !ok || u.Path != "" || u.RawQuery != "" {
			r.fail(name, ErrInvalid, "each origin must be * or scheme://host[:port]")
			break
		}
	}
	return origins
}

func (r *reader) prefixes(name string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range list(r.get(name)) {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			r.fail(name, ErrInvalid, "each entry must be a CIDR such as 10.0.0.0/8")
			return nil
		}
		if p.Bits() == 0 {
			r.fail(name, ErrInvalid, "a /0 prefix would trust any client's X-Forwarded-For")
			return nil
		}
		out = append(out, p.Masked())
	}
	return out
}

func parseURL(s string, schemes ...string) (*url.URL, bool) {
	u, err := url.Parse(s)
	return u, err == nil && slices.Contains(schemes, u.Scheme) && u.Hostname() != ""
}

// parseWebURL rejects userinfo: credentials go in headers, never in a URL that gets logged (H-06).
func parseWebURL(s string, schemes ...string) (*url.URL, bool) {
	u, ok := parseURL(s, schemes...)
	return u, ok && u.User == nil
}

// list splits a comma-separated value, trimming blanks and dropping empties.
func list(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
