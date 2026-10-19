package catalog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/deivi/api-gateway/internal/audit"
	"github.com/deivi/api-gateway/internal/platform/db"
)

// ErrInvalid marks a validation failure; the admin layer maps it to 400 (CA-16.2, CA-16.4).
var ErrInvalid = errors.New("invalid input")

type validationError string

func (e validationError) Error() string        { return string(e) }
func (e validationError) Is(target error) bool { return target == ErrInvalid }

// ErrForbidden marks what the register token may not do to a service (RN-28); the admin layer maps it to 403.
var ErrForbidden = errors.New("forbidden")

type forbiddenError string

const errUpstreamChange = forbiddenError("upstream_url change needs admin")

func (e forbiddenError) Error() string        { return "forbidden: " + string(e) }
func (e forbiddenError) Is(target error) bool { return target == ErrForbidden }

// maxCooldownSeconds caps cb_cooldown_seconds, so a mistake cannot keep a breaker open for years (CA-16.4).
const maxCooldownSeconds = 3600

const (
	// AdminActor is the audit actor of ADMIN_TOKEN (RN-06), the only one without the limits of RN-28; the admin
	// package names its role with it, so renaming one cannot silently lift or impose the limits (H-66).
	AdminActor        = "admin"
	deactivatedManual = "manual" // deactivated_by of an admin's deactivation (RN-07)
)

// RegisterInput is the body of POST /gateway/register. Pointers distinguish "not sent" from zero:
// a re-register only updates what was sent (CA-16.5).
type RegisterInput struct {
	Name                string  `json:"name"`
	UpstreamURL         string  `json:"upstream_url"`
	Version             *string `json:"version"`
	PublicPrefix        *string `json:"public_prefix"`
	HealthPath          *string `json:"health_path"`
	APIVersion          *string `json:"api_version"`
	CBMaxFailures       *int    `json:"cb_max_failures"`
	CBCooldownSeconds   *int    `json:"cb_cooldown_seconds"`
	HealthFailThreshold *int    `json:"health_fail_threshold"`
	InitialWeight       *int    `json:"initial_weight"`
	AutoDiscover        *bool   `json:"auto_discover"` // absent = true
}

// RegisterResult carries N of CA-16.1, the config version this write produced, its audit row and the
// spec operations skipped because a manual route has them (CA-17.9), for the caller to log.
type RegisterResult struct {
	Routes   int
	Version  int64
	AuditID  string
	Warnings []string
}

func (in *RegisterInput) validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.UpstreamURL = strings.TrimRight(strings.TrimSpace(in.UpstreamURL), "/") // one spelling per upstream (H-66)
	if in.Name == "" || in.UpstreamURL == "" {
		return validationError("name and upstream_url are required")
	}
	if !validUpstreamURL(in.UpstreamURL) {
		return validationError("invalid upstream_url")
	}
	for field, v := range map[string]*string{
		"name": &in.Name, "version": in.Version, "api_version": in.APIVersion, "public_prefix": in.PublicPrefix,
	} {
		if v != nil && hasNUL(*v) { // T-79: text columns refuse NUL
			return validationError("invalid " + field)
		}
	}
	if p := in.PublicPrefix; p != nil {
		if !strings.HasPrefix(*p, "/") || !cleanSegments(*p) || strings.ContainsAny(*p, "{}") { // C-08
			return validationError("invalid public_prefix")
		}
		*p = strings.TrimSuffix(*p, "/")
	}
	if h := in.HealthPath; h != nil && !validHealthPath(*h) {
		return validationError("invalid health_path")
	}
	for field, v := range map[string]*int{
		"cb_max_failures": in.CBMaxFailures, "cb_cooldown_seconds": in.CBCooldownSeconds,
		"health_fail_threshold": in.HealthFailThreshold,
	} {
		if v != nil && (*v < 0 || *v > math.MaxInt32) { // int4 columns (T-79)
			return validationError("invalid " + field)
		}
	}
	if c := in.CBCooldownSeconds; c != nil && *c > maxCooldownSeconds {
		return validationError("invalid cb_cooldown_seconds")
	}
	if w := in.InitialWeight; w != nil && (*w < 0 || *w > 100) {
		return validationError("invalid initial_weight")
	}
	return nil
}

// validUpstreamURL accepts http or https with a host and no userinfo, query or fragment: the URL is
// copied to routes and to audit_log, which must hold no secrets (RNF-07). ContainsAny also catches the
// empty "?" and "#" that url.Parse drops.
func validUpstreamURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil &&
		!strings.ContainsAny(s, "?#")
}

// validHealthPath keeps the poller's GET <instance><health_path> on the instance (B-26): a leading "/"
// and none of the characters that would start userinfo, a query or a fragment, or break the request.
// It must also be clean and validly escaped, so the URL url.JoinPath builds is exactly this path (H-54).
func validHealthPath(s string) bool {
	_, err := url.PathUnescape(s)
	clean := path.Clean(s) // a trailing "/" stays: JoinPath keeps it too
	return strings.HasPrefix(s, "/") && err == nil && (clean == s || clean+"/" == s) && cleanSegments(s) && !strings.ContainsFunc(s, func(c rune) bool {
		return c < ' ' || c == 0x7f || strings.ContainsRune(`@?#\`, c)
	})
}

// The defaults below mirror the column defaults of 00001_init and CA-16.3: they apply only on insert.
// public_prefix "/" arrives as "" and is stored as NULL, the one way to say "no prefix" (T-76).
// ON CONFLICT DO UPDATE locks the existing row, so two registers of one service run one after the other.
const upsertService = `
INSERT INTO services (name, upstream_url, version, public_prefix, health_path, api_version,
                      cb_max_failures, cb_cooldown_seconds, health_fail_threshold, initial_weight)
VALUES ($1, $2, COALESCE($3::text, ''), NULLIF($4::text, ''), COALESCE($5::text, '/health'), COALESCE($6::text, 'v1'),
        COALESCE($7::int, 5), COALESCE($8::int, 30), COALESCE($9::int, 3), COALESCE($10::int, 100))
ON CONFLICT (name) DO UPDATE SET
    upstream_url          = excluded.upstream_url,
    version               = COALESCE($3::text, services.version),
    public_prefix         = CASE WHEN $4::text IS NULL THEN services.public_prefix ELSE NULLIF($4::text, '') END,
    health_path           = COALESCE($5::text, services.health_path),
    api_version           = COALESCE($6::text, services.api_version),
    cb_max_failures       = COALESCE($7::int, services.cb_max_failures),
    cb_cooldown_seconds   = COALESCE($8::int, services.cb_cooldown_seconds),
    health_fail_threshold = COALESCE($9::int, services.health_fail_threshold),
    initial_weight        = COALESCE($10::int, services.initial_weight),
    is_active = true, deactivated_by = NULL, registered_at = now()
RETURNING id, COALESCE(public_prefix, ''), to_jsonb(services.*)`

// discoveryTimeout is the limit of the openapi.json download (CA-17.1).
const discoveryTimeout = 10 * time.Second

// Registry registers services; HTTP downloads the OpenAPI spec and may be replaced in tests.
type Registry struct {
	DB           db.Beginner
	HTTP         *http.Client
	MaxBodyBytes int64
}

// NewRegistry builds a Registry with the 10 s download timeout.
func NewRegistry(b db.Beginner, maxBodyBytes int64) *Registry {
	return &Registry{DB: b, HTTP: &http.Client{Timeout: discoveryTimeout}, MaxBodyBytes: maxBodyBytes}
}

// Register creates or updates a service in one transaction: the change, the new config version,
// the pg_notify and the audit row (RN-16, CA-16.8). The caller reloads the route table afterwards.
// The spec is downloaded before the transaction, so a failure changes nothing (CA-17.5). An actor other
// than admin gets the limits of RN-28.
func (r *Registry) Register(ctx context.Context, in RegisterInput, actor, requestID string) (RegisterResult, error) {
	if err := in.validate(); err != nil {
		return RegisterResult{}, err
	}
	limited := actor != AdminActor
	if limited { // before the download, so a URL about to be refused is never fetched (H-13); the transaction checks again
		if err := r.checkLimits(ctx, in); err != nil {
			return RegisterResult{}, err
		}
	}
	var found []DiscoveredRoute
	discovered := in.AutoDiscover == nil || *in.AutoDiscover
	if discovered {
		var specVersion string
		var err error
		if found, specVersion, err = discover(ctx, r.HTTP, in.UpstreamURL, r.MaxBodyBytes); err != nil {
			return RegisterResult{}, err
		}
		if in.Version == nil && specVersion != "" { // the body wins over info.version (CA-16.7)
			in.Version = &specVersion
		}
	}
	var res RegisterResult
	err := db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var before []byte // stays nil for a new service
		var oldID, deactivatedBy string
		var stored storedService
		lockService := func() error {
			err := tx.QueryRow(ctx, `SELECT to_jsonb(s.*), s.id, COALESCE(s.deactivated_by, ''), `+storedColumns+`
				FROM services s WHERE name = $1 FOR UPDATE`, in.Name).Scan(append([]any{&before, &oldID, &deactivatedBy}, stored.dest()...)...)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("catalog: lock service %q: %w", in.Name, err)
			}
			return nil
		}
		if err := lockService(); err != nil {
			return err
		}
		// The config_state lock comes before reading the other services, so the overlaps compared below
		// cannot change under this register (S-35).
		var err error
		if res.Version, err = bumpVersion(ctx, tx); err != nil {
			return err
		}
		// A missing row locks nothing: a concurrent first register of the same name may have committed
		// while this one waited for config_state, so it is read again before the limits (B-29).
		if before == nil {
			if err := lockService(); err != nil {
				return err
			}
		}
		var overlapped []overlap
		if limited && before != nil {
			if err := stored.limitedChange(in); err != nil {
				return err
			}
			if deactivatedBy == deactivatedManual {
				return forbiddenError("service deactivated by an admin")
			}
			own, others, err := loadPrefixes(ctx, tx, oldID)
			if err != nil {
				return err
			}
			overlapped = overlapping(own, others)
		}
		var id, prefix string // prefix is the effective one: sent or stored (CA-16.5)
		var after []byte
		err = tx.QueryRow(ctx, upsertService, in.Name, in.UpstreamURL, in.Version, in.PublicPrefix, in.HealthPath,
			in.APIVersion, in.CBMaxFailures, in.CBCooldownSeconds, in.HealthFailThreshold, in.InitialWeight).Scan(&id, &prefix, &after)
		if err != nil {
			return fmt.Errorf("catalog: upsert service %q: %w", in.Name, err)
		}
		if discovered {
			if res.Warnings, err = syncDiscovered(ctx, tx, id, prefix, found); err != nil {
				return err
			}
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM routes WHERE service_id = $1`, id).Scan(&res.Routes); err != nil {
			return fmt.Errorf("catalog: count routes: %w", err)
		}
		own, others, err := loadPrefixes(ctx, tx, id)
		if err != nil {
			return err
		}
		if limited {
			for _, o := range overlapping(own, others) {
				if !slices.Contains(overlapped, o) {
					return forbiddenError(fmt.Sprintf("canary with service %q needs admin", o.service))
				}
			}
		}
		if err := conflictWith(own, others); err != nil {
			return err
		}
		if err := checkAmbiguity(ctx, tx, id, ""); err != nil {
			return err
		}
		res.AuditID, err = audit.Write(ctx, tx, audit.Entry{
			Actor: actor, Action: "service.register", Target: in.Name, Result: audit.ResultOK,
			RequestID: requestID, Before: before, After: after,
		})
		return err
	})
	if err != nil {
		return RegisterResult{}, err
	}
	return res, nil
}

// checkLimits refuses, for the register token, what it may not change of an existing service (CA-16.10,
// CA-16.13) before the spec download, so a refused upstream_url is never fetched.
func (r *Registry) checkLimits(ctx context.Context, in RegisterInput) error {
	return db.InTx(ctx, r.DB, func(tx pgx.Tx) error {
		var stored storedService
		err := tx.QueryRow(ctx, `SELECT `+storedColumns+` FROM services s WHERE name = $1`, in.Name).Scan(stored.dest()...)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("catalog: read service %q: %w", in.Name, err)
		}
		return stored.limitedChange(in)
	})
}

// storedService holds the fields of a service the register token may not change (RN-28).
type storedService struct {
	upstreamURL, publicPrefix, healthPath                 string
	healthFailThreshold, cbMaxFailures, cbCooldownSeconds int
}

const storedColumns = `s.upstream_url, COALESCE(s.public_prefix, ''), s.health_path, s.health_fail_threshold,
	s.cb_max_failures, s.cb_cooldown_seconds`

func (st *storedService) dest() []any {
	return []any{&st.upstreamURL, &st.publicPrefix, &st.healthPath, &st.healthFailThreshold, &st.cbMaxFailures, &st.cbCooldownSeconds}
}

// limitedChange returns the 403 of the first field sent with a value other than the stored one; an
// omitted field keeps the stored value, so it changes nothing (CA-16.5, CA-16.10, CA-16.13).
func (st *storedService) limitedChange(in RegisterInput) error {
	if in.UpstreamURL != st.upstreamURL {
		return errUpstreamChange
	}
	for _, f := range []struct {
		name    string
		changed bool
	}{
		{"public_prefix", in.PublicPrefix != nil && *in.PublicPrefix != st.publicPrefix},
		{"health_path", in.HealthPath != nil && *in.HealthPath != st.healthPath},
		{"health_fail_threshold", in.HealthFailThreshold != nil && *in.HealthFailThreshold != st.healthFailThreshold},
		{"cb_max_failures", in.CBMaxFailures != nil && *in.CBMaxFailures != st.cbMaxFailures},
		{"cb_cooldown_seconds", in.CBCooldownSeconds != nil && *in.CBCooldownSeconds != st.cbCooldownSeconds},
	} {
		if f.changed {
			return forbiddenError(f.name + " change needs admin")
		}
	}
	return nil
}

// bumpVersion raises the global config version and notifies the other instances; the notification
// only goes out when the transaction commits (D-05).
func bumpVersion(ctx context.Context, tx pgx.Tx) (int64, error) {
	var v int64
	if err := tx.QueryRow(ctx, `UPDATE config_state SET version = version + 1 WHERE id = 1 RETURNING version`).Scan(&v); err != nil {
		return 0, fmt.Errorf("catalog: bump version: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_notify('gateway_config', $1)`, fmt.Sprint(v)); err != nil {
		return 0, fmt.Errorf("catalog: notify: %w", err)
	}
	return v, nil
}
