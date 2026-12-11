package local

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/trevin-lee/prusactl/internal/appdir"
	"github.com/trevin-lee/prusactl/internal/hint"
	"github.com/trevin-lee/prusactl/internal/secret"
)

// ErrNotConfigured means no Prusa Connect Local server has been paired.
var ErrNotConfigured = errors.New("no Prusa Connect Local server is paired: " + hint.Local())

// Config is the paired server. The token lives in the OS keychain, beside the
// printer's PrusaLink password (see package secret).
type Config struct {
	URL       string    `json:"url"`                  // the server's origin, e.g. http://prusa-connect.local:8080
	Subject   string    `json:"subject,omitempty"`    // who the token speaks for
	Scopes    []string  `json:"scopes,omitempty"`     // what the person approved
	ExpiresAt time.Time `json:"expires_at,omitempty"` // when the token stops working
}

// NormalizeURL turns "prusa-connect.local:8080" into an origin. A path is
// dropped: the API lives at the root (/api/v1).
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("empty server address")
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("not a Prusa Connect Local address: %q", raw)
	}
	if u.User != nil {
		return "", errors.New("the server address must not carry a user or password")
	}
	return u.Scheme + "://" + u.Host, nil
}

func configPath() (string, error) {
	if p := os.Getenv("PRUSACTL_LOCAL_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := appdir.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "local.json"), nil
}

// Saved returns the paired server, ignoring the environment overrides, or
// ErrNotConfigured.
func Saved() (Config, error) {
	path, err := configPath()
	if err != nil {
		return Config{}, err
	}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Config{}, ErrNotConfigured
	case err != nil:
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("reading %s: %w", path, err)
	}
	if cfg.URL == "" {
		return Config{}, ErrNotConfigured
	}
	return cfg, nil
}

// Load returns the server to use: PRUSACTL_LOCAL_URL if set, else the paired
// one.
func Load() (Config, error) {
	if v := env("PRUSACTL_LOCAL_URL"); v != "" {
		u, err := NormalizeURL(v)
		if err != nil {
			return Config{}, err
		}
		if saved, err := Saved(); err == nil && saved.URL == u {
			return saved, nil
		}
		return Config{URL: u}, nil
	}
	return Saved()
}

// Save records the paired server (never the token).
func Save(cfg Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o600)
}

// Forget removes the paired server and its token. It is not an error if there
// was none.
func Forget() error {
	cfg, err := Saved()
	if errors.Is(err, ErrNotConfigured) {
		return nil
	}
	var errs []error
	if err == nil {
		if derr := secret.Delete(account(cfg.URL)); derr != nil {
			errs = append(errs, derr)
		}
	}
	path, perr := configPath()
	if perr != nil {
		return errors.Join(append(errs, perr)...)
	}
	if rerr := os.Remove(path); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
		errs = append(errs, rerr)
	}
	return errors.Join(errs...)
}

func account(origin string) string { return "local-token:" + origin }

// Token returns the bearer token for cfg: PRUSACTL_LOCAL_TOKEN if set, else
// the one saved when the server was paired.
func (cfg Config) Token() (string, error) {
	if v := env("PRUSACTL_LOCAL_TOKEN"); v != "" {
		return v, nil
	}
	s, err := secret.Get(account(cfg.URL))
	if errors.Is(err, secret.ErrNotFound) {
		return "", fmt.Errorf("no saved token for %s: %s", cfg.URL, hint.Local())
	}
	return s, err
}

// SaveToken stores the bearer token for cfg.
func (cfg Config) SaveToken(token string) error { return secret.Set(account(cfg.URL), token) }

// env reads an override, ignoring blanks and unfilled "${...}" placeholders.
func env(name string) string {
	v := strings.TrimSpace(os.Getenv(name))
	if strings.HasPrefix(v, "${") {
		return ""
	}
	return v
}

// DeleteToken removes the saved token for cfg. It is not an error if there was
// none.
func (cfg Config) DeleteToken() error { return secret.Delete(account(cfg.URL)) }
