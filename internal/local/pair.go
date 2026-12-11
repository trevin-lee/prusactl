package local

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Scopes a pairing can ask for. read sees printers; operate also prints,
// pauses, moves and lists files (listing a printer's files puts a frame on
// its wire, so the server counts it as operating); administer manages the
// server itself, which prusactl never needs.
const (
	ScopeRead    = "read"
	ScopeOperate = "operate"
)

// Pairing is a request waiting for a person to approve it.
type Pairing struct {
	DeviceCode              string `json:"device_code"`
	UserCode                string `json:"user_code"`
	VerificationURI         string `json:"verification_uri"`
	VerificationURIComplete string `json:"verification_uri_complete"`
	ExpiresIn               int64  `json:"expires_in"` // seconds
	Interval                int64  `json:"interval"`   // seconds between polls
}

// Credential is what an approved pairing hands over, once.
type Credential struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Subject   string    `json:"subject"`
	Scopes    []string  `json:"scopes"`
	ExpiresAt time.Time `json:"expires_at"`
	Token     string    `json:"token"`
}

// The pairing outcomes a poll can end in.
var (
	ErrDenied  = errors.New("the pairing was denied in the server's web app")
	ErrExpired = errors.New("the pairing expired before anyone approved it; start it again")
)

// Problem codes of the token poll (RFC 8628's error values).
const (
	codePending  = "core.auth/APP_PAIRING_PENDING"
	codeSlowDown = "core.auth/APP_PAIRING_SLOW_DOWN"
	codeDenied   = "core.auth/APP_PAIRING_DENIED"
	codeExpired  = "core.auth/APP_PAIRING_EXPIRED"
	codeUnknown  = "core.auth/APP_PAIRING_UNKNOWN"
)

// StartPairing asks the server for a credential named appName with the given
// scopes. It needs no token.
func (c *Client) StartPairing(ctx context.Context, appName string, scopes []string) (*Pairing, error) {
	var p Pairing
	if err := c.Post(ctx, "/api/v1/auth/app-pairings", map[string]any{"app_name": appName, "scopes": scopes}, &p); err != nil {
		return nil, err
	}
	if p.DeviceCode == "" || p.UserCode == "" {
		return nil, fmt.Errorf("%s answered the pairing request without a code", Service)
	}
	if p.Interval <= 0 {
		p.Interval = 5
	}
	if p.ExpiresIn <= 0 {
		p.ExpiresIn = 600
	}
	return &p, nil
}

// WaitForApproval polls until the person approves or denies the pairing, it
// expires, or ctx ends. sleep is time.After in production.
func (c *Client) WaitForApproval(ctx context.Context, p *Pairing, sleep func(time.Duration) <-chan time.Time) (*Credential, error) {
	if sleep == nil {
		sleep = time.After
	}
	interval := time.Duration(p.Interval) * time.Second
	deadline := time.Now().Add(time.Duration(p.ExpiresIn) * time.Second)
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-sleep(interval):
		}
		var cred Credential
		err := c.Post(ctx, "/api/v1/auth/app-pairings/token", map[string]any{"device_code": p.DeviceCode}, &cred)
		switch {
		case err == nil:
			if cred.Token == "" {
				return nil, fmt.Errorf("%s approved the pairing but sent no token", Service)
			}
			return &cred, nil
		case IsCode(err, codePending):
		case IsCode(err, codeSlowDown):
			interval += 5 * time.Second
		case IsCode(err, codeDenied):
			return nil, ErrDenied
		case IsCode(err, codeExpired), IsCode(err, codeUnknown):
			return nil, ErrExpired
		default:
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, ErrExpired
		}
	}
}

// Principal is who a token speaks for.
type Principal struct {
	Principal   string `json:"principal"`
	DisplayName string `json:"display_name,omitempty"`
	Username    string `json:"username,omitempty"`
}

// WhoAmI reads the identity the saved token resolves to.
func (c *Client) WhoAmI(ctx context.Context) (*Principal, error) {
	var p Principal
	if err := c.Get(ctx, "/api/v1/principal", nil, &p); err != nil {
		return nil, err
	}
	return &p, nil
}
