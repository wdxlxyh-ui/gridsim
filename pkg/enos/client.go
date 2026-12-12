// Package enos connects GridSim to EnOS TSDB. It manages EnOS projects (connection
// plus point list), and provides realtime-follow and historical-replay data feeds.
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

// CST is the time zone EnOS uses for startTime/endTime and localtime fields.
var CST = time.FixedZone("CST", 8*3600)

// TimeLayout is the layout EnOS expects for startTime/endTime.
const TimeLayout = "2006-01-02 15:04:05"

// DefaultPageSize is the page size requested per TSDB call.
const DefaultPageSize = 10000

// Client is an EnOS TSDB API client. It caches the access token and signs requests.
type Client struct {
	baseURL      string // e.g. "https://ag-cn5.envisioniot.com"; overridable in tests
	apigwAddress string
	appKey       string
	appSecret    string
	orgID        string

	tokenMu     sync.Mutex
	accessToken string
	tokenExpire int64 // milliseconds since epoch

	httpClient *http.Client
	now        func() time.Time
}

// NewClient creates a client for one EnOS project.
func NewClient(apigwAddress, appKey, appSecret, orgID string) *Client {
	return &Client{
		baseURL:      "https://" + apigwAddress,
		apigwAddress: apigwAddress,
		appKey:       appKey,
		appSecret:    appSecret,
		orgID:        orgID,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		now:          time.Now,
	}
}

// SetHTTPClient replaces the HTTP client (tests).
func (c *Client) SetHTTPClient(hc *http.Client) { c.httpClient = hc }

// SetBaseURL replaces the scheme and host used for API calls (tests).
func (c *Client) SetBaseURL(base string) { c.baseURL = strings.TrimRight(base, "/") }

// TSDBResponse is the envelope returned by the TSDB AI endpoint.
type TSDBResponse struct {
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Status int    `json:"status"`
	Data   struct {
		Items []TSDBItem `json:"items"`
	} `json:"data"`
}

// TSDBItem is one record. Point values are stored under their point ID key, next to
// assetId, timestamp (ms) and localtime. Points holds the point-ID keys only.
type TSDBItem struct {
	AssetID   string
	Timestamp int64
	LocalTime string
	Points    map[string]interface{}
}

// UnmarshalJSON splits metadata fields from point-ID fields.
func (item *TSDBItem) UnmarshalJSON(data []byte) error {
	var raw map[string]interface{}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	item.Points = make(map[string]interface{}, len(raw))
	for key, value := range raw {
		switch key {
		case "assetId":
			item.AssetID, _ = value.(string)
		case "timestamp":
			if f, ok := value.(float64); ok {
				item.Timestamp = int64(f)
			}
		case "localtime":
			item.LocalTime, _ = value.(string)
		default:
			item.Points[key] = value
		}
	}
	return nil
}

// tokenResponse is the token API envelope.
type tokenResponse struct {
	Status int    `json:"status"`
	Code   int    `json:"code"`
	Msg    string `json:"msg"`
	Data   struct {
		AccessToken string `json:"accessToken"`
		Expire      int64  `json:"expire"`
	} `json:"data"`
}

func (c *Client) generateEncryption(timestamp int64) string {
	raw := fmt.Sprintf("%s%d%s", c.appKey, timestamp, c.appSecret)
	hash := sha256.Sum256([]byte(raw))
	return strings.ToLower(hex.EncodeToString(hash[:]))
}

func (c *Client) generateSignature(accessToken, paramsData string, timestamp int64) string {
	signData := fmt.Sprintf("%s%s%d%s", accessToken, paramsData, timestamp, c.appSecret)
	hash := sha256.Sum256([]byte(signData))
	return strings.ToLower(hex.EncodeToString(hash[:]))
}

// buildParamsData builds the sorted query-parameter string plus body used by the signature.
func (c *Client) buildParamsData(requestURL string, body string) string {
	parsed, err := url.Parse(requestURL)
	if err != nil {
		return body
	}
	query := parsed.Query()
	keys := make([]string, 0, len(query))
	for k := range query {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	for _, k := range keys {
		if values := query[k]; len(values) > 0 {
			sb.WriteString(k)
			sb.WriteString(values[0])
		}
	}
	sb.WriteString(body)
	return sb.String()
}

// ensureToken returns a valid token, refreshing it when it is missing or within 60 s of expiry.
func (c *Client) ensureToken() (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	now := c.now().UnixMilli()
	if c.accessToken != "" && now < c.tokenExpire-60000 {
		return c.accessToken, nil
	}

	timestamp := now
	payload, err := json.Marshal(map[string]interface{}{
		"appKey":     c.appKey,
		"encryption": c.generateEncryption(timestamp),
		"timestamp":  timestamp,
	})
	if err != nil {
		return "", fmt.Errorf("marshal token request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/apim-token-service/v2.0/token/get", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	body, err := c.do(req)
	if err != nil {
		return "", fmt.Errorf("token request failed: %w", err)
	}

	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return "", fmt.Errorf("parse token response: %w", err)
	}
	if tr.Code != 0 || tr.Data.AccessToken == "" {
		return "", fmt.Errorf("token request rejected (code %d): %s", tr.Code, tr.Msg)
	}

	c.accessToken = tr.Data.AccessToken
	c.tokenExpire = tr.Data.Expire
	slog.Info("EnOS client: token obtained", "apigw", c.apigwAddress)
	return c.accessToken, nil
}

// do executes a request and returns the body. Non-2xx responses become errors.
func (c *Client) do(req *http.Request) ([]byte, error) {
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		snippet := string(body)
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, snippet)
	}
	return body, nil
}

// callAPI sends an authenticated POST to EnOS.
func (c *Client) callAPI(requestURL string, body map[string]interface{}) ([]byte, error) {
	accessToken, err := c.ensureToken()
	if err != nil {
		return nil, err
	}

	timestamp := c.now().UnixMilli()
	bodyBytes, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request body: %w", err)
	}

	paramsData := c.buildParamsData(requestURL, string(bodyBytes))
	req, err := http.NewRequest(http.MethodPost, requestURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apim-accesstoken", accessToken)
	req.Header.Set("apim-signature", c.generateSignature(accessToken, paramsData, timestamp))
	req.Header.Set("apim-timestamp", strconv.FormatInt(timestamp, 10))

	return c.do(req)
}

// Ping checks that the connection credentials are accepted by EnOS.
func (c *Client) Ping() error {
	c.tokenMu.Lock()
	c.accessToken = ""
	c.tokenMu.Unlock()
	_, err := c.ensureToken()
	return err
}

// GetAIData calls the TSDB AI endpoint for a comma-separated list of assets and points.
// Times are sent in CST, the zone EnOS uses.
func (c *Client) GetAIData(assetIDs, pointIDs string, start, end time.Time, pageSize int) (*TSDBResponse, error) {
	apiURL := fmt.Sprintf("%s/tsdb-service/v2.1/ai?orgId=%s", c.baseURL, url.QueryEscape(c.orgID))
	body := map[string]interface{}{
		"assetIds":  assetIDs,
		"pointIds":  pointIDs,
		"startTime": start.In(CST).Format(TimeLayout),
		"endTime":   end.In(CST).Format(TimeLayout),
		"pageSize":  pageSize,
	}

	raw, err := c.callAPI(apiURL, body)
	if err != nil {
		return nil, err
	}
	var resp TSDBResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("parse TSDB response: %w", err)
	}
	code := resp.Code
	if code == 0 && resp.Status != 0 {
		code = resp.Status
	}
	if code != 0 {
		return nil, fmt.Errorf("TSDB error (code %d): %s", code, resp.Msg)
	}
	return &resp, nil
}

// FetchPoint returns the samples of one asset point in [start, end], sorted by time.
// truncated reports that the page was full, so some samples may be missing.
func (c *Client) FetchPoint(assetID, pointID string, start, end time.Time) (points []DataPoint, truncated bool, err error) {
	resp, err := c.GetAIData(assetID, pointID, start, end, DefaultPageSize)
	if err != nil {
		return nil, false, err
	}
	points = ParsePointSamples(resp.Data.Items, pointID)
	return points, len(resp.Data.Items) >= DefaultPageSize, nil
}
