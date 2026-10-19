package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

var (
	tokenA = strings.Repeat("a", 32)
	tokenB = strings.Repeat("b", 32)
	tokenC = strings.Repeat("c", 32)
	secret = strings.Repeat("s", 32)
)

// validEnv returns the smallest environment that parses.
func validEnv() map[string]string {
	return map[string]string{
		"POSTGRES_DSN": "postgres://localhost:5432/db",
		"ADMIN_TOKEN":  tokenA,
		"JWT_SECRET":   secret,
	}
}

func with(env map[string]string, kv ...string) map[string]string {
	for i := 0; i+1 < len(kv); i += 2 {
		env[kv[i]] = kv[i+1]
	}
	return env
}

func without(env map[string]string, keys ...string) map[string]string {
	for _, k := range keys {
		delete(env, k)
	}
	return env
}

func lookupFrom(env map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := env[k]
		return v, ok
	}
}

// rejectedFor reports whether one single error inside the join is want and starts with "variable:".
func rejectedFor(err error, variable string, want error) bool {
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) {
		return false
	}
	for _, e := range joined.Unwrap() {
		if errors.Is(e, want) && strings.HasPrefix(e.Error(), variable+":") {
			return true
		}
	}
	return false
}

// assertRejected requires env to fail with exactly one error: want, naming variable (B-05).
func assertRejected(t *testing.T, env map[string]string, variable string, want error) {
	t.Helper()
	_, err := parse(lookupFrom(env))
	var joined interface{ Unwrap() []error }
	if !errors.As(err, &joined) || len(joined.Unwrap()) != 1 || !rejectedFor(err, variable, want) {
		t.Fatalf("parse() error = %v, want only %s: %v", err, variable, want)
	}
}

func TestCA_27_1_MissingRequired(t *testing.T) {
	tests := []struct {
		name     string
		env      map[string]string
		variable string
	}{
		{"postgres dsn", without(validEnv(), "POSTGRES_DSN"), "POSTGRES_DSN"},
		{"admin token", without(validEnv(), "ADMIN_TOKEN"), "ADMIN_TOKEN"},
		{"empty admin token", with(validEnv(), "ADMIN_TOKEN", ""), "ADMIN_TOKEN"},
		{"jwt secret and jwks", without(validEnv(), "JWT_SECRET"), "JWT_SECRET or JWT_JWKS_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertRejected(t, tt.env, tt.variable, ErrMissing)
		})
	}
}

func TestCA_27_1_ReportsEveryMissingVariable(t *testing.T) {
	_, err := parse(lookupFrom(map[string]string{}))
	for _, v := range []string{"POSTGRES_DSN", "ADMIN_TOKEN", "JWT_SECRET"} {
		if err == nil || !strings.Contains(err.Error(), v) {
			t.Errorf("parse() error = %v, want it to name %s", err, v)
		}
	}
}

func TestCA_27_2_InvalidFormat(t *testing.T) {
	tests := []struct {
		variable, value string
	}{
		{"PORT", "80a"},
		{"PORT", "0"},
		{"PORT", "65536"},
		{"MAX_BODY_BYTES", "ten"},
		{"MAX_BODY_BYTES", "0"},
		{"REQUEST_DEADLINE_MS", "1.5"},
		{"REQUEST_DEADLINE_MS", "-1"},
		{"OTEL_TRACES_SAMPLER_ARG", "abc"},
		{"OTEL_TRACES_SAMPLER_ARG", "1.5"},
		{"TRUSTED_PROXIES", "10.0.0.0/8,not-a-cidr"},
		{"TRUSTED_PROXIES", "10.0.0.1"},
		{"JWT_JWKS_URL", "idp.example.com/jwks"},
		{"JWT_JWKS_URL", "ftp://idp.example.com/jwks"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", "otel-collector:4318"},
		{"REDIS_ADDR", "redis"},
		{"REDIS_ADDR", "redis:abc"},               // H-04
		{"REDIS_ADDR", "redis:0"},                 // H-04
		{"REDIS_ADDR", ":6379"},                   // H-04
		{"PORT", "9090"},                          // H-14: collides with AdminPort
		{"JWT_JWKS_URL", "https://:443"},          // H-14
		{"REQUEST_DEADLINE_MS", "10000000000000"}, // H-02: overflowed to a negative deadline
		{"REQUEST_DEADLINE_MS", "3600001"},        // H-02
		{"OTEL_TRACES_SAMPLER_ARG", "NaN"},        // H-03
		{"OTEL_TRACES_SAMPLER_ARG", "-0.1"},       // B-09
		{"OTEL_TRACES_SAMPLER_ARG", "-Inf"},       // B-09
		{"REDIS_ADDR", ":65536"},                  // B-09
		{"REDIS_ADDR", "redis:65536"},             // B-09
		{"TRUSTED_PROXIES", "0.0.0.0/0"},          // H-13
		{"TRUSTED_PROXIES", "10.0.0.0/8,::/0"},    // H-13
		{"CORS_ORIGINS", "https://app.example.com/path"},
		{"CORS_ORIGINS", "app.example.com"},
		{"POSTGRES_DSN", "gateway:pw@postgres:5432/gateway"},                // B-08: no scheme
		{"POSTGRES_DSN", "postgres:/u:pw@h/db"},                             // B-08: no host
		{"JWT_JWKS_URL", "https://u:pw@idp.example.com/jwks"},               // B-08
		{"OTEL_EXPORTER_OTLP_ENDPOINT", "https://u:pw@otel-collector:4318"}, // B-08
	}
	for _, tt := range tests {
		t.Run(tt.variable+"="+tt.value, func(t *testing.T) {
			base := validEnv()
			if tt.variable == "JWT_JWKS_URL" {
				base = jwksEnv() // so a missing issuer or audience cannot be what fails
			}
			assertRejected(t, with(base, tt.variable, tt.value), tt.variable, ErrInvalid)
		})
	}
}

// H-18: parse errors name the variable but never echo its value.
func TestCA_27_2_ErrorsDoNotEchoValues(t *testing.T) {
	values := map[string]string{ //nolint:gosec // G101: fake values, the test checks they never leak
		"PORT":                        "leak-port",
		"MAX_BODY_BYTES":              "leak-body",
		"REDIS_ADDR":                  "leak-redis",
		"TRUSTED_PROXIES":             "leak-cidr",
		"CORS_ORIGINS":                "leak.example.com",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "leak-otel:4318",
		"ADMIN_READONLY_TOKEN":        "leak-short-token",
		"REGISTER_TOKEN":              tokenA, // duplicate of ADMIN_TOKEN
		"JWT_SECRET":                  "leak-short-secret",
	}
	env := validEnv()
	for k, v := range values {
		env[k] = v
	}
	_, err := parse(lookupFrom(env))
	if err == nil {
		t.Fatal("parse() error = nil, want an error")
	}
	for k, v := range values {
		if !strings.Contains(err.Error(), k) {
			t.Errorf("parse() error does not name %s", k)
		}
		if strings.Contains(err.Error(), v) {
			t.Errorf("parse() error echoes the value of %s: %q", k, err)
		}
	}
}

// H-18: the edges of each range are accepted.
func TestCA_27_2_ValidBoundsAccepted(t *testing.T) {
	tests := []struct {
		variable, value string
		got             func(Config) any
		want            any
	}{
		{"PORT", "1", func(c Config) any { return c.Port }, 1},
		{"PORT", "65535", func(c Config) any { return c.Port }, 65535},
		{"MAX_BODY_BYTES", "1", func(c Config) any { return c.MaxBodyBytes }, int64(1)},
		{"REQUEST_DEADLINE_MS", "1", func(c Config) any { return c.RequestDeadline }, time.Millisecond},
		{"REQUEST_DEADLINE_MS", "3600000", func(c Config) any { return c.RequestDeadline }, time.Hour},
		{"OTEL_TRACES_SAMPLER_ARG", "0", func(c Config) any { return c.TraceSampleRatio }, 0.0},
		{"OTEL_TRACES_SAMPLER_ARG", "1", func(c Config) any { return c.TraceSampleRatio }, 1.0},
		{"OTEL_EXPORTER_OTLP_ENDPOINT", "http://otel-collector:4318", func(c Config) any { return c.OTLPEndpoint }, "http://otel-collector:4318"}, // B-09
		{"ADMIN_TOKEN", strings.Repeat("x", 32), func(c Config) any { return c.AdminToken }, strings.Repeat("x", 32)},
		{"JWT_SECRET", strings.Repeat("y", 32), func(c Config) any { return string(c.JWTSecret) }, strings.Repeat("y", 32)},
	}
	for _, tt := range tests {
		t.Run(tt.variable+"="+tt.value, func(t *testing.T) {
			cfg, err := parse(lookupFrom(with(validEnv(), tt.variable, tt.value)))
			if err != nil || tt.got(cfg) != tt.want {
				t.Fatalf("parse() = %v, %v; want %v, nil", tt.got(cfg), err, tt.want)
			}
		})
	}
}

func TestCA_27_3_MinimumLength(t *testing.T) {
	short := strings.Repeat("x", 31)
	tests := []struct {
		variable string
		env      map[string]string
	}{
		{"JWT_SECRET", with(validEnv(), "JWT_SECRET", short)},
		{"ADMIN_TOKEN", with(validEnv(), "ADMIN_TOKEN", short)},
		{"ADMIN_READONLY_TOKEN", with(validEnv(), "ADMIN_READONLY_TOKEN", short)},
		{"REGISTER_TOKEN", with(validEnv(), "REGISTER_TOKEN", short)},
	}
	for _, tt := range tests {
		t.Run(tt.variable, func(t *testing.T) {
			assertRejected(t, tt.env, tt.variable, ErrTooShort)
		})
	}
}

// H-06: 16 three-byte runes are 48 bytes but only 16 characters.
func TestCA_27_3_TokensCountCharacters(t *testing.T) {
	assertRejected(t, with(validEnv(), "REGISTER_TOKEN", strings.Repeat("€", 16)), "REGISTER_TOKEN", ErrTooShort)
}

func TestCA_27_3_JWTSecretCountsBytes(t *testing.T) {
	// 11 three-byte runes: 11 characters but 33 bytes.
	env := with(validEnv(), "JWT_SECRET", strings.Repeat("€", 11))
	if _, err := parse(lookupFrom(env)); err != nil {
		t.Fatalf("parse() error = %v, want nil", err)
	}
}

func TestCA_27_3_DuplicateTokens(t *testing.T) {
	tests := []struct {
		variable string
		env      map[string]string
	}{
		{"ADMIN_READONLY_TOKEN", with(validEnv(), "ADMIN_READONLY_TOKEN", tokenA)},
		{"REGISTER_TOKEN", with(validEnv(), "REGISTER_TOKEN", tokenA)},
		{"REGISTER_TOKEN", with(validEnv(), "ADMIN_READONLY_TOKEN", tokenB, "REGISTER_TOKEN", tokenB)},
	}
	for _, tt := range tests {
		t.Run(tt.variable, func(t *testing.T) {
			assertRejected(t, tt.env, tt.variable, ErrDuplicate)
		})
	}
}

// H-10: the HMAC secret must not double as an admin token.
func TestCA_27_3_JWTSecretDistinctFromTokens(t *testing.T) {
	assertRejected(t, with(validEnv(), "JWT_SECRET", tokenA), "JWT_SECRET", ErrDuplicate)
}

// H-14
func TestCA_27_3_TokenWithBlankOrControlChars(t *testing.T) {
	for _, v := range []string{strings.Repeat(" ", 32), tokenB + "\n", tokenB[:16] + " " + tokenB[:16], tokenB + "\x00"} {
		t.Run(strings.ToValidUTF8(v, "?"), func(t *testing.T) {
			assertRejected(t, with(validEnv(), "REGISTER_TOKEN", v), "REGISTER_TOKEN", ErrInvalid)
		})
	}
}

func writeEnvFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// H-01: godotenv quotes the rest of the file in its parse error.
func TestCA_27_5_MalformedDotEnvDoesNotLeakSecrets(t *testing.T) {
	path := writeEnvFile(t, "ADMIN-TOKEN=oops\nJWT_SECRET=TOPSECRET"+secret+"\n")
	_, err := load(path, lookupFrom(nil))
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	if strings.Contains(err.Error(), "TOPSECRET") || strings.Contains(err.Error(), "oops") {
		t.Fatalf("Load() error = %q, leaks file contents", err)
	}
	if !strings.Contains(err.Error(), path) {
		t.Fatalf("Load() error = %q, want it to name %s", err, path)
	}
}

// T-66: an unreadable .env reports the system error, not "malformed".
func TestCA_27_5_UnreadableDotEnvNamesSystemError(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{"directory": dir}
	if os.Getuid() != 0 { // root reads a 0o000 file anyway
		locked := filepath.Join(dir, "locked.env")
		if err := os.WriteFile(locked, []byte("JWT_SECRET=TOPSECRET"+secret+"\n"), 0o000); err != nil {
			t.Fatal(err)
		}
		cases["no permission"] = locked
	}
	for name, path := range cases {
		_, err := load(path, lookupFrom(validEnv()))
		var pathErr *fs.PathError
		if !errors.As(err, &pathErr) || !strings.Contains(err.Error(), path) {
			t.Errorf("%s: Load() error = %v, want a *fs.PathError naming %s", name, err, path)
			continue
		}
		if strings.Contains(err.Error(), "malformed") || strings.Contains(err.Error(), "TOPSECRET") {
			t.Errorf("%s: Load() error = %q, want the system cause without contents", name, err)
		}
	}
}

// H-08: single-quoted values are kept literal, as .env.example tells.
func TestCA_27_5_SingleQuotedSecretKeepsDollar(t *testing.T) {
	const literal = "abcdefgh$HOME_ijklmnopqrstuvwxyz0123456789"
	path := writeEnvFile(t, "POSTGRES_DSN=postgres://x/db\nADMIN_TOKEN="+tokenA+"\nJWT_SECRET='"+literal+"'\n")
	cfg, err := load(path, lookupFrom(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if string(cfg.JWTSecret) != literal {
		t.Fatalf("JWTSecret = %q, want %q", cfg.JWTSecret, literal)
	}
}

// jwksEnv returns the smallest environment that parses with JWKS.
func jwksEnv() map[string]string {
	return with(without(validEnv(), "JWT_SECRET"),
		"JWT_JWKS_URL", "https://idp.example.com/.well-known/jwks.json",
		"JWT_ISSUER", "https://idp.example.com/",
		"JWT_AUDIENCE", "api",
	)
}

func TestCA_27_8_JWKSRequiresHTTPS(t *testing.T) {
	for _, v := range []string{"http://idp.example.com/jwks", "HTTP://idp.example.com/jwks", "ftp://idp.example.com/jwks"} {
		t.Run(v, func(t *testing.T) {
			assertRejected(t, with(jwksEnv(), "JWT_JWKS_URL", v), "JWT_JWKS_URL", ErrInvalid)
		})
	}
}

func TestCA_27_9_JWKSRequiresIssuerAndAudience(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		missing []string
	}{
		{"no issuer", without(jwksEnv(), "JWT_ISSUER"), []string{"JWT_ISSUER"}},
		{"no audience", with(jwksEnv(), "JWT_AUDIENCE", ""), []string{"JWT_AUDIENCE"}},
		{"neither", without(jwksEnv(), "JWT_ISSUER", "JWT_AUDIENCE"), []string{"JWT_ISSUER", "JWT_AUDIENCE"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parse(lookupFrom(tt.env))
			for _, v := range tt.missing {
				if !rejectedFor(err, v, ErrMissing) {
					t.Errorf("parse() error = %v, want %s: %v", err, v, ErrMissing)
				}
			}
		})
	}
}

// With HMAC the claims stay optional (CA-08.6).
func TestCA_27_9_SecretNeedsNoIssuerOrAudience(t *testing.T) {
	if _, err := parse(lookupFrom(validEnv())); err != nil {
		t.Fatalf("parse() error = %v, want nil", err)
	}
}

func TestCA_27_4_JWKSWinsOverSecret(t *testing.T) {
	env := with(jwksEnv(), "JWT_SECRET", secret)
	cfg, err := parse(lookupFrom(env))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if cfg.JWTJWKSURL != "https://idp.example.com/.well-known/jwks.json" {
		t.Errorf("JWTJWKSURL = %q", cfg.JWTJWKSURL)
	}
	if cfg.JWTSecret != nil {
		t.Errorf("JWTSecret = %q, want nil when JWKS is set", cfg.JWTSecret)
	}
}

// H-16: with JWKS the secret is not validated at all, so a bad one cannot block start-up.
func TestCA_27_4_JWKSIgnoresInvalidSecret(t *testing.T) {
	for _, v := range []string{"short", strings.Repeat(" ", 32), tokenA} {
		t.Run(v, func(t *testing.T) {
			cfg, err := parse(lookupFrom(with(jwksEnv(), "JWT_SECRET", v)))
			if err != nil || cfg.JWTSecret != nil {
				t.Fatalf("parse() = %q, %v; want nil secret, nil error", cfg.JWTSecret, err)
			}
		})
	}
}

func TestCA_27_4_JWKSAlone(t *testing.T) {
	if _, err := parse(lookupFrom(jwksEnv())); err != nil {
		t.Fatalf("parse() error = %v, want nil", err)
	}
}

func TestCA_27_5_RealVariablesWinOverDotEnv(t *testing.T) {
	path := writeEnvFile(t, "POSTGRES_DSN=postgres://from-file/db\nADMIN_TOKEN="+tokenA+"\nJWT_SECRET="+secret+"\nPORT=7000\n")

	cfg, err := load(path, lookupFrom(map[string]string{"POSTGRES_DSN": "postgres://from-env/db"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.PostgresDSN != "postgres://from-env/db" {
		t.Errorf("PostgresDSN = %q, want the real variable", cfg.PostgresDSN)
	}
	if cfg.Port != 7000 {
		t.Errorf("Port = %d, want 7000 from .env", cfg.Port)
	}
}

// B-04: an empty real variable counts as unset, so .env (or the default) still applies.
func TestCA_27_5_EmptyRealVariableFallsBackToDotEnv(t *testing.T) {
	path := writeEnvFile(t, "PORT=7000\nJWT_SECRET="+secret+"\n")
	realEnv := with(without(validEnv(), "JWT_SECRET"), "PORT", "", "JWT_SECRET", "")

	cfg, err := load(path, lookupFrom(realEnv))
	if err != nil {
		t.Fatalf("Load() error = %v, want the .env secret to be used", err)
	}
	if cfg.Port != 7000 {
		t.Errorf("Port = %d, want 7000 from .env", cfg.Port)
	}

	cfg, err = load(filepath.Join(t.TempDir(), "absent.env"), lookupFrom(with(validEnv(), "PORT", "")))
	if err != nil || cfg.Port != defaultPort {
		t.Errorf("without .env: Port = %d, err = %v; want %d, nil", cfg.Port, err, defaultPort)
	}
}

// B-09: the public Load reads the process environment, not only the .env file.
func TestCA_27_5_LoadReadsProcessEnv(t *testing.T) {
	for k, v := range with(validEnv(), "PORT", "7001") {
		t.Setenv(k, v)
	}
	cfg, err := Load(filepath.Join(t.TempDir(), "absent.env"))
	if err != nil || cfg.Port != 7001 {
		t.Fatalf("Load() Port = %d, err = %v; want 7001, nil", cfg.Port, err)
	}
}

func TestCA_27_5_MissingDotEnvIsFine(t *testing.T) {
	if _, err := load(filepath.Join(t.TempDir(), "absent.env"), lookupFrom(validEnv())); err != nil {
		t.Fatalf("Load() error = %v, want nil", err)
	}
}

func TestCA_27_6_Defaults(t *testing.T) {
	optional := []string{
		"ADMIN_READONLY_TOKEN", "REGISTER_TOKEN", "JWT_JWKS_URL", "JWT_ISSUER", "JWT_AUDIENCE",
		"PORT", "REDIS_ADDR", "REDIS_PASS", "CORS_ORIGINS", "CORS_ALLOW_HEADERS", "MAX_BODY_BYTES",
		"REQUEST_DEADLINE_MS", "TRUSTED_PROXIES", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_TRACES_SAMPLER_ARG",
	}
	empty := validEnv()
	for _, k := range optional {
		empty[k] = ""
	}
	for name, env := range map[string]map[string]string{"absent": validEnv(), "empty": empty} {
		t.Run(name, func(t *testing.T) { checkDefaults(t, env) })
	}
}

// B-09: every variable reaches its own field.
func TestCA_27_6_NonDefaultValuesReachConfig(t *testing.T) {
	common := map[string]string{
		"POSTGRES_DSN":                "postgres://db.internal:5433/gw",
		"ADMIN_TOKEN":                 tokenA,
		"ADMIN_READONLY_TOKEN":        tokenB,
		"REGISTER_TOKEN":              tokenC,
		"PORT":                        "7002",
		"REDIS_ADDR":                  "redis.internal:6380",
		"REDIS_PASS":                  "redis-pass",
		"CORS_ORIGINS":                "https://a.example.com",
		"CORS_ALLOW_HEADERS":          "X-Tenant-Id",
		"MAX_BODY_BYTES":              "2048",
		"REQUEST_DEADLINE_MS":         "2500",
		"TRUSTED_PROXIES":             "10.0.0.0/8",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "https://otel.example.com:4318",
		"OTEL_TRACES_SAMPLER_ARG":     "0.25",
		"JWT_ISSUER":                  "https://issuer.example.com/",
		"JWT_AUDIENCE":                "audience-api",
	}
	want := Config{
		PostgresDSN:        "postgres://db.internal:5433/gw",
		AdminToken:         tokenA,
		AdminReadonlyToken: tokenB,
		RegisterToken:      tokenC,
		JWTIssuer:          "https://issuer.example.com/",
		JWTAudience:        "audience-api",
		Port:               7002,
		RedisAddr:          "redis.internal:6380",
		RedisPass:          "redis-pass",
		CORSOrigins:        []string{"https://a.example.com"},
		CORSAllowHeaders:   []string{"X-Tenant-Id"},
		MaxBodyBytes:       2048,
		RequestDeadline:    2500 * time.Millisecond,
		TrustedProxies:     []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
		OTLPEndpoint:       "https://otel.example.com:4318",
		TraceSampleRatio:   0.25,
	}
	hmac := want
	hmac.JWTSecret = []byte(secret)
	jwks := want
	jwks.JWTJWKSURL = "https://idp.example.com/jwks"

	tests := map[string]struct {
		env  map[string]string
		want Config
	}{
		"secret": {with(maps.Clone(common), "JWT_SECRET", secret), hmac},
		"jwks":   {with(maps.Clone(common), "JWT_JWKS_URL", jwks.JWTJWKSURL), jwks},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := parse(lookupFrom(tt.env))
			if err != nil {
				t.Fatalf("parse() error = %v", err)
			}
			if !reflect.DeepEqual(plain(got), plain(tt.want)) {
				t.Fatalf("parse() =\n%+v\nwant\n%+v", plain(got), plain(tt.want))
			}
		})
	}
}

func checkDefaults(t *testing.T, env map[string]string) {
	t.Helper()
	cfg, err := parse(lookupFrom(env))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	checks := []struct {
		name      string
		got, want any
	}{
		{"Port", cfg.Port, 8080},
		{"RedisAddr", cfg.RedisAddr, "localhost:6379"},
		{"RedisPass", cfg.RedisPass, ""},
		{"MaxBodyBytes", cfg.MaxBodyBytes, int64(10485760)},
		{"RequestDeadline", cfg.RequestDeadline, 15 * time.Second},
		{"TraceSampleRatio", cfg.TraceSampleRatio, 0.1},
		{"OTLPEndpoint", cfg.OTLPEndpoint, ""},
		{"RegisterToken", cfg.RegisterToken, ""},
		{"AdminReadonlyToken", cfg.AdminReadonlyToken, ""},
		{"JWTIssuer", cfg.JWTIssuer, ""},
		{"JWTAudience", cfg.JWTAudience, ""},
		{"len(CORSOrigins)", len(cfg.CORSOrigins), 0},
		{"len(CORSAllowHeaders)", len(cfg.CORSAllowHeaders), 0},
		{"len(TrustedProxies)", len(cfg.TrustedProxies), 0},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestCA_27_2_ParsesLists(t *testing.T) {
	env := with(validEnv(),
		"CORS_ORIGINS", " https://a.example.com , http://localhost:3000,",
		"CORS_ALLOW_HEADERS", "X-Tenant-Id, X-Other",
		"TRUSTED_PROXIES", "10.1.2.3/8, fd00::/8", // host bits are masked off
	)
	cfg, err := parse(lookupFrom(env))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if got := strings.Join(cfg.CORSOrigins, "|"); got != "https://a.example.com|http://localhost:3000" {
		t.Errorf("CORSOrigins = %q", got)
	}
	if got := strings.Join(cfg.CORSAllowHeaders, "|"); got != "X-Tenant-Id|X-Other" {
		t.Errorf("CORSAllowHeaders = %q", got)
	}
	want := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("fd00::/8")}
	if len(cfg.TrustedProxies) != 2 || cfg.TrustedProxies[0] != want[0] || cfg.TrustedProxies[1] != want[1] {
		t.Errorf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
	}
}

func TestCA_27_6_CORSWildcard(t *testing.T) {
	cfg, err := parse(lookupFrom(with(validEnv(), "CORS_ORIGINS", "*")))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if len(cfg.CORSOrigins) != 1 || cfg.CORSOrigins[0] != "*" {
		t.Errorf("CORSOrigins = %v, want [*]", cfg.CORSOrigins)
	}
}

func TestCA_27_7_EnvExampleListsEveryVariable(t *testing.T) {
	example, err := godotenv.Read("../../.env.example")
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}

	// H-07: some variables are read only on one branch (e.g. JWT_ISSUER with JWKS).
	read := map[string]bool{}
	for _, env := range []map[string]string{{}, validEnv(), jwksEnv()} {
		_, _ = parse(func(k string) (string, bool) {
			read[k] = true
			v, ok := env[k]
			return v, ok
		})
	}
	for k := range read {
		if _, ok := example[k]; !ok {
			t.Errorf(".env.example is missing %s", k)
		}
	}
	composeOnly := map[string]bool{"POSTGRES_PASSWORD": true} // compose builds POSTGRES_DSN from it
	for k := range example {
		if !read[k] && !composeOnly[k] {
			t.Errorf(".env.example lists %s, which config never reads", k)
		}
	}

	for _, k := range []string{"ADMIN_TOKEN", "ADMIN_READONLY_TOKEN", "REGISTER_TOKEN", "JWT_SECRET", "REDIS_PASS", "POSTGRES_PASSWORD"} {
		if example[k] != "" {
			t.Errorf(".env.example %s = %q, want empty (no real secrets)", k, example[k])
		}
	}

	// Filled with the required secrets, the example's values must parse.
	if _, err := parse(lookupFrom(with(example, "ADMIN_TOKEN", tokenA, "JWT_SECRET", secret))); err != nil {
		t.Errorf("parse(.env.example) error = %v", err)
	}
}

// RNF-07: neither formatting nor logging a Config leaks secrets (T-68, H-03).
func TestConfig_DoesNotLeakSecrets(t *testing.T) {
	const (
		redisPass = "redis-pass-xyz"
		dbPass    = "db-pass-xyz"
		sslPass   = "sslpass-xyz"
	)
	env := with(validEnv(),
		"POSTGRES_DSN", "postgres://user:"+dbPass+"@localhost:5432/db?password="+dbPass+"&sslpassword="+sslPass,
		"ADMIN_READONLY_TOKEN", tokenB,
		"REGISTER_TOKEN", tokenC,
		"REDIS_PASS", redisPass)
	cfg, err := parse(lookupFrom(env))
	if err != nil {
		t.Fatal(err)
	}
	// B-09: a []byte prints as numbers or base64, so the text search below cannot see it.
	if got := string(cfg.redacted().JWTSecret); got != hidden {
		t.Errorf("redacted().JWTSecret = %q, want %q", got, hidden)
	}
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("cfg", "config", cfg)
	outs := map[string]string{
		"%+v":  fmt.Sprintf("%+v", cfg),
		"%v":   fmt.Sprintf("%v", cfg),
		"%#v":  fmt.Sprintf("%#v", cfg),
		"%d":   fmt.Sprintf("%d", cfg),
		"%t":   fmt.Sprintf("%t", cfg),
		"%s":   cfg.String(),
		"json": mustJSON(t, cfg),
		"slog": buf.String(),
	}
	for name, out := range outs {
		for _, leak := range []string{tokenA, tokenB, tokenC, secret, redisPass, dbPass, sslPass} {
			if strings.Contains(out, leak) {
				t.Errorf("%s leaks %q: %s", name, leak, out)
			}
		}
		if !strings.Contains(out, "localhost:5432") {
			t.Errorf("%s lost the non-secret part of the DSN: %s", name, out)
		}
	}
}

// B-08: whatever shape a DSN or URL has, the redacted output keeps no credential.
func TestConfig_RedactsCredentialsInEveryURLShape(t *testing.T) {
	const leak = "4242" // digits, so a password that url.Parse takes for a port shows up too
	tests := map[string]Config{
		"DSN without scheme":             {PostgresDSN: "gateway:" + leak + "@postgres:5432/gateway"},
		"DSN with one slash":             {PostgresDSN: "postgres:/u:" + leak + "@h/db"},
		"DSN password with digits and /": {PostgresDSN: "postgres://u:" + leak + "/x@h/db"},
		"DSN password with digits and ?": {PostgresDSN: "postgres://u:" + leak + "?x@h/db"},
		"DSN inline sslkey":              {PostgresDSN: "postgres://h/db?sslinline=true&sslkey=" + leak},
		"DSN userinfo":                   {PostgresDSN: "postgres://u:" + leak + "@h:5432/db"},
		"DSN key=value":                  {PostgresDSN: "host=h user=u password=" + leak + " dbname=db"}, // B-09
		"JWKS query":                     {JWTJWKSURL: "https://idp.example.com/jwks?token=" + leak},
		"JWKS userinfo":                  {JWTJWKSURL: "https://u:" + leak + "@idp.example.com/jwks"},
		"OTLP userinfo and query":        {OTLPEndpoint: "https://u:" + leak + "@otel:4318/v1?key=" + leak},
	}
	for name, cfg := range tests {
		t.Run(name, func(t *testing.T) {
			for _, out := range []string{cfg.String(), fmt.Sprintf("%#v", cfg), mustJSON(t, cfg)} {
				if strings.Contains(out, leak) {
					t.Fatalf("leaks %q: %s", leak, out)
				}
			}
		})
	}
	cfg := Config{PostgresDSN: "postgres://u:" + leak + "@h:5432/db?sslmode=require", OTLPEndpoint: "https://otel:4318/v1?key=" + leak}
	if out := cfg.String(); !strings.Contains(out, "postgres://h:5432/db?[REDACTED]") || !strings.Contains(out, "https://otel:4318/v1?[REDACTED]") {
		t.Fatalf("String() = %s, want scheme, host and path kept", out)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCA_26_5_And_15_1_FixedTimes(t *testing.T) {
	// T-82 (H-40, m6): the grace of RNF-06 and the health check timeout of CA-15.1.
	if ShutdownGrace != 15*time.Second || HealthCheckTimeout != 5*time.Second {
		t.Errorf("ShutdownGrace %v (want 15s), HealthCheckTimeout %v (want 5s)", ShutdownGrace, HealthCheckTimeout)
	}
}
