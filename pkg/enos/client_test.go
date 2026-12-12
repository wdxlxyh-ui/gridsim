package enos

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testAK    = "test-ak"
	testSK    = "test-sk-secret"
	testOrg   = "org-123"
	testToken = "tok-abc"
)

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// fakeEnOS serves the token endpoint and the TSDB AI endpoint. It verifies the signature the
// same way the platform does and records the requests it saw.
type fakeEnOS struct {
	t *testing.T

	mu          sync.Mutex
	tokenCalls  int
	aiCalls     int
	lastBody    map[string]interface{}
	tokenStatus int
	tokenCode   int
	aiCode      int
	aiItems     func(body map[string]interface{}) []interface{}
	aiStatus    int
}

func newFakeEnOS(t *testing.T) (*fakeEnOS, *httptest.Server, *Client) {
	f := &fakeEnOS{
		t:           t,
		tokenStatus: http.StatusOK,
		aiStatus:    http.StatusOK,
		aiItems: func(body map[string]interface{}) []interface{} {
			return []interface{}{
				map[string]interface{}{"P1": 3.0, "assetId": "A1", "timestamp": 1000, "localtime": "2026-12-13 02:37:52"},
			}
		},
	}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	c := NewClient("ag.example.test", testAK, testSK, testOrg)
	c.SetBaseURL(srv.URL)
	return f, srv, c
}

// update changes the fake's behaviour under the lock, because the server reads it concurrently.
func (f *fakeEnOS) update(fn func(f *fakeEnOS)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *fakeEnOS) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	switch {
	case r.URL.Path == "/apim-token-service/v2.0/token/get":
		f.mu.Lock()
		f.tokenCalls++
		f.mu.Unlock()
		var req map[string]interface{}
		if err := json.Unmarshal(raw, &req); err != nil {
			f.t.Errorf("token body not JSON: %v", err)
		}
		ts := int64(req["timestamp"].(float64))
		if req["appKey"] != testAK {
			f.t.Errorf("token appKey = %v, want %s", req["appKey"], testAK)
		}
		if want := sha(testAK + strconv.FormatInt(ts, 10) + testSK); req["encryption"] != want {
			f.t.Errorf("token encryption mismatch")
		}
		if f.tokenStatus != http.StatusOK {
			w.WriteHeader(f.tokenStatus)
			fmt.Fprint(w, `{"msg":"server down"}`)
			return
		}
		if f.tokenCode != 0 {
			fmt.Fprintf(w, `{"code":%d,"msg":"bad key","data":{}}`, f.tokenCode)
			return
		}
		exp := time.Now().Add(time.Hour).UnixMilli()
		fmt.Fprintf(w, `{"code":0,"msg":"OK","data":{"accessToken":%q,"expire":%d}}`, testToken, exp)

	case strings.HasPrefix(r.URL.Path, "/tsdb-service/v2.1/ai"):
		f.mu.Lock()
		f.aiCalls++
		f.mu.Unlock()
		if got := r.URL.Query().Get("orgId"); got != testOrg {
			f.t.Errorf("orgId = %q, want %q", got, testOrg)
		}
		if r.Header.Get("apim-accesstoken") != testToken {
			f.t.Errorf("access token header = %q", r.Header.Get("apim-accesstoken"))
		}
		ts := r.Header.Get("apim-timestamp")
		// Signature: sha256(token + sortedQuery(k+v) + body + timestamp + secret)
		wantSig := sha(testToken + "orgId" + testOrg + string(raw) + ts + testSK)
		if got := r.Header.Get("apim-signature"); got != wantSig {
			f.t.Errorf("signature mismatch")
		}
		var body map[string]interface{}
		if err := json.Unmarshal(raw, &body); err != nil {
			f.t.Errorf("ai body not JSON: %v", err)
		}
		f.mu.Lock()
		f.lastBody = body
		code := f.aiCode
		status := f.aiStatus
		items := f.aiItems(body)
		f.mu.Unlock()
		if status != http.StatusOK {
			w.WriteHeader(status)
			fmt.Fprint(w, "gateway trouble")
			return
		}
		b, _ := json.Marshal(map[string]interface{}{
			"code": code, "msg": "OK", "data": map[string]interface{}{"items": items},
		})
		w.Write(b)

	default:
		http.NotFound(w, r)
	}
}

func TestFetchPointParsesSamplesAndSendsCSTWindow(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) {
		f.aiItems = func(body map[string]interface{}) []interface{} {
			return []interface{}{
				map[string]interface{}{"P1": 3.0, "assetId": "A1", "timestamp": 1000, "localtime": "x"},
				map[string]interface{}{"P1": 4.0, "assetId": "A1", "timestamp": 2000, "localtime": "y"},
			}
		}
	})
	start := time.Date(2026, 12, 13, 1, 0, 0, 0, time.UTC) // 09:00 CST
	end := start.Add(10 * time.Minute)

	pts, truncated, err := c.FetchPoint("A1", "P1", start, end)
	if err != nil {
		t.Fatalf("FetchPoint: %v", err)
	}
	assertSamples(t, pts, []DataPoint{{1000, 3}, {2000, 4}})
	if truncated {
		t.Fatalf("2 items must not be reported as truncated")
	}
	if f.lastBody["startTime"] != "2026-12-13 09:00:00" || f.lastBody["endTime"] != "2026-12-13 09:10:00" {
		t.Fatalf("times must be sent as CST: start=%v end=%v", f.lastBody["startTime"], f.lastBody["endTime"])
	}
	if f.lastBody["assetIds"] != "A1" || f.lastBody["pointIds"] != "P1" {
		t.Fatalf("asset/point not sent: %+v", f.lastBody)
	}
}

func TestFetchPointReportsTruncationWhenPageIsFull(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) {
		f.aiItems = func(body map[string]interface{}) []interface{} {
			out := make([]interface{}, 0, DefaultPageSize)
			for i := 0; i < DefaultPageSize; i++ {
				out = append(out, map[string]interface{}{"P1": float64(i), "assetId": "A1", "timestamp": 1000 + i})
			}
			return out
		}
	})
	pts, truncated, err := c.FetchPoint("A1", "P1", time.Now().Add(-time.Hour), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !truncated || len(pts) != DefaultPageSize {
		t.Fatalf("full page: truncated=%v len=%d", truncated, len(pts))
	}
}

func TestTSDBErrorCodeIsReturnedAsError(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) { f.aiCode = 40003 })
	_, _, err := c.FetchPoint("A1", "P1", time.Now().Add(-time.Minute), time.Now())
	if err == nil || !strings.Contains(err.Error(), "40003") {
		t.Fatalf("want error containing code 40003, got %v", err)
	}
}

func TestHTTPErrorIsReturnedAsError(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) { f.aiStatus = http.StatusBadGateway })
	_, _, err := c.FetchPoint("A1", "P1", time.Now().Add(-time.Minute), time.Now())
	if err == nil || !strings.Contains(err.Error(), "HTTP 502") {
		t.Fatalf("want HTTP 502 error, got %v", err)
	}
}

func TestRejectedCredentialsAreReported(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) { f.tokenCode = 40100 })
	err := c.Ping()
	if err == nil || !strings.Contains(err.Error(), "40100") {
		t.Fatalf("want token rejection, got %v", err)
	}
	if strings.Contains(err.Error(), testSK) {
		t.Fatalf("error leaks the secret key: %v", err)
	}
}

func TestTokenServerDownIsReported(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	f.update(func(f *fakeEnOS) { f.tokenStatus = http.StatusServiceUnavailable })
	if err := c.Ping(); err == nil {
		t.Fatal("want error when token endpoint is down")
	}
}

func TestPingSucceedsAndTokenIsCached(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	if err := c.Ping(); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, _, err := c.FetchPoint("A1", "P1", time.Now().Add(-time.Minute), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokenCalls != 1 {
		t.Fatalf("token requested %d times, want 1 (cached)", f.tokenCalls)
	}
	if f.aiCalls != 3 {
		t.Fatalf("ai calls = %d, want 3", f.aiCalls)
	}
}

func TestPingForcesNewTokenEachCall(t *testing.T) {
	f, _, c := newFakeEnOS(t)
	if err := c.Ping(); err != nil {
		t.Fatal(err)
	}
	if err := c.Ping(); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokenCalls != 2 {
		t.Fatalf("token calls = %d, want 2", f.tokenCalls)
	}
}

func TestSignatureHelpersMatchAlgorithm(t *testing.T) {
	c := NewClient("h", testAK, testSK, testOrg)
	if got, want := c.generateEncryption(42), sha(testAK+"42"+testSK); got != want {
		t.Fatalf("encryption = %s, want %s", got, want)
	}
	if got, want := c.generateSignature("tok", "pd", 7), sha("tok"+"pd"+"7"+testSK); got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
}
