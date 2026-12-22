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

// Tautulli API commands called by the exporter.
const (
	CmdGetActivity  = "get_activity"
	CmdGetLibraries = "get_libraries"
	CmdServerStatus = "server_status"
)

// Library is one Plex library returned by get_libraries. Counts are strings
// or numbers depending on the Tautulli version; ParentCount and ChildCount are
// only set for some section types (show: seasons/episodes, artist:
// albums/tracks, photo).
type Library struct {
	SectionID   interface{} `json:"section_id"`
	SectionName string      `json:"section_name"`
	SectionType string      `json:"section_type"`
	Count       interface{} `json:"count"`
	ParentCount interface{} `json:"parent_count"`
	ChildCount  interface{} `json:"child_count"`
}

// ServerStatus is Tautulli's view of its connection to the Plex server
// (server_status).
type ServerStatus struct {
	Connected bool `json:"connected"`
}

// GetActivity fetches current activity from Tautulli
func (c *TautulliClient) GetActivity(ctx context.Context) (*TautulliActivity, error) {
	var activity TautulliActivity
	if err := c.call(ctx, CmdGetActivity, &activity); err != nil {
		return nil, err
	}
	return &activity, nil
}

// GetLibraries fetches the Plex libraries and their item counts.
func (c *TautulliClient) GetLibraries(ctx context.Context) ([]Library, error) {
	var libraries []Library
	if err := c.call(ctx, CmdGetLibraries, &libraries); err != nil {
		return nil, err
	}
	return libraries, nil
}

// GetServerStatus reports whether Tautulli is connected to the Plex server.
func (c *TautulliClient) GetServerStatus(ctx context.Context) (*ServerStatus, error) {
	var status ServerStatus
	if err := c.call(ctx, CmdServerStatus, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

// call runs an API command and decodes its data into out.
func (c *TautulliClient) call(ctx context.Context, cmd string, out any) error {
	query := url.Values{}
	query.Set("apikey", c.config.TautulliAPIKey)
	query.Set("cmd", cmd)
	requestURL := fmt.Sprintf("%s%s/api/v2?%s",
		c.config.TautulliURL, c.config.TautulliBasePath, query.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	// An "@" outside the credentials: "user:123/x@host" parses as host "user", port 123
	if err != nil || req.URL.Host == "" || (req.URL.User == nil && strings.Contains(c.config.TautulliURL, "@")) {
		// Drop the cause: it can quote any part of the URL, password included
		return errors.New("failed to create request: invalid TAUTULLI_URL or TAUTULLI_BASE_PATH")
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to make request: %w", c.redactError(err))
	}
	defer func() { _ = resp.Body.Close() }()

	// Tautulli answers API errors with a 400 and the usual JSON envelope:
	// decode it whatever the status, to report its message.
	var apiResponse APIResponse
	decodeErr := json.NewDecoder(resp.Body).Decode(&apiResponse)

	if resp.StatusCode != http.StatusOK {
		if decodeErr == nil && apiResponse.Response.Message != "" {
			return fmt.Errorf("tautulli API error (status %d): %s", resp.StatusCode, apiResponse.Response.Message)
		}
		return fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
	if decodeErr != nil {
		return fmt.Errorf("failed to decode response: %w", decodeErr)
	}

	if apiResponse.Response.Result != "success" {
		return fmt.Errorf("tautulli API error: %s", apiResponse.Response.Message)
	}

	if err := json.Unmarshal(apiResponse.Response.Data, out); err != nil {
		return fmt.Errorf("failed to decode %s data: %w", cmd, err)
	}
	return nil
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
