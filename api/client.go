package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/cenkalti/backoff/v5"
)

var (
	ErrAuthenticationRequired = errors.New("authentication required")
	ErrGatewayTimeout         = errors.New("gateway timeout")
	ErrNotFound               = errors.New("not found")
	ErrNotSupportedForBareVMs = errors.New("not supported for Bare VMs")
	ErrRateLimitExceeded      = errors.New("rate limit exceeded")
	ErrServiceUnavailable     = errors.New("service unavailable")
)

// StatusError is returned for non-2xx responses that don't map to a dedicated Err* sentinel.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("request failed with status %d: %s", e.Code, e.Body)
}

// notFoundError keeps the server's explanation of a 404 response
// (e.g. "Course isn't started. Please start it first.") while still
// matching ErrNotFound with errors.Is.
func notFoundError(body []byte) error {
	if msg := errorMessageFromBody(body); msg != "" {
		return fmt.Errorf("%w: %s", ErrNotFound, msg)
	}
	return ErrNotFound
}

// errorMessageFromBody extracts the human-readable message from an API error
// response. It returns an empty string for a body of any other shape
// (e.g. an HTML page of a proxy).
func errorMessageFromBody(body []byte) string {
	var payload struct {
		Error         string `json:"error"`
		StatusMessage string `json:"statusMessage"`
		Message       string `json:"message"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ""
	}

	for _, msg := range []string{payload.Error, payload.StatusMessage, payload.Message} {
		if msg = strings.TrimSpace(msg); msg != "" {
			return msg
		}
	}
	return ""
}

func isAuthenticationRequiredResponse(resp *http.Response) bool {
	return resp.StatusCode == http.StatusUnauthorized
}

func isGatewayTimeoutResponse(resp *http.Response) bool {
	return resp.StatusCode == http.StatusGatewayTimeout
}

func isNotFoundResponse(resp *http.Response) bool {
	return resp.StatusCode == http.StatusNotFound
}

// isNotSupportedOnBareMachine tells the refusal of an operation that needs the
// platform's agent in the guest (SSH tunnels, port forwarding, the journal) -
// a bare machine (a Bare VM, or one in a playground) runs none. The server has
// no error code for it, only the wording: "... not supported on bare machines."
func isNotSupportedOnBareMachine(body []byte) bool {
	return strings.Contains(errorMessageFromBody(body), "not supported on bare machines")
}

func isRateLimitExceededResponse(resp *http.Response) bool {
	return resp.StatusCode == http.StatusTooManyRequests
}

type Client struct {
	baseURL    string
	apiBaseURL string

	sessionID   string
	accessToken string

	userAgent string

	httpClient *http.Client
}

type ClientOptions struct {
	BaseURL     string
	APIBaseURL  string
	SessionID   string
	AccessToken string
	UserAgent   string
}

func NewClient(opts ClientOptions) *Client {
	return &Client{
		baseURL:     opts.BaseURL,
		apiBaseURL:  opts.APIBaseURL,
		sessionID:   opts.SessionID,
		accessToken: opts.AccessToken,
		userAgent:   opts.UserAgent,
		httpClient: &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > 0 && via[0].Header.Get("Authorization") != "" && !sameOrigin(req.URL, via[0].URL) {
				return fmt.Errorf("authenticated request redirected to a different origin")
			}
			return nil
		}},
	}
}

// WebSocketOrigin is the origin the play servers expect of the CLI's WebSocket connections.
func (c *Client) WebSocketOrigin() string {
	return "https://cli." + strings.TrimPrefix(c.baseURL, "https://")
}

func (c *Client) SetCredentials(sessionID, accessToken string) {
	c.sessionID = sessionID
	c.accessToken = accessToken
}

func (c *Client) Get(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodGet, c.apiBaseURL+path, query, headers, nil)
	if err != nil {
		return nil, err
	}

	return c.doRequest(req)
}

func (c *Client) GetInto(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	into any,
) error {
	req, err := c.newRequest(ctx, http.MethodGet, c.apiBaseURL+path, query, headers, nil)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return err
	}

	return err
}

func (c *Client) Patch(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodPatch, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return nil, err
	}

	return c.doRequest(req)
}

func (c *Client) PatchInto(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
	into any,
) error {
	req, err := c.newRequest(ctx, http.MethodPatch, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return err
	}

	return err
}

func (c *Client) Post(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodPost, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return nil, err
	}

	return c.doRequest(req)
}

func (c *Client) PostInto(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
	into any,
) error {
	req, err := c.newRequest(ctx, http.MethodPost, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return err
	}

	return err
}

func (c *Client) Put(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodPut, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return nil, err
	}

	return c.doRequest(req)
}

func (c *Client) PutInto(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	body io.Reader,
	into any,
) error {
	req, err := c.newRequest(ctx, http.MethodPut, c.apiBaseURL+path, query, headers, body)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(into); err != nil {
		return err
	}

	return err
}

func (c *Client) Delete(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodDelete, c.apiBaseURL+path, query, headers, nil)
	if err != nil {
		return nil, err
	}

	return c.doRequest(req)
}

func (c *Client) Download(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	dest io.Writer,
) error {
	req, err := c.newRequest(
		ctx, http.MethodGet,
		c.baseURL+path,
		query, headers, nil,
	)
	if err != nil {
		return err
	}

	resp, err := c.doRequest(req)
	if err != nil {
		return err
	}

	if _, err := io.Copy(dest, resp.Body); err != nil {
		return err
	}

	return nil
}

func (c *Client) DownloadTo(
	ctx context.Context,
	path string,
	query url.Values,
	headers http.Header,
	file string,
) error {
	dest, err := os.Create(file)
	if err != nil {
		return err
	}
	defer dest.Close()

	return c.Download(ctx, path, query, headers, dest)
}

func (c *Client) Upload(
	ctx context.Context,
	url string,
	src io.Reader,
) (*http.Response, error) {
	req, err := c.newRequest(ctx, http.MethodPut, url, nil, nil, src)
	if err != nil {
		return nil, err
	}
	// Upload URLs are presigned by the service and need no CLI credentials,
	// even when they happen to point at the configured API origin.
	req.Header.Del("Authorization")

	return c.doRequest(req)
}

func (c *Client) UploadFrom(
	ctx context.Context,
	url string,
	file string,
) (*http.Response, error) {
	src, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer src.Close()

	// FIX+HACK: This is a hacky way of ensuring the Content-Length header is set.
	// This is necessary because Tigris seems to expect the Content-Length header to be set.
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, src); err != nil {
		return nil, err
	}

	return c.Upload(ctx, url, &buf)
}

func (c *Client) newRequest(
	ctx context.Context,
	method,
	url string,
	query url.Values,
	headers http.Header,
	body io.Reader,
) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}

	if headers == nil {
		headers = make(http.Header)
	}

	req.Header = headers.Clone()
	req.Header.Set("User-Agent", c.userAgent)

	if sameOriginWithURL(req.URL, c.baseURL) || sameOriginWithURL(req.URL, c.apiBaseURL) {
		if c.sessionID != "" && c.accessToken != "" {
			req.Header.Set("Authorization", "Basic "+base64Encode(c.sessionID+":"+c.accessToken))
		}
		// Only has an effect for the CI accounts of the platform.
		if region := os.Getenv("IXIMIUZ_PLAY_REGION"); region != "" {
			req.Header.Set("X-Play-Region", region)
		}
	}

	if query != nil {
		req.URL.RawQuery = query.Encode()
	}

	return req, nil
}

func sameOriginWithURL(request *url.URL, configured string) bool {
	base, err := url.Parse(configured)
	return err == nil && sameOrigin(request, base)
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil || a.Host == "" || b.Host == "" ||
		(a.Scheme != "http" && a.Scheme != "https") || !strings.EqualFold(a.Scheme, b.Scheme) ||
		!strings.EqualFold(a.Hostname(), b.Hostname()) {
		return false
	}
	return effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if port := u.Port(); port != "" {
		return port
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

func pathSegment(value string) string {
	return url.PathEscape(value)
}

func (c *Client) doRequest(req *http.Request) (*http.Response, error) {
	operation := func() (*http.Response, error) {
		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()

			switch resp.StatusCode {
			case http.StatusBadRequest:
				if isNotSupportedOnBareMachine(body) {
					return nil, backoff.Permanent(ErrNotSupportedForBareVMs)
				}

			case http.StatusUnauthorized:
				return nil, backoff.Permanent(ErrAuthenticationRequired)

			case http.StatusNotFound:
				return nil, backoff.Permanent(notFoundError(body))

			case http.StatusGatewayTimeout:
				return nil, ErrGatewayTimeout

			case http.StatusServiceUnavailable:
				// "Not yet" rather than "no" - the server says so explicitly
				// (e.g. a machine that's still booting), so it's retryable.
				return nil, ErrServiceUnavailable

			case http.StatusTooManyRequests:
				if reset, e := strconv.ParseInt(resp.Header.Get("X-Ratelimit-Reset"), 10, 0); e == nil && reset > 0 {
					return nil, backoff.RetryAfter(retryAfterSeconds(reset))
				}

				return nil, ErrRateLimitExceeded
			}

			return nil, backoff.Permanent(&StatusError{Code: resp.StatusCode, Body: string(body)})
		}

		return resp, nil
	}

	maxRetries := uint(5)
	if req.Body != nil && req.GetBody == nil { // Body cannot be reset, so we can only read it once
		maxRetries = 1
	}

	return backoff.Retry(
		req.Context(),
		operation,
		backoff.WithMaxTries(maxRetries),
		backoff.WithMaxElapsedTime(10*time.Second),
		backoff.WithBackOff(backoff.NewExponentialBackOff()),
	)
}

// maxRetryAfterSeconds bounds the wait derived from an X-Ratelimit-Reset
// header. Without a bound, a bogus or far-future reset value overflows
// time.Duration inside backoff.RetryAfter (which computes seconds*time.Second)
// and surfaces as the nonsensical "retry after 2562047h47m16s".
const maxRetryAfterSeconds = 300

// retryAfterSeconds converts an X-Ratelimit-Reset value into a sane,
// non-negative, bounded number of seconds to wait. The header may carry either
// an absolute Unix timestamp (the common convention) or a relative
// seconds-from-now value; both are accepted. The result is clamped to
// [0, maxRetryAfterSeconds] so it can never overflow time.Duration downstream.
func retryAfterSeconds(reset int64) int {
	// Values large enough to be a plausible Unix timestamp are treated as
	// absolute; smaller ones as a relative seconds-from-now delta.
	const epochThreshold = 1_000_000_000 // ~2001-09-09; any real reset epoch exceeds this
	secs := reset
	if reset >= epochThreshold {
		secs = reset - time.Now().Unix()
	}

	if secs < 0 {
		secs = 0
	}
	if secs > maxRetryAfterSeconds {
		secs = maxRetryAfterSeconds
	}
	return int(secs)
}

func base64Encode(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func toJSONBody(req any) (io.Reader, error) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(req); err != nil {
		return nil, fmt.Errorf("failed to encode request body: %w", err)
	}
	return &buf, nil
}
