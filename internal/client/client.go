package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// redactedAPIKey replaces the API key wherever it would otherwise appear in
// error messages (and therefore in logs).
const redactedAPIKey = "REDACTED"

// Config holds the application configuration
type Config struct {
	TautulliURL       string
	TautulliAPIKey    string
	TautulliBasePath  string
	TautulliTimeout   time.Duration
	TautulliVerifySSL bool
	// TautulliRootCAs, when set, replaces the system pool for verifying
	// Tautulli's certificate (see LoadCAPool). Ignored when TautulliVerifySSL
	// is false.
	TautulliRootCAs *x509.CertPool
}

// TautulliActivity represents the response from Tautulli's get_activity API
type TautulliActivity struct {
	StreamCount             interface{} `json:"stream_count"`
	StreamCountTranscode    interface{} `json:"stream_count_transcode"`
	StreamCountDirectPlay   interface{} `json:"stream_count_direct_play"`
	StreamCountDirectStream interface{} `json:"stream_count_direct_stream"`
	TotalBandwidth          interface{} `json:"total_bandwidth"`
	LanBandwidth            interface{} `json:"lan_bandwidth"`
	WanBandwidth            interface{} `json:"wan_bandwidth"`
	Sessions                []Session   `json:"sessions"`
}

// Session represents a single streaming session
type Session struct {
	SessionKey        interface{} `json:"session_key"`
	SessionID         interface{} `json:"session_id"`
	User              string      `json:"user"`
	FriendlyName      string      `json:"friendly_name"`
	Player            string      `json:"player"`
	Product           string      `json:"product"`
	Platform          string      `json:"platform"`
	TranscodeDecision interface{} `json:"transcode_decision"`
	State             string      `json:"state"`
	Location          interface{} `json:"location"`
	MediaType         string      `json:"media_type"`
	GrandparentTitle  string      `json:"grandparent_title"`
	Title             string      `json:"title"`
	FullTitle         string      `json:"full_title"`
	Bandwidth         interface{} `json:"bandwidth"`
	IpAddress         string      `json:"ip_address"`
}

// TautulliClient handles communication with the Tautulli API
type TautulliClient struct {
	config Config
	client *http.Client
}

// NewTautulliClient creates a new Tautulli client
func NewTautulliClient(config Config) *TautulliClient {
	transport := &http.Transport{
		DisableKeepAlives: true,
	}
	switch {
	case !config.TautulliVerifySSL:
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- explicit opt-out via TAUTULLI_VERIFY_SSL=false
	case config.TautulliRootCAs != nil:
		transport.TLSClientConfig = &tls.Config{RootCAs: config.TautulliRootCAs, MinVersion: tls.VersionTLS12}
	}

	return &TautulliClient{
		config: config,
		client: &http.Client{
			Transport: transport,
			Timeout:   config.TautulliTimeout,
		},
	}
}

// APIResponse wraps Tautulli's generic API envelope
type APIResponse struct {
	Response struct {
		Result  string          `json:"result"`
		Message string          `json:"message"`
		Data    json.RawMessage `json:"data"`
	} `json:"response"`
}

// GetActivity fetches current activity from Tautulli
func (c *TautulliClient) GetActivity(ctx context.Context) (*TautulliActivity, error) {
	query := url.Values{}
	query.Set("apikey", c.config.TautulliAPIKey)
	query.Set("cmd", "get_activity")
	requestURL := fmt.Sprintf("%s%s/api/v2?%s",
		c.config.TautulliURL, c.config.TautulliBasePath, query.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", c.redactError(err))
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", c.redactError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var apiResponse APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResponse); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	if apiResponse.Response.Result != "success" {
		return nil, fmt.Errorf("tautulli API error: %s", apiResponse.Response.Message)
	}

	var activity TautulliActivity
	if err := json.Unmarshal(apiResponse.Response.Data, &activity); err != nil {
		return nil, fmt.Errorf("failed to decode activity data: %w", err)
	}

	return &activity, nil
}

// redactError removes the API key from an error before it is returned to
// callers, which log it. Errors from net/http embed the full request URL,
// including the apikey query parameter, so they would otherwise leak the key.
func (c *TautulliClient) redactError(err error) error {
	if err == nil || c.config.TautulliAPIKey == "" {
		return err
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		redacted := *urlErr
		redacted.URL = c.redact(urlErr.URL)
		if redacted.Err != nil && strings.Contains(redacted.Err.Error(), c.config.TautulliAPIKey) {
			redacted.Err = errors.New(c.redact(redacted.Err.Error()))
		}
		return &redacted
	}

	if strings.Contains(err.Error(), c.config.TautulliAPIKey) {
		return errors.New(c.redact(err.Error()))
	}
	return err
}

// redact replaces every occurrence of the API key (raw and query-escaped).
func (c *TautulliClient) redact(s string) string {
	key := c.config.TautulliAPIKey
	s = strings.ReplaceAll(s, key, redactedAPIKey)
	if escaped := url.QueryEscape(key); escaped != key {
		s = strings.ReplaceAll(s, escaped, redactedAPIKey)
	}
	return s
}
