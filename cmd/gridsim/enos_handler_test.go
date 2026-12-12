package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gridsim/pkg/enos"
)

const testSecret = "SECRET-WXYZ-LONG"

// stubFetcher stands in for the EnOS client.
type stubFetcher struct {
	mu       sync.Mutex
	pingErr  error
	fetchErr error
	samples  []enos.DataPoint
}

func (s *stubFetcher) FetchPoint(assetID, pointID string, start, end time.Time) ([]enos.DataPoint, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fetchErr != nil {
		return nil, false, s.fetchErr
	}
	return s.samples, false, nil
}

func (s *stubFetcher) Ping() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pingErr
}

type enosTestEnv struct {
	srv     *httptest.Server
	store   *enos.ProjectStore
	manager *enos.Manager
	stub    *stubFetcher
}

func newEnOSTestEnv(t *testing.T) *enosTestEnv {
	t.Helper()
	store, err := enos.OpenProjectStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	stub := &stubFetcher{}
	m := enos.NewManagerWithFactory(store, func(enos.Connection) enos.Fetcher { return stub })
	h := &EnOSHandler{manager: m}
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(func() {
		srv.Close()
		h.manager.Close()
	})
	return &enosTestEnv{srv: srv, store: store, manager: m, stub: stub}
}

// do sends a request and returns the status and body.
func (e *enosTestEnv) do(t *testing.T, method, path string, body interface{}) (int, string) {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rd)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(raw)
}

func projectBody(name string) map[string]interface{} {
	return map[string]interface{}{
		"name": name,
		"connection": map[string]string{
			"apigw_address": "ag-cn5.envisioniot.com",
			"org_id":        "1234567890",
			"access_key":    "AK-TEST",
			"secret_key":    testSecret,
		},
		"points": []map[string]string{
			{"name": "风机有功", "asset_id": "8nspkDLk", "point_id": "RTU.HPPC_Wind_TheoryPW", "unit": "kW"},
		},
	}
}

// createProject posts a project and returns its ID.
func (e *enosTestEnv) createProject(t *testing.T, name string) string {
	t.Helper()
	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects", projectBody(name))
	if status != http.StatusCreated {
		t.Fatalf("create: status %d body %s", status, body)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.ID == "" {
		t.Fatalf("create response: %v %s", err, body)
	}
	return out.ID
}

func TestCreateProjectHidesSecretKey(t *testing.T) {
	e := newEnOSTestEnv(t)
	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects", projectBody("赤峰"))
	if status != http.StatusCreated {
		t.Fatalf("status %d: %s", status, body)
	}
	if strings.Contains(body, testSecret) {
		t.Fatalf("response leaks the secret key: %s", body)
	}
	if !strings.Contains(body, `"secret_key_hint":"****LONG"`) || !strings.Contains(body, `"has_secret":true`) {
		t.Fatalf("masked key missing: %s", body)
	}
	if !strings.Contains(body, `"access_key":"AK-TEST"`) {
		t.Fatalf("access key should be returned for editing: %s", body)
	}
}

func TestSecretNeverAppearsInAnyResponse(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	for _, path := range []string{
		"/api/v1/enos/projects",
		"/api/v1/enos/projects/" + id,
		"/api/v1/enos/feeds",
	} {
		if _, body := e.do(t, http.MethodGet, path, nil); strings.Contains(body, testSecret) {
			t.Fatalf("GET %s leaks the secret: %s", path, body)
		}
	}
	e.do(t, http.MethodPut, "/api/v1/enos/projects/"+id, projectBody("A"))
	if _, body := e.do(t, http.MethodGet, "/api/v1/enos/projects/"+id, nil); strings.Contains(body, testSecret) {
		t.Fatalf("after PUT the secret leaks: %s", body)
	}
}

func TestCreateValidationErrorsAreReadable(t *testing.T) {
	e := newEnOSTestEnv(t)
	bad := projectBody("X")
	bad["connection"].(map[string]string)["access_key"] = ""
	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects", bad)
	if status != http.StatusBadRequest || !strings.Contains(body, "Access Key 不能为空") {
		t.Fatalf("status %d body %s", status, body)
	}
	if n := len(e.store.List()); n != 0 {
		t.Fatalf("invalid project stored: %d", n)
	}
}

func TestCreateRejectsMalformedJSON(t *testing.T) {
	e := newEnOSTestEnv(t)
	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects", "{oops")
	if status != http.StatusBadRequest || !strings.Contains(body, "invalid JSON") {
		t.Fatalf("status %d body %s", status, body)
	}
}

func TestListAndGetProjects(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")

	status, body := e.do(t, http.MethodGet, "/api/v1/enos/projects", nil)
	if status != http.StatusOK || !strings.Contains(body, id) {
		t.Fatalf("list: %d %s", status, body)
	}
	status, body = e.do(t, http.MethodGet, "/api/v1/enos/projects/"+id, nil)
	if status != http.StatusOK || !strings.Contains(body, `"asset_id":"8nspkDLk"`) {
		t.Fatalf("get: %d %s", status, body)
	}
	if status, _ := e.do(t, http.MethodGet, "/api/v1/enos/projects/missing", nil); status != http.StatusNotFound {
		t.Fatalf("missing project: status %d", status)
	}
}

func TestListEmptyReturnsEmptyArray(t *testing.T) {
	e := newEnOSTestEnv(t)
	_, body := e.do(t, http.MethodGet, "/api/v1/enos/projects", nil)
	if !strings.Contains(body, `"projects":[]`) {
		t.Fatalf("empty list must be [] not null: %s", body)
	}
}

func TestUpdateKeepsSecretWhenBlankAndInvalidatesFeeds(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")

	// A running feed built on the old connection.
	if _, err := e.manager.Acquire(enos.Request{ProjectID: id, PointID: e.firstPointID(t, id), Mode: enos.ModeRealtime}); err != nil {
		t.Fatal(err)
	}
	if n := e.manager.FeedCount(); n != 1 {
		t.Fatalf("feeds = %d", n)
	}

	upd := projectBody("A 改名")
	upd["connection"].(map[string]string)["secret_key"] = ""
	status, body := e.do(t, http.MethodPut, "/api/v1/enos/projects/"+id, upd)
	if status != http.StatusOK {
		t.Fatalf("update: %d %s", status, body)
	}
	stored, _ := e.store.Get(id)
	if stored.Connection.SecretKey != testSecret {
		t.Fatalf("blank secret_key must keep the stored key")
	}
	if stored.Name != "A 改名" {
		t.Fatalf("name not updated: %q", stored.Name)
	}
	if n := e.manager.FeedCount(); n != 0 {
		t.Fatalf("feeds must be stopped after the project changes, count = %d", n)
	}
}

func (e *enosTestEnv) firstPointID(t *testing.T, projectID string) string {
	t.Helper()
	p, ok := e.store.Get(projectID)
	if !ok || len(p.Points) == 0 {
		t.Fatal("project has no points")
	}
	return p.Points[0].ID
}

func TestUpdateErrors(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")

	bad := projectBody("")
	status, body := e.do(t, http.MethodPut, "/api/v1/enos/projects/"+id, bad)
	if status != http.StatusBadRequest || !strings.Contains(body, "项目名称不能为空") {
		t.Fatalf("invalid update: %d %s", status, body)
	}
	if stored, _ := e.store.Get(id); stored.Name != "A" {
		t.Fatal("invalid update must not change the project")
	}
	if status, _ := e.do(t, http.MethodPut, "/api/v1/enos/projects/nope", projectBody("x")); status != http.StatusNotFound {
		t.Fatalf("unknown id: %d", status)
	}
}

func TestDeleteProject(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	if status, body := e.do(t, http.MethodDelete, "/api/v1/enos/projects/"+id, nil); status != http.StatusOK {
		t.Fatalf("delete: %d %s", status, body)
	}
	if status, _ := e.do(t, http.MethodGet, "/api/v1/enos/projects/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("get after delete: %d", status)
	}
	if status, _ := e.do(t, http.MethodDelete, "/api/v1/enos/projects/"+id, nil); status != http.StatusNotFound {
		t.Fatalf("second delete: %d", status)
	}
}

func TestTestConnectionEndpoint(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")

	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects/"+id+"/test-connection", nil)
	if status != http.StatusOK || !strings.Contains(body, `"ok":true`) {
		t.Fatalf("ok case: %d %s", status, body)
	}

	e.stub.mu.Lock()
	e.stub.pingErr = errors.New("token request rejected (code 40100): bad key")
	e.stub.mu.Unlock()
	status, body = e.do(t, http.MethodPost, "/api/v1/enos/projects/"+id+"/test-connection", nil)
	if status != http.StatusBadGateway || !strings.Contains(body, "40100") {
		t.Fatalf("failure case: %d %s", status, body)
	}
	if strings.Contains(body, testSecret) {
		t.Fatalf("error leaks the secret: %s", body)
	}
	if status, _ := e.do(t, http.MethodPost, "/api/v1/enos/projects/nope/test-connection", nil); status != http.StatusNotFound {
		t.Fatalf("unknown project: %d", status)
	}
	if status, _ := e.do(t, http.MethodGet, "/api/v1/enos/projects/"+id+"/test-connection", nil); status != http.StatusMethodNotAllowed {
		t.Fatalf("GET on action: %d", status)
	}
}

func TestTestPointEndpointReturnsSamples(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	e.stub.mu.Lock()
	e.stub.samples = []enos.DataPoint{{Timestamp: 1000, Value: 3}, {Timestamp: 2000, Value: 3.5}}
	e.stub.mu.Unlock()

	status, body := e.do(t, http.MethodPost, "/api/v1/enos/projects/"+id+"/test-point",
		map[string]interface{}{"asset_id": "8nspkDLk", "point_id": "RTU.HPPC_Wind_TheoryPW"})
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var res struct {
		Count  int `json:"count"`
		Latest struct {
			Value float64 `json:"value"`
		} `json:"latest"`
		Samples []struct {
			LocalTime string `json:"localtime"`
		} `json:"samples"`
	}
	if err := json.Unmarshal([]byte(body), &res); err != nil {
		t.Fatal(err)
	}
	if res.Count != 2 || res.Latest.Value != 3.5 || len(res.Samples) != 2 || res.Samples[0].LocalTime == "" {
		t.Fatalf("result = %+v", res)
	}
}

func TestTestPointEndpointValidation(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	path := "/api/v1/enos/projects/" + id + "/test-point"

	cases := []struct {
		name   string
		body   interface{}
		status int
		want   string
	}{
		{"missing asset", map[string]string{"point_id": "P"}, http.StatusBadRequest, "不能为空"},
		{"missing point", map[string]string{"asset_id": "A"}, http.StatusBadRequest, "不能为空"},
		{"window too big", map[string]interface{}{"asset_id": "A", "point_id": "P", "window_minutes": 61}, http.StatusBadRequest, "不能超过 60"},
		{"bad json", "{", http.StatusBadRequest, "invalid JSON"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := e.do(t, http.MethodPost, path, tc.body)
			if status != tc.status || !strings.Contains(body, tc.want) {
				t.Fatalf("status %d body %s", status, body)
			}
		})
	}

	if status, _ := e.do(t, http.MethodPost, "/api/v1/enos/projects/nope/test-point",
		map[string]string{"asset_id": "A", "point_id": "P"}); status != http.StatusNotFound {
		t.Fatalf("unknown project: %d", status)
	}

	e.stub.mu.Lock()
	e.stub.fetchErr = errors.New("HTTP 502: gateway")
	e.stub.mu.Unlock()
	status, body := e.do(t, http.MethodPost, path, map[string]string{"asset_id": "A", "point_id": "P"})
	if status != http.StatusBadGateway || !strings.Contains(body, "拉取测点数据失败") {
		t.Fatalf("fetch failure: %d %s", status, body)
	}
}

func TestFeedsEndpointListsActiveFeeds(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	status, body := e.do(t, http.MethodGet, "/api/v1/enos/feeds", nil)
	if status != http.StatusOK || !strings.Contains(body, `"count":0`) {
		t.Fatalf("empty feeds: %d %s", status, body)
	}
	if _, err := e.manager.Acquire(enos.Request{ProjectID: id, PointID: e.firstPointID(t, id), Mode: enos.ModeRealtime}); err != nil {
		t.Fatal(err)
	}
	_, body = e.do(t, http.MethodGet, "/api/v1/enos/feeds", nil)
	if !strings.Contains(body, `"count":1`) || !strings.Contains(body, `"mode":"realtime"`) {
		t.Fatalf("feeds after acquire: %s", body)
	}
}

func TestMethodAndRouteErrors(t *testing.T) {
	e := newEnOSTestEnv(t)
	id := e.createProject(t, "A")
	cases := []struct {
		method, path string
		want         int
	}{
		{http.MethodPatch, "/api/v1/enos/projects", http.StatusMethodNotAllowed},
		{http.MethodDelete, "/api/v1/enos/projects", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/enos/feeds", http.StatusMethodNotAllowed},
		{http.MethodGet, "/api/v1/enos/projects/" + id + "/test-point", http.StatusMethodNotAllowed},
		{http.MethodPost, "/api/v1/enos/projects/" + id + "/unknown", http.StatusNotFound},
		{http.MethodPatch, "/api/v1/enos/projects/" + id, http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		if status, body := e.do(t, tc.method, tc.path, nil); status != tc.want {
			t.Errorf("%s %s: status %d (%s), want %d", tc.method, tc.path, status, body, tc.want)
		}
	}
}

func TestHandlerReportsStoreLoadFailure(t *testing.T) {
	h := &EnOSHandler{initErr: errors.New("parse projects.json: unexpected end")}
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/v1/enos/projects")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(raw), "parse projects.json") {
		t.Fatalf("status %d body %s", resp.StatusCode, raw)
	}
}
