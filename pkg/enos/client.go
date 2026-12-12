// Package enos provides EnOS TSDB client and replay provider for GridSim.
// It supports real-time data fetching and historical replay from EnOS platform.
package enos

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Client is an EnOS TSDB API client that handles authentication and data fetching.
type Client struct {
	apigwAddress string
	appKey       string
	appSecret    string
	orgID        string

	accessToken string
	tokenExpire int64
	tokenMu     sync.RWMutex

	httpClient *http.Client
}

// NewClient creates a new EnOS TSDB client.
func NewClient(apigwAddress, appKey, appSecret, orgID string) *Client {
	return &Client{
		apigwAddress: apigwAddress,
		appKey:       appKey,
		appSecret:    appSecret,
		orgID:        orgID,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
	}
}

// TSDBResponse represents the response from EnOS TSDB API.
type TSDBResponse struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Status int    `json:"status"` // Alternative field name
	Data   struct {
		Items []TSDBItem `json:"items"`
	} `json:"data"`
}

// TSDBItem represents a single data item from TSDB.
type TSDBItem struct {
	AssetID   string                 `json:"assetId"`
	Timestamp int64                  `json:"timestamp"` // Milliseconds
	LocalTime string                 `json:"localtime"` // Alternative: local time string
	Points    map[string]interface{} `json:"-"`        // Dynamic point values
}

// UnmarshalJSON customizes JSON unmarshaling to handle dynamic point fields.
func (item *TSDBItem) UnmarshalJSON(data []byte) error {
	type Alias TSDBItem
	aux := &struct {
		*Alias
	}{
		Alias: (*Alias)(item),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Parse remaining fields as points
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	item.Points = make(map[string]interface{})
	for key, value := range raw {
		switch key {
		case "assetId", "timestamp", "localtime":
			// Skip metadata fields
		default:
			item.Points[key] = value
		}
	}

	return nil
}

// TokenResponse represents the token API response.
type TokenResponse struct {
	Status int `json:"status"`
	Code   int `json:"code"`
	Msg    string `json:"msg"`
	Data   struct {
		AccessToken string `json:"accessToken"`
		Expire      int64  `json:"expire"`
	} `json:"data"`
}

// generateEncryption generates SHA256 hash for token request.
func (c *Client) generateEncryption(timestamp int64) string {
	raw := fmt.Sprintf("%s%d%s", c.appKey, timestamp, c.appSecret)
	hash := sha256.Sum256([]byte(raw))
	return strings.ToLower(hex.EncodeToString(hash[:]))
}

// generateSignature generates SHA256 signature for API request.
func (c *Client) generateSignature(accessToken, paramsData string, timestamp int64) string {
	signData := fmt.Sprintf("%s%s%d%s", accessToken, paramsData, timestamp, c.appSecret)
	hash := sha256.Sum256([]byte(signData))
	return strings.ToLower(hex.EncodeToString(hash[:]))
}

// buildParamsData builds sorted parameter string for signature.
func (c *Client) buildParamsData(requestURL string, body string) string {
	parsed, err := url.Parse(requestURL)
	if err != nil {
		return body
	}

	query := parsed.Query()
	var keys []string
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var paramsStr strings.Builder
	for _, k := range keys {
		values := query[k]
		if len(values) > 0 {
			paramsStr.WriteString(k)
			paramsStr.WriteString(values[0])
		}
	}

	if body != "" {
		paramsStr.WriteString(body)
	}

	return paramsStr.String()
}

// ensureToken ensures we have a valid access token.
func (c *Client) ensureToken() error {
	c.tokenMu.RLock()
	now := time.Now().UnixMilli()
	if c.accessToken != "" && c.tokenExpire > 0 && now < c.tokenExpire-60000 {
		c.tokenMu.RUnlock()
		return nil
	}
	c.tokenMu.RUnlock()

	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	// Double check after acquiring write lock
	now = time.Now().UnixMilli()
	if c.accessToken != "" && c.tokenExpire > 0 && now < c.tokenExpire-60000 {
		return nil
	}

	// Request new token
	timestamp := time.Now().UnixMilli()
	encryption := c.generateEncryption(timestamp)

	tokenURL := fmt.Sprintf("https://%s/apim-token-service/v2.0/token/get", c.apigwAddress)
	payload := map[string]interface{}{
		"appKey":     c.appKey,
		"encryption": encryption,
		"timestamp":  timestamp,
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal token request: %w", err)
	}

	req, err := http.NewRequest("POST", tokenURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("failed to create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("token request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("failed to read token response: %w", err)
	}

	var tokenResp TokenResponse
	if err := json.Unmarshal(respBody, &tokenResp); err != nil {
		return fmt.Errorf("failed to parse token response: %w", err)
	}

	if tokenResp.Status != 0 && tokenResp.Code != 0 {
		return fmt.Errorf("token request failed: %s", tokenResp.Msg)
	}

	c.accessToken = tokenResp.Data.AccessToken
	c.tokenExpire = tokenResp.Data.Expire

	slog.Info("EnOS client: token obtained successfully")
	return nil
}

// callAPI makes an authenticated API call to EnOS.
func (c *Client) callAPI(requestURL string, body map[string]interface{}) ([]byte, error) {
	if err := c.ensureToken(); err != nil {
		return nil, err
	}

	c.tokenMu.RLock()
	accessToken := c.accessToken
	c.tokenMu.RUnlock()

	timestamp := time.Now().UnixMilli()
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}
	bodyStr := string(bodyBytes)

	paramsData := c.buildParamsData(requestURL, bodyStr)
	signature := c.generateSignature(accessToken, paramsData, timestamp)

	req, err := http.NewRequest("POST", requestURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apim-accesstoken", accessToken)
	req.Header.Set("apim-signature", signature)
	req.Header.Set("apim-timestamp", strconv.FormatInt(timestamp, 10))

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("API request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	return respBody, nil
}

// GetAIData fetches AI (analog input) data from EnOS TSDB.
// assetIDs: comma-separated asset IDs
// pointIDs: comma-separated point IDs
// startTime, endTime: format "2006-01-02 15:04:05"
func (c *Client) GetAIData(assetIDs, pointIDs, startTime, endTime string, pageSize int) (*TSDBResponse, error) {
	apiURL := fmt.Sprintf("https://%s/tsdb-service/v2.1/ai?orgId=%s", c.apigwAddress, c.orgID)

	body := map[string]interface{}{
		"assetIds":  assetIDs,
		"pointIds":  pointIDs,
		"startTime": startTime,
		"endTime":   endTime,
		"pageSize":  pageSize,
	}

	respBody, err := c.callAPI(apiURL, body)
	if err != nil {
		return nil, err
	}

	var tsdbResp TSDBResponse
	if err := json.Unmarshal(respBody, &tsdbResp); err != nil {
		return nil, fmt.Errorf("failed to parse TSDB response: %w", err)
	}

	return &tsdbResp, nil
}

// SetHTTPClient allows setting a custom HTTP client (for testing).
func (c *Client) SetHTTPClient(client *http.Client) {
	c.httpClient = client
}
