package local

import (
	"errors"
	"testing"

	"github.com/trevin-lee/prusactl/internal/appdir/appdirtest"
)

func TestSaveLoadForget(t *testing.T) {
	appdirtest.Use(t)
	t.Setenv("PRUSACTL_KEYRING", "file")
	t.Setenv("PRUSACTL_LOCAL_CONFIG", "")
	t.Setenv("PRUSACTL_LOCAL_URL", "")
	t.Setenv("PRUSACTL_LOCAL_TOKEN", "")

	if _, err := Open(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("before pairing: %v", err)
	}
	cfg := Config{URL: "http://prusa-connect.local:8080", Subject: "user:admin", Scopes: []string{ScopeRead}}
	if err := cfg.SaveToken(testToken); err != nil {
		t.Fatal(err)
	}
	if err := Save(cfg); err != nil {
		t.Fatal(err)
	}
	c, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	if c.Config.URL != cfg.URL || c.token != testToken || c.Config.Subject != "user:admin" {
		t.Fatalf("opened %+v", c.Config)
	}

	// The environment overrides the address and the token.
	t.Setenv("PRUSACTL_LOCAL_URL", "other.local:9000")
	t.Setenv("PRUSACTL_LOCAL_TOKEN", "from-env")
	if c, err := Open(); err != nil || c.Config.URL != "http://other.local:9000" || c.token != "from-env" {
		t.Fatalf("overrides: %+v, %v", c, err)
	}
	t.Setenv("PRUSACTL_LOCAL_URL", "")
	t.Setenv("PRUSACTL_LOCAL_TOKEN", "")

	if err := Forget(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("after forget: %v", err)
	}
	if _, err := cfg.Token(); err == nil {
		t.Fatal("forget left the token behind")
	}
}
