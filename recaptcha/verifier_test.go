package recaptcha_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"app/recaptcha"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func fixture(t *testing.T, result map[string]any) (*recaptcha.Verifier, *int) {
	t.Helper()
	calls := 0
	var mutex sync.Mutex
	used := map[string]bool{}
	verifier := &recaptcha.Verifier{Enabled: true, SiteKey: "public-test", Secret: "private-test", Hostnames: []string{"stashmedia.test"}, MinScore: 0.5, Claim: func(ctx context.Context, key string, ttl time.Duration) (bool, error) {
		mutex.Lock()
		defer mutex.Unlock()
		if used[key] {
			return false, nil
		}
		used[key] = true
		return true, nil
	}}
	verifier.Client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://www.google.com/recaptcha/api/siteverify" || r.Method != "POST" {
			t.Fatal("wrong provider endpoint")
		}
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.PostForm.Get("secret") != "private-test" || r.PostForm.Get("response") == "" {
			t.Fatal("missing verification credentials")
		}
		data, _ := json.Marshal(result)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
	})}
	return verifier, &calls
}

func TestDisabledVerificationDoesNotContactGoogleOrClaimTokens(t *testing.T) {
	v := &recaptcha.Verifier{Enabled: false, SiteKey: "not-exposed", Claim: func(context.Context, string, time.Duration) (bool, error) {
		t.Fatal("disabled verification touched cache")
		return false, nil
	}, Client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		t.Fatal("disabled verification contacted Google")
		return nil, nil
	})}}
	if err := v.Verify(t.Context(), "", "inspect", time.Now()); err != nil {
		t.Fatal(err)
	}
	if v.Public().Enabled || v.Public().SiteKey != "" {
		t.Fatal("disabled configuration exposed a key")
	}
}

func TestGoogleResponsesAreStrictlyVerified(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{"valid", "rejected", "low score", "missing score", "wrong action", "wrong hostname", "expired", "future", "missing time", "quota error", "score above one"} {
		t.Run(name, func(t *testing.T) {
			result := map[string]any{"success": true, "score": 0.8, "action": "inspect", "hostname": "stashmedia.test", "challenge_ts": now.Add(-20 * time.Second)}
			switch name {
			case "rejected":
				result["success"] = false
			case "low score":
				result["score"] = 0.1
			case "missing score":
				delete(result, "score")
			case "wrong action":
				result["action"] = "process"
			case "wrong hostname":
				result["hostname"] = "attacker.test"
			case "expired":
				result["challenge_ts"] = now.Add(-3 * time.Minute)
			case "future":
				result["challenge_ts"] = now.Add(time.Minute)
			case "missing time":
				delete(result, "challenge_ts")
			case "quota error":
				result["error-codes"] = []string{"Over free quota."}
			case "score above one":
				result["score"] = 1.1
			}
			v, calls := fixture(t, result)
			err := v.Verify(t.Context(), "fresh-token", "inspect", now)
			if (err == nil) != (name == "valid") {
				t.Fatalf("unexpected result: %v", err)
			}
			if *calls != 1 {
				t.Fatal("wrong verification count")
			}
			data, _ := json.Marshal(v.Public())
			if strings.Contains(string(data), v.Secret) {
				t.Fatal("secret exposed")
			}
		})
	}
}

func TestMissingAndReplayedTokensAreRejected(t *testing.T) {
	now := time.Now()
	v, calls := fixture(t, map[string]any{"success": true, "score": 0.8, "action": "process", "hostname": "stashmedia.test", "challenge_ts": now})
	if !errors.Is(v.Verify(t.Context(), "", "process", now), recaptcha.ErrRejected) || *calls != 0 {
		t.Fatal("missing token reached Google")
	}
	if err := v.Verify(t.Context(), "once", "process", now); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(v.Verify(t.Context(), "once", "process", now), recaptcha.ErrRejected) || *calls != 1 {
		t.Fatal("token replayed")
	}
}

func TestUnavailabilityAndConfigurationFailClosed(t *testing.T) {
	for _, name := range []string{"missing secret", "missing site key", "missing hosts", "invalid threshold", "network", "malformed response", "bad status", "cache failure"} {
		t.Run(name, func(t *testing.T) {
			v, _ := fixture(t, nil)
			switch name {
			case "missing secret":
				v.Secret = ""
			case "missing site key":
				v.SiteKey = ""
			case "missing hosts":
				v.Hostnames = nil
			case "invalid threshold":
				v.MinScore = -1
			case "cache failure":
				v.Claim = func(context.Context, string, time.Duration) (bool, error) { return false, errors.New("unavailable") }
			default:
				v.Client = &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
					if name == "network" {
						return nil, errors.New("offline")
					}
					status := 200
					if name == "bad status" {
						status = 503
					}
					return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("not-json"))}, nil
				})}
			}
			if err := v.Verify(t.Context(), "fresh", "inspect", time.Now()); !errors.Is(err, recaptcha.ErrUnavailable) {
				t.Fatalf("did not fail safely: %v", err)
			}
		})
	}
}
