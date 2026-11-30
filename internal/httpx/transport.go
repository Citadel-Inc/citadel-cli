// Package httpx is the shared http.RoundTripper stack used by both the
// REST apiclient and the JSON-RPC mcpclient: retry-on-idempotent-verb plus
// optional verbose / wire-level trace.
package httpx

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Rethunk-Tech/go-httpkit"
)

// Options are the verbose / debug toggles passed in from the CLI's persistent
// --verbose / --debug-http flags. Apply with Stack().
type Options struct {
	Verbose   bool
	DebugHTTP bool
}

// Stack wraps base with retry + (when enabled) trace, returning a
// RoundTripper suitable as http.Client.Transport. base may be nil
// (uses the stock transport, verifying servers through kept roots).
func Stack(base http.RoundTripper, opts Options) http.RoundTripper {
	if base == nil {
		base = defaultBase()
	}
	rt := http.RoundTripper(&RetryTransport{Base: base})
	if opts.Verbose || opts.DebugHTTP {
		rt = &TraceTransport{Base: rt, Verbose: opts.Verbose, DebugHTTP: opts.DebugHTTP}
	}
	return rt
}

// Default retry policy for idempotent verbs against transient failures.
const (
	retryAttempts   = 3
	retryMaxBackoff = 4 * time.Second
)

var retryBaseBackoff = 250 * time.Millisecond

// SetRetryBaseBackoff overrides the retry base delay for tests in other
// packages (a Retry-After of 0 is treated as absent, so a fake server cannot
// skip the wait) and returns a restore func.
func SetRetryBaseBackoff(d time.Duration) (restore func()) {
	old := retryBaseBackoff
	retryBaseBackoff = d
	return func() { retryBaseBackoff = old }
}

// retryableStatus reports whether a response status code is worth retrying on
// an idempotent verb. 408, 425, 429, and 5xx (except 501 Not Implemented).
func retryableStatus(code int) bool {
	switch code {
	case 408, 425, 429, 500, 502, 503, 504:
		return true
	}
	return false
}

// idempotentMethod reports whether a method is safe to retry transparently.
// JSON-RPC over POST is intentionally excluded — caller-level logic must
// opt in per-method, since tools/call may have side effects.
func idempotentMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodDelete, http.MethodPut:
		return true
	}
	return false
}

// maxRetryAfterDelay bounds how long one command sleeps on a server's say-so:
// a person or a hook with a short timeout is waiting on the answer.
const maxRetryAfterDelay = 30 * time.Second

// retryAfterDelay parses a Retry-After header. Returns zero if absent or
// malformed; caller falls back to expo backoff.
func retryAfterDelay(h http.Header) time.Duration {
	at, ok := httpkit.RetryAfter(h.Get("Retry-After"))
	if !ok {
		return 0
	}
	return min(max(0, time.Until(at).Round(time.Second)), maxRetryAfterDelay)
}

// Backoff returns the expo-jittered delay for reconnect attempt n (0-indexed).
// Matches the retry policy used by RetryTransport (250 ms floor, 4 s cap).
func Backoff(n int) time.Duration {
	// A watch reconnects indefinitely, so n is unbounded: double up to the cap
	// rather than shifting, which overflows int64 and yields a negative bound.
	d := retryBaseBackoff
	for range n {
		if d >= retryMaxBackoff {
			break
		}
		d *= 2
	}
	d = min(d, retryMaxBackoff)
	half := d / 2
	return half + time.Duration(rand.Int64N(int64(half)+1)) //nolint:gosec // Retry jitter is timing noise, not security material.
}

func backoff(n int) time.Duration { return Backoff(n) }

// RetryTransport wraps a base RoundTripper with idempotent-verb retry on
// transient errors and 5xx/429/408/425 responses.
type RetryTransport struct {
	Base http.RoundTripper
}

// RoundTrip implements http.RoundTripper.
func (rt *RetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if !idempotentMethod(req.Method) {
		return rt.Base.RoundTrip(req)
	}
	var body []byte
	if req.Body != nil {
		b, err := io.ReadAll(req.Body)
		_ = req.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("read request body: %w", err)
		}
		body = b
	}

	var lastErr error
	for attempt := range retryAttempts {
		if body != nil {
			req.Body = io.NopCloser(bytes.NewReader(body))
		}
		resp, err := rt.Base.RoundTrip(req)
		if err == nil && !retryableStatus(resp.StatusCode) {
			return resp, nil
		}
		if err == nil {
			if attempt == retryAttempts-1 {
				return resp, nil
			}
			delay := retryAfterDelay(resp.Header)
			_ = resp.Body.Close()
			if delay == 0 {
				delay = backoff(attempt)
			}
			if err := sleepCtx(req, delay); err != nil {
				return nil, err
			}
			continue
		}
		lastErr = err
		if attempt == retryAttempts-1 {
			return nil, err
		}
		if err := sleepCtx(req, backoff(attempt)); err != nil {
			return nil, err
		}
	}
	return nil, lastErr
}

// sleepCtx waits d, or returns ctx.Err() if the request context fires first.
func sleepCtx(req *http.Request, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-req.Context().Done():
		return req.Context().Err()
	}
}

// TraceTransport dumps redacted requests/responses to stderr.
//
// Verbose: one METHOD URL → STATUS line per call.
// DebugHTTP: full headers + body, with credentials scrubbed.
type TraceTransport struct {
	Base      http.RoundTripper
	Verbose   bool
	DebugHTTP bool
}

// RoundTrip implements http.RoundTripper.
func (tt *TraceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	if tt.DebugHTTP {
		dump, _ := httputil.DumpRequestOut(redactAuth(req), true)
		fmt.Fprintf(os.Stderr, "--- HTTP request ---\n%s\n", dump)
	}
	resp, err := tt.Base.RoundTrip(req)
	dur := time.Since(start)
	if err != nil {
		if tt.Verbose || tt.DebugHTTP {
			fmt.Fprintf(os.Stderr, "%s %s → error after %s: %v\n", req.Method, redactURL(req.URL), dur.Round(time.Millisecond), err)
		}
		return resp, err
	}
	if tt.DebugHTTP {
		dump, _ := httputil.DumpResponse(redactResponse(resp), true)
		fmt.Fprintf(os.Stderr, "--- HTTP response (%s) ---\n%s\n", dur.Round(time.Millisecond), dump)
	} else if tt.Verbose {
		fmt.Fprintf(os.Stderr, "%s %s → %d in %s\n", req.Method, redactURL(req.URL), resp.StatusCode, dur.Round(time.Millisecond))
	}
	return resp, nil
}

// redactURL renders u for the trace with credential-bearing query values
// masked: download links are presigned, and the signature is the credential.
func redactURL(u *url.URL) string {
	if u == nil || u.RawQuery == "" {
		return u.String()
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return u.Scheme + "://" + u.Host + u.Path
	}
	for k := range q {
		if sensitiveQueryKey(k) {
			q.Set(k, "<redacted>")
		}
	}
	clone := *u
	clone.RawQuery = q.Encode()
	return clone.String()
}

func sensitiveQueryKey(k string) bool {
	switch strings.ToLower(k) {
	case "x-amz-signature", "x-amz-credential", "x-amz-security-token",
		"signature", "sig", "token", "access_token", "refresh_token",
		"client_secret", "api_key", "key", "password":
		return true
	}
	return false
}

// redactAuth clones req with auth headers and OAuth form fields masked, so
// httputil.DumpRequestOut never leaks credentials to stderr.
func redactAuth(req *http.Request) *http.Request {
	clone := req.Clone(req.Context())
	if clone.Header.Get("Authorization") != "" {
		clone.Header.Set("Authorization", "Bearer <redacted>")
	}
	if req.Body == nil {
		return clone
	}
	body, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	req.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		clone.Body = io.NopCloser(bytes.NewReader(nil))
		return clone
	}
	redactedBody := redactSensitiveBody(body, req.Header.Get("Content-Type"))
	clone.Body = io.NopCloser(bytes.NewReader(redactedBody))
	clone.ContentLength = int64(len(redactedBody))
	return clone
}

func redactResponse(resp *http.Response) *http.Response {
	if resp.Body == nil {
		return resp
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		resp.Body = io.NopCloser(bytes.NewReader(nil))
		return resp
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	clone := *resp
	clone.Header = resp.Header.Clone()
	redacted := redactSensitiveBody(body, resp.Header.Get("Content-Type"))
	clone.Body = io.NopCloser(bytes.NewReader(redacted))
	clone.ContentLength = int64(len(redacted))
	clone.Header.Del("Content-Encoding")
	return &clone
}

func redactSensitiveBody(body []byte, contentType string) []byte {
	mediaType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
	if strings.EqualFold(mediaType, "application/json") {
		return redactJSONTokens(body)
	}
	return redactOAuthForm(body, contentType)
}

func redactJSONTokens(body []byte) []byte {
	var v any
	if err := json.Unmarshal(body, &v); err != nil {
		return body
	}
	redactJSONValue(v)
	out, err := json.Marshal(v)
	if err != nil {
		return body
	}
	return out
}

func redactJSONValue(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			if sensitiveTokenKey(k) {
				x[k] = "<redacted>"
				continue
			}
			redactJSONValue(child)
		}
	case []any:
		for _, child := range x {
			redactJSONValue(child)
		}
	}
}

func sensitiveTokenKey(k string) bool {
	switch k {
	case "access_token", "refresh_token", "cleartext_token", "token", "client_secret", "cleartext_secret",
		"oidc_token", "Authorization", "X-Amz-Security-Token":
		return true
	}
	return false
}

func sensitiveFormKey(k string) bool {
	switch k {
	case "refresh_token", "client_secret", "code", "code_verifier",
		"access_token", "cleartext_token", "token":
		return true
	}
	return false
}

func redactOAuthForm(body []byte, contentType string) []byte {
	mediaType := strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0])
	if !strings.EqualFold(mediaType, "application/x-www-form-urlencoded") {
		return body
	}
	parts := strings.Split(string(body), "&")
	for i, part := range parts {
		key, _, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		decodedKey, err := url.QueryUnescape(key)
		if err != nil {
			continue
		}
		if sensitiveFormKey(decodedKey) {
			parts[i] = key + "=%3Credacted%3E"
		}
	}
	return []byte(strings.Join(parts, "&"))
}
