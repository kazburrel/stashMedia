package recaptcha

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

var ErrRejected = errors.New("Verification failed. Please try submitting again.")
var ErrUnavailable = errors.New("Verification is temporarily unavailable. Please try again shortly.")

type PublicConfig struct {
	Enabled bool   `json:"enabled"`
	SiteKey string `json:"siteKey"`
}

type Verifier struct {
	Enabled   bool
	SiteKey   string
	Secret    string `json:"-"`
	Hostnames []string
	MinScore  float64
	Client    *http.Client
	Claim     func(context.Context, string, time.Duration) (bool, error)
}

func (v *Verifier) Public() PublicConfig {
	if !v.Enabled {
		return PublicConfig{}
	}
	return PublicConfig{Enabled: true, SiteKey: v.SiteKey}
}

func (v *Verifier) Verify(ctx context.Context, token, action string, now time.Time) error {
	if !v.Enabled {
		return nil
	}
	if v.SiteKey == "" || v.Secret == "" || len(v.Hostnames) == 0 || v.Client == nil || v.Claim == nil || math.IsNaN(v.MinScore) || v.MinScore < 0 || v.MinScore > 1 {
		return ErrUnavailable
	}
	if token == "" || len(token) > 8192 {
		return ErrRejected
	}
	if action != "inspect" && action != "process" && action != "report" {
		return ErrRejected
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	digest := sha256.Sum256([]byte(token))
	claimed, err := v.Claim(ctx, hex.EncodeToString(digest[:]), 2*time.Minute)
	if err != nil {
		return ErrUnavailable
	}
	if !claimed {
		return ErrRejected
	}
	form := url.Values{"secret": {v.Secret}, "response": {token}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://www.google.com/recaptcha/api/siteverify", strings.NewReader(form.Encode()))
	if err != nil {
		return ErrUnavailable
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := v.Client.Do(request)
	if err != nil {
		return ErrUnavailable
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ErrUnavailable
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil || len(data) > 16384 {
		return ErrUnavailable
	}
	var result struct {
		Success  bool      `json:"success"`
		Score    *float64  `json:"score"`
		Action   string    `json:"action"`
		Hostname string    `json:"hostname"`
		Time     time.Time `json:"challenge_ts"`
		Errors   []string  `json:"error-codes"`
	}
	if json.Unmarshal(data, &result) != nil {
		return ErrUnavailable
	}
	if !result.Success || len(result.Errors) > 0 || result.Score == nil || math.IsNaN(*result.Score) || *result.Score < v.MinScore || *result.Score > 1 || result.Action != action || !slices.Contains(v.Hostnames, strings.ToLower(result.Hostname)) || result.Time.IsZero() || now.Sub(result.Time) > 2*time.Minute || result.Time.Sub(now) > 30*time.Second {
		return ErrRejected
	}
	return nil
}
