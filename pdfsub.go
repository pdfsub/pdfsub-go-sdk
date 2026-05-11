// Package pdfsub is the official Go SDK for the PDFSub API.
//
// Quickstart:
//
//	client := pdfsub.NewClient("sk_live_...")
//	pdf, err := client.Convert.PDF(ctx, &pdfsub.ConvertPDFParams{
//	    Source: pdfsub.Source{URL: "https://example.com"},
//	})
//	if err != nil { log.Fatal(err) }
//	_ = os.WriteFile("out.pdf", pdf, 0644)
//
// Docs: https://pdfsub.com/api/docs
package pdfsub

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	mathrand "math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	version           = "0.1.0"
	defaultBaseURL    = "https://pdfsub.com/api/v1"
	defaultTimeout    = 60 * time.Second
	defaultMaxRetries = 3
)

// Client is the entry point for the PDFSub Go SDK.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
	userAgent  string

	Convert        *ConvertResource
	Templates      *TemplatesResource
	Jobs           *JobsResource
	WebhookSecrets *WebhookSecretsResource
}

// Option configures a Client. Functional-options pattern.
type Option func(*Client)

// WithBaseURL overrides the default base URL (https://pdfsub.com/api/v1).
func WithBaseURL(u string) Option { return func(c *Client) { c.baseURL = strings.TrimRight(u, "/") } }

// WithHTTPClient swaps the underlying *http.Client (e.g., proxied or instrumented).
func WithHTTPClient(h *http.Client) Option { return func(c *Client) { c.httpClient = h } }

// WithMaxRetries overrides the retry count on 5xx + 429 (default 3).
func WithMaxRetries(n int) Option { return func(c *Client) { c.maxRetries = n } }

// WithUserAgent overrides the User-Agent header.
func WithUserAgent(s string) Option { return func(c *Client) { c.userAgent = s } }

// NewClient constructs a Client with the given API key.
func NewClient(apiKey string, opts ...Option) *Client {
	if apiKey == "" {
		panic("pdfsub: api key is required")
	}
	c := &Client{
		apiKey:     apiKey,
		baseURL:    defaultBaseURL,
		httpClient: &http.Client{Timeout: defaultTimeout},
		maxRetries: defaultMaxRetries,
		userAgent:  "pdfsub-go-sdk/" + version,
	}
	for _, opt := range opts {
		opt(c)
	}
	c.Convert = &ConvertResource{c: c}
	c.Templates = &TemplatesResource{c: c}
	c.Jobs = &JobsResource{c: c}
	c.WebhookSecrets = &WebhookSecretsResource{c: c}
	return c
}

// Error is returned for non-2xx responses.
type Error struct {
	Status            int
	Code              string
	Message           string
	RequestID         string
	RetryAfterSeconds int
	Body              json.RawMessage
}

func (e *Error) Error() string {
	return fmt.Sprintf("pdfsub: %s (%d): %s", e.Code, e.Status, e.Message)
}

// IsError reports whether err is a *pdfsub.Error.
func IsError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// ---------------------------------------------------------------------------
// Request types
// ---------------------------------------------------------------------------

// Source identifies the input for a conversion. Exactly one of HTML, URL, or
// TemplateID must be set.
type Source struct {
	HTML       string                 `json:"html,omitempty"`
	URL        string                 `json:"url,omitempty"`
	TemplateID string                 `json:"template_id,omitempty"`
	Data       map[string]any         `json:"data,omitempty"`
}

// Margin is a paper-margin spec.
type Margin struct {
	Top    *float64 `json:"top,omitempty"`
	Right  *float64 `json:"right,omitempty"`
	Bottom *float64 `json:"bottom,omitempty"`
	Left   *float64 `json:"left,omitempty"`
	Unit   string   `json:"unit,omitempty"` // "pt" | "mm" | "in"
}

// ConvertPDFParams are the request params for client.Convert.PDF.
type ConvertPDFParams struct {
	Source           Source                 `json:"source"`
	Format           string                 `json:"format,omitempty"` // "A4", "Letter", ...
	Margin           *Margin                `json:"margin,omitempty"`
	Landscape        *bool                  `json:"landscape,omitempty"`
	UsePrintMedia    *bool                  `json:"use_print_media,omitempty"`
	WaitForSelector  string                 `json:"wait_for_selector,omitempty"`
	WaitForMs        *int                   `json:"wait_for_ms,omitempty"`
	WaitForExpr      string                 `json:"wait_for_expression,omitempty"`
	Async            *bool                  `json:"async,omitempty"`
	WebhookURL       string                 `json:"webhook_url,omitempty"`
	WebhookSecretID  string                 `json:"webhook_secret_id,omitempty"`
	DestinationID    string                 `json:"destination_id,omitempty"`
	IsHIPAA          *bool                  `json:"is_hipaa,omitempty"`
	Watermark        map[string]any         `json:"watermark,omitempty"`
	Encryption       map[string]any         `json:"encryption,omitempty"`
	Metadata         map[string]any         `json:"metadata,omitempty"`
}

// ConvertImageParams are the request params for client.Convert.Image.
type ConvertImageParams struct {
	Source         Source         `json:"source"`
	TargetFormat   string         `json:"target_format"` // "png" | "jpeg" | "webp"
	Viewport       map[string]int `json:"viewport,omitempty"`
	FullPage       *bool          `json:"full_page,omitempty"`
	Quality        *int           `json:"quality,omitempty"`
	Async          *bool          `json:"async,omitempty"`
	WebhookURL     string         `json:"webhook_url,omitempty"`
	DestinationID  string         `json:"destination_id,omitempty"`
}

// ConvertTextParams are the request params for client.Convert.Text.
type ConvertTextParams struct {
	Source   Source `json:"source"`
	Readable *bool  `json:"readable,omitempty"`
}

// ConvertMarkdownParams are the request params for client.Convert.Markdown.
type ConvertMarkdownParams struct {
	Source         Source `json:"source"`
	PreserveImages *bool  `json:"preserve_images,omitempty"`
}

// Template represents a stored render template.
type Template struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateTemplateParams are the request params for Templates.Create.
type CreateTemplateParams struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body"`
}

// UpdateTemplateParams are the request params for Templates.Update.
type UpdateTemplateParams struct {
	Name        *string `json:"name,omitempty"`
	Description *string `json:"description,omitempty"`
	Body        *string `json:"body,omitempty"`
}

// Job is the state of an async-mode submission.
type Job struct {
	ID                 string     `json:"id"`
	Status             string     `json:"status"` // queued | running | succeeded | failed
	Endpoint           string     `json:"endpoint"`
	CreatedAt          time.Time  `json:"created_at"`
	CompletedAt        *time.Time `json:"completed_at,omitempty"`
	OutputURL          string     `json:"output_url,omitempty"`
	OutputURLExpiresAt *time.Time `json:"output_url_expires_at,omitempty"`
	OutputSizeBytes    *int64     `json:"output_size_bytes,omitempty"`
	Error              *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// WebhookSecret describes a stored signing secret.
type WebhookSecret struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

// WebhookSecretWithKey is returned by Create and contains the plaintext signing secret (shown once).
type WebhookSecretWithKey struct {
	WebhookSecret
	Secret string `json:"secret"`
}

// CreateWebhookSecretParams are the params for WebhookSecrets.Create.
type CreateWebhookSecretParams struct {
	Name string `json:"name"`
}

// ---------------------------------------------------------------------------
// Internal HTTP plumbing
// ---------------------------------------------------------------------------

func (c *Client) do(ctx context.Context, method, path string, body any, dst any, binary bool) (raw []byte, requestID string, err error) {
	var bodyReader io.Reader
	if body != nil {
		b, jErr := json.Marshal(body)
		if jErr != nil {
			return nil, "", fmt.Errorf("pdfsub: marshal body: %w", jErr)
		}
		bodyReader = bytes.NewReader(b)
	}

	attempt := 0
	for {
		attempt++
		req, rErr := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
		if rErr != nil {
			return nil, "", rErr
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if method == http.MethodPost {
			req.Header.Set("Idempotency-Key", newIdempotencyKey())
		}

		resp, hErr := c.httpClient.Do(req)
		if hErr != nil {
			if attempt > c.maxRetries {
				return nil, "", fmt.Errorf("pdfsub: request failed after %d attempts: %w", attempt, hErr)
			}
			sleep(ctx, backoff(attempt, 0))
			continue
		}
		raw, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		requestID = resp.Header.Get("X-Request-Id")

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			if binary {
				return raw, requestID, nil
			}
			if dst != nil && len(raw) > 0 {
				if jErr := json.Unmarshal(raw, dst); jErr != nil {
					return raw, requestID, fmt.Errorf("pdfsub: decode response: %w", jErr)
				}
			}
			return raw, requestID, nil
		}

		isTransient := resp.StatusCode >= 500 || resp.StatusCode == 429
		if isTransient && attempt <= c.maxRetries {
			retryAfter, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			sleep(ctx, backoff(attempt, retryAfter))
			continue
		}

		apiErr := &Error{
			Status:    resp.StatusCode,
			RequestID: requestID,
			Body:      raw,
		}
		var parsed struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &parsed) == nil {
			apiErr.Code = parsed.Error.Code
			apiErr.Message = parsed.Error.Message
		}
		if apiErr.Code == "" {
			apiErr.Code = fmt.Sprintf("http_%d", resp.StatusCode)
		}
		if apiErr.Message == "" {
			apiErr.Message = fmt.Sprintf("PDFSub API returned %d", resp.StatusCode)
		}
		if v := resp.Header.Get("Retry-After"); v != "" {
			if n, e := strconv.Atoi(v); e == nil {
				apiErr.RetryAfterSeconds = n
			}
		}
		return raw, requestID, apiErr
	}
}

func backoff(attempt int, retryAfter int) time.Duration {
	if retryAfter > 0 {
		d := time.Duration(retryAfter) * time.Second
		if d > 30*time.Second {
			d = 30 * time.Second
		}
		return d
	}
	base := time.Duration(250) * time.Millisecond
	for i := 1; i < attempt; i++ {
		base *= 2
		if base > 30*time.Second {
			base = 30 * time.Second
			break
		}
	}
	jitter := time.Duration(float64(base) * (mathrand.Float64()*0.5 - 0.25))
	if base+jitter < 0 {
		return 0
	}
	return base + jitter
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}

func newIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failure is exceedingly rare; fall back to a less-strong key.
		return fmt.Sprintf("fallback-%d", time.Now().UnixNano())
	}
	// RFC 4122 v4 variant.
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ---------------------------------------------------------------------------
// Resource clients
// ---------------------------------------------------------------------------

// ConvertResource exposes the /v1/convert/* endpoints.
type ConvertResource struct{ c *Client }

// PDF renders HTML / URL / template → PDF and returns the raw bytes.
func (r *ConvertResource) PDF(ctx context.Context, params *ConvertPDFParams) ([]byte, error) {
	raw, _, err := r.c.do(ctx, http.MethodPost, "/convert/pdf", params, nil, true)
	return raw, err
}

// Image renders HTML / URL / template → PNG / JPEG / WEBP.
func (r *ConvertResource) Image(ctx context.Context, params *ConvertImageParams) ([]byte, error) {
	raw, _, err := r.c.do(ctx, http.MethodPost, "/convert/image", params, nil, true)
	return raw, err
}

// Text renders HTML / URL / template → plain text.
func (r *ConvertResource) Text(ctx context.Context, params *ConvertTextParams) (string, error) {
	var resp struct {
		Text string `json:"text"`
	}
	_, _, err := r.c.do(ctx, http.MethodPost, "/convert/text", params, &resp, false)
	return resp.Text, err
}

// Markdown renders HTML / URL / template → Markdown.
func (r *ConvertResource) Markdown(ctx context.Context, params *ConvertMarkdownParams) (string, error) {
	var resp struct {
		Markdown string `json:"markdown"`
	}
	_, _, err := r.c.do(ctx, http.MethodPost, "/convert/markdown", params, &resp, false)
	return resp.Markdown, err
}

// TemplatesResource exposes the /v1/templates endpoints.
type TemplatesResource struct{ c *Client }

// List returns every template owned by the calling user.
func (r *TemplatesResource) List(ctx context.Context) ([]Template, error) {
	var resp struct {
		Templates []Template `json:"templates"`
	}
	_, _, err := r.c.do(ctx, http.MethodGet, "/templates", nil, &resp, false)
	return resp.Templates, err
}

// Create stores a new template and returns it (with assigned id).
func (r *TemplatesResource) Create(ctx context.Context, params *CreateTemplateParams) (*Template, error) {
	var t Template
	_, _, err := r.c.do(ctx, http.MethodPost, "/templates", params, &t, false)
	return &t, err
}

// Get retrieves a single template by id.
func (r *TemplatesResource) Get(ctx context.Context, id string) (*Template, error) {
	var t Template
	_, _, err := r.c.do(ctx, http.MethodGet, "/templates/"+id, nil, &t, false)
	return &t, err
}

// Update mutates a stored template's name, description, or body.
func (r *TemplatesResource) Update(ctx context.Context, id string, params *UpdateTemplateParams) (*Template, error) {
	var t Template
	_, _, err := r.c.do(ctx, http.MethodPut, "/templates/"+id, params, &t, false)
	return &t, err
}

// Delete removes a template by id.
func (r *TemplatesResource) Delete(ctx context.Context, id string) error {
	_, _, err := r.c.do(ctx, http.MethodDelete, "/templates/"+id, nil, nil, false)
	return err
}

// JobsResource exposes the /v1/jobs endpoints.
type JobsResource struct{ c *Client }

// Get returns the current state of a single job.
func (r *JobsResource) Get(ctx context.Context, id string) (*Job, error) {
	var j Job
	_, _, err := r.c.do(ctx, http.MethodGet, "/jobs/"+id, nil, &j, false)
	return &j, err
}

// Wait polls a job until it reaches a terminal state or the deadline expires.
// interval defaults to 2 seconds; pass 0 to use the default. The deadline
// comes from ctx — use context.WithTimeout for a hard cap.
func (r *JobsResource) Wait(ctx context.Context, id string, interval time.Duration) (*Job, error) {
	if interval == 0 {
		interval = 2 * time.Second
	}
	for {
		j, err := r.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		if j.Status == "succeeded" || j.Status == "failed" {
			return j, nil
		}
		select {
		case <-time.After(interval):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// WebhookSecretsResource exposes the /v1/webhooks/secrets endpoints.
type WebhookSecretsResource struct{ c *Client }

// List returns every webhook signing secret owned by the calling user.
func (r *WebhookSecretsResource) List(ctx context.Context) ([]WebhookSecret, error) {
	var resp struct {
		Secrets []WebhookSecret `json:"secrets"`
	}
	_, _, err := r.c.do(ctx, http.MethodGet, "/webhooks/secrets", nil, &resp, false)
	return resp.Secrets, err
}

// Create stores a new signing secret. The plaintext Secret field on the
// returned WebhookSecretWithKey is shown ONCE — store it immediately.
func (r *WebhookSecretsResource) Create(ctx context.Context, params *CreateWebhookSecretParams) (*WebhookSecretWithKey, error) {
	var s WebhookSecretWithKey
	_, _, err := r.c.do(ctx, http.MethodPost, "/webhooks/secrets", params, &s, false)
	return &s, err
}

// Delete revokes a signing secret by id.
func (r *WebhookSecretsResource) Delete(ctx context.Context, id string) error {
	_, _, err := r.c.do(ctx, http.MethodDelete, "/webhooks/secrets/"+id, nil, nil, false)
	return err
}

// ---------------------------------------------------------------------------
// Webhook signature verification
// ---------------------------------------------------------------------------

// VerifyWebhook constant-time-checks an `X-PDFSub-Signature` header value
// against the HMAC-SHA256 of the request body computed with secret.
//
//	if !pdfsub.VerifyWebhook(rawBody, signatureHeader, secret) {
//	    http.Error(w, "invalid signature", http.StatusUnauthorized)
//	    return
//	}
func VerifyWebhook(body []byte, signature string, secret string) bool {
	presented := strings.TrimPrefix(signature, "sha256=")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	computed := hex.EncodeToString(mac.Sum(nil))
	if len(presented) != len(computed) {
		return false
	}
	return hmac.Equal([]byte(presented), []byte(computed))
}
