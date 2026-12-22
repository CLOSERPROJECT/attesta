package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const turnstileSiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

var errTurnstileVerification = errors.New("turnstile verification failed")

type turnstileVerifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

// Turnstile asks Cloudflare whether a person filled in the form.
type Turnstile struct {
	siteKey, secretKey string
	client             *http.Client
	verifyURL          string // empty: Cloudflare's
}

func TurnstileFromEnv() Turnstile {
	return Turnstile{
		siteKey:   strings.TrimSpace(os.Getenv("TURNSTILE_SITE_KEY")),
		secretKey: strings.TrimSpace(os.Getenv("TURNSTILE_SECRET_KEY")),
		client:    http.DefaultClient,
	}
}

// SiteKey is empty unless both keys are set, so that no page shows a widget that the
// server does not enforce.
func (t Turnstile) SiteKey() string {
	if strings.TrimSpace(t.siteKey) == "" || strings.TrimSpace(t.secretKey) == "" {
		return ""
	}
	return t.siteKey
}

func (t Turnstile) Verify(r *http.Request) error {
	if t.SiteKey() == "" {
		return nil
	}

	token := strings.TrimSpace(r.FormValue("cf-turnstile-response"))
	if token == "" {
		return errTurnstileVerification
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	values := url.Values{
		"secret":   {t.secretKey},
		"response": {token},
	}
	if remoteIP := requestRemoteIP(r); remoteIP != "" {
		values.Set("remoteip", remoteIP)
	}
	endpoint := t.verifyURL
	if endpoint == "" {
		endpoint = turnstileSiteverifyURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return fmt.Errorf("create Siteverify request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := t.client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("call Siteverify: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Siteverify status %d: %w", response.StatusCode, errTurnstileVerification)
	}

	var result turnstileVerifyResponse
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return fmt.Errorf("decode Siteverify response: %w", err)
	}
	if !result.Success {
		return fmt.Errorf("Siteverify rejected token (%s): %w", strings.Join(result.ErrorCodes, ","), errTurnstileVerification)
	}
	return nil
}

func requestRemoteIP(r *http.Request) string {
	if remoteIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); net.ParseIP(remoteIP) != nil {
		return remoteIP
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && net.ParseIP(host) != nil {
		return host
	}
	if net.ParseIP(strings.TrimSpace(r.RemoteAddr)) != nil {
		return strings.TrimSpace(r.RemoteAddr)
	}
	return ""
}
