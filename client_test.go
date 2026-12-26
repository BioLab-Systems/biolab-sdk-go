package biolabrun

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testKey = "blr_test_key"

// serverRoot is the stand-in API's address, without /v1.
var serverRoot string

// sharedRoot finds the folder holding testserver/ and testdata/: the parent in
// the biolab-sdks repository, this folder in the published Go repository.
func sharedRoot() string {
	for _, dir := range []string{".", ".."} {
		if _, err := os.Stat(filepath.Join(dir, "testserver", "server.py")); err == nil {
			return dir
		}
	}
	return ".."
}

func TestMain(m *testing.M) {
	cmd := exec.Command("python3", filepath.Join(sharedRoot(), "testserver", "server.py"), "0")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "starting testserver:", err)
		os.Exit(1)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	var port int
	if err == nil {
		_, err = fmt.Sscanf(line, "listening on %d", &port)
	}
	if err != nil {
		cmd.Process.Kill()
		fmt.Fprintln(os.Stderr, "reading testserver port:", err)
		os.Exit(1)
	}
	serverRoot = fmt.Sprintf("http://127.0.0.1:%d", port)
	code := m.Run()
	cmd.Process.Kill()
	cmd.Wait()
	os.Exit(code)
}

type logEntry struct {
	Method         string            `json:"method"`
	Path           string            `json:"path"`
	Query          map[string]string `json:"query"`
	Body           map[string]any    `json:"body"`
	Authorization  string            `json:"authorization"`
	UserAgent      string            `json:"userAgent"`
	Range          *string           `json:"range"`
	IdempotencyKey *string           `json:"idempotencyKey"`
}

func control(t *testing.T, method, path string) []byte {
	t.Helper()
	req, _ := http.NewRequest(method, serverRoot+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	return buf.Bytes()
}

func reset(t *testing.T) { control(t, http.MethodPost, "/__control/reset") }

func failNext(t *testing.T, status, count int) {
	control(t, http.MethodPost, fmt.Sprintf("/__control/fail?status=%d&count=%d", status, count))
}

func serverLog(t *testing.T) []logEntry {
	t.Helper()
	var out []logEntry
	if err := json.Unmarshal(control(t, http.MethodGet, "/__log"), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func newTestClient(t *testing.T, opts ...Option) *Client {
	t.Helper()
	reset(t)
	c, err := NewClient(append([]Option{WithAPIKey(testKey), WithBaseURL(serverRoot + "/v1")}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func apiErr(t *testing.T, err error) *APIError {
	t.Helper()
	var e *APIError
	if !errors.As(err, &e) {
		t.Fatalf("want *APIError, got %T: %v", err, err)
	}
	return e
}

var ctx = context.Background()

func TestMe(t *testing.T) {
	c := newTestClient(t)
	me, err := c.Me(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if me.Organisation.ID != "org_1" || *me.Organisation.Name != "Test lab" || me.Key.Scopes[0] != "read" || me.Key.ExpiresAt != nil {
		t.Fatalf("unexpected me: %+v", me)
	}
	log := serverLog(t)
	if len(log) != 1 || log[0].Authorization != "Bearer "+testKey || log[0].UserAgent != "biolab-sdk-go/0.1.0" || log[0].Path != "/v1/me" {
		t.Fatalf("unexpected request: %+v", log)
	}
}

func TestListPageAndIterator(t *testing.T) {
	c := newTestClient(t)
	page, err := c.ListWorkspaces(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 || page.Data[0].ID != "ws_1" || page.Next == nil || *page.Next != "p2" || page.Data[0].Description != nil {
		t.Fatalf("unexpected first page: %+v", page)
	}
	reset(t)
	var ids []string
	for ws, err := range c.ListWorkspacesAll(ctx, &ListOptions{Limit: 1}) {
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, ws.ID)
	}
	if strings.Join(ids, ",") != "ws_1,ws_2" {
		t.Fatalf("iterator gave %v", ids)
	}
	log := serverLog(t)
	if len(log) != 2 || log[1].Query["after"] != "p2" || log[1].Query["limit"] != "1" {
		t.Fatalf("unexpected requests: %+v", log)
	}
}

func TestIteratorStopsEarly(t *testing.T) {
	c := newTestClient(t)
	for range c.ListRunsAll(ctx, "ws_1", "prj_1", nil) {
		break
	}
	if n := len(serverLog(t)); n != 1 {
		t.Fatalf("breaking after one item still made %d requests", n)
	}
}

func TestEveryIterator(t *testing.T) {
	c := newTestClient(t)
	count := func(seq func(func(string, error) bool)) int {
		n := 0
		seq(func(_ string, err error) bool {
			if err != nil {
				t.Fatal(err)
			}
			n++
			return true
		})
		return n
	}
	ids := func(name string, n int) {
		if n != 2 {
			t.Errorf("%s iterated %d items, want 2", name, n)
		}
	}
	ids("projects", count(func(y func(string, error) bool) {
		for v, err := range c.ListProjectsAll(ctx, "ws_1", nil) {
			if !y(v.ID, err) {
				return
			}
		}
	}))
	ids("samples", count(func(y func(string, error) bool) {
		for v, err := range c.ListSamplesAll(ctx, "ws_1", "prj_1", nil) {
			if !y(v.ID, err) {
				return
			}
		}
	}))
	ids("files", count(func(y func(string, error) bool) {
		for v, err := range c.ListFilesAll(ctx, "ws_1", "prj_1", ListFilesParams{Area: AreaResult, Prefix: "out/"}) {
			if !y(v.Path, err) {
				return
			}
		}
	}))
	ids("runs", count(func(y func(string, error) bool) {
		for v, err := range c.ListRunsAll(ctx, "ws_1", "prj_1", nil) {
			if !y(v.ID, err) {
				return
			}
		}
	}))
	ids("events", count(func(y func(string, error) bool) {
		for v, err := range c.ListEventsAll(ctx, &ListEventsOptions{Type: EventRunFinished}) {
			if !y(v.ID, err) {
				return
			}
		}
	}))
	ids("deliveries", count(func(y func(string, error) bool) {
		for v, err := range c.ListDeliveriesAll(ctx, "whk_1", nil) {
			if !y(v.ID, err) {
				return
			}
		}
	}))
	n := 0
	for _, err := range c.ListWebhooksAll(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		n++
	}
	if n != 1 {
		t.Errorf("webhooks iterated %d items, want 1", n)
	}
	for _, e := range serverLog(t) {
		if strings.HasSuffix(e.Path, "/files") && (e.Query["area"] != "result" || e.Query["prefix"] != "out/") {
			t.Errorf("files page lost its area or prefix: %+v", e)
		}
		if e.Path == "/v1/events" && e.Query["type"] != "run.finished" {
			t.Errorf("events page lost its type: %+v", e)
		}
	}
}

func TestIteratorYieldsError(t *testing.T) {
	c := newTestClient(t, WithAPIKey("blr_wrong"))
	var got error
	for _, err := range c.ListWorkspacesAll(ctx, nil) {
		got = err
	}
	if apiErr(t, got).Status != 401 {
		t.Fatalf("want 401, got %v", got)
	}
}

func TestPathParametersAreEncoded(t *testing.T) {
	c := newTestClient(t)
	if _, err := c.GetRun(ctx, "R-0005/R1 x"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetProject(ctx, "ws_1", "prj?1"); err != nil {
		t.Fatal(err)
	}
	log := serverLog(t)
	if log[0].Path != "/v1/runs/R-0005%2FR1%20x" {
		t.Errorf("run path %q", log[0].Path)
	}
	if log[1].Path != "/v1/workspaces/ws_1/projects/prj%3F1" {
		t.Errorf("project path %q", log[1].Path)
	}
}

func TestRegisterSampleBody(t *testing.T) {
	c := newTestClient(t)
	reg, err := c.RegisterSample(ctx, "ws_1", "prj_1", SampleRegistrationInput{Code: "LAB-42"})
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Created || reg.Sample.Code != "LAB-42" {
		t.Fatalf("unexpected registration: %+v", reg)
	}
	log := serverLog(t)
	if log[0].Method != "POST" || log[0].Body["code"] != "LAB-42" {
		t.Fatalf("unexpected request: %+v", log[0])
	}
	if _, present := log[0].Body["analysis"]; present {
		t.Fatalf("empty analysis was sent: %+v", log[0].Body)
	}
}

func TestNotFound(t *testing.T) {
	c := newTestClient(t)
	_, err := c.GetWorkspace(ctx, "ws_missing")
	e := apiErr(t, err)
	if e.Status != 404 || e.Code != "not_found" || e.RequestID != "req_test" || e.Message == "" {
		t.Fatalf("unexpected error: %+v", e)
	}
}

func TestWrongKey(t *testing.T) {
	c := newTestClient(t, WithAPIKey("blr_wrong_key"))
	_, err := c.Me(ctx)
	e := apiErr(t, err)
	if e.Status != 401 || e.Code != "unauthorized" {
		t.Fatalf("unexpected error: %+v", e)
	}
	if strings.Contains(err.Error(), "blr_wrong_key") {
		t.Fatal("the key leaked into the error message")
	}
}

func TestRetries(t *testing.T) {
	c := newTestClient(t)
	failNext(t, 429, 2)
	if _, err := c.Me(ctx); err != nil {
		t.Fatalf("retries did not recover: %v", err)
	}
	if n := len(serverLog(t)); n != 3 {
		t.Fatalf("want 3 tries, got %d", n)
	}

	c = newTestClient(t, WithMaxRetries(0))
	failNext(t, 429, 2)
	_, err := c.Me(ctx)
	if e := apiErr(t, err); e.Status != 429 || e.Code != "rate_limited" {
		t.Fatalf("unexpected error: %+v", e)
	}

	c = newTestClient(t)
	failNext(t, 503, 4)
	_, err = c.Me(ctx)
	if e := apiErr(t, err); e.Status != 503 {
		t.Fatalf("unexpected error: %+v", e)
	}
	if n := len(serverLog(t)); n != 4 {
		t.Fatalf("want 4 tries at most, got %d", n)
	}
}

func TestPostRetriesOnlyWhenSafe(t *testing.T) {
	c := newTestClient(t)
	in := WebhookInput{Name: "LIMS", URL: "https://example.com/hook", Events: []string{EventRunFinished}}
	failNext(t, 503, 1)
	if _, err := c.CreateWebhook(ctx, in); apiErr(t, err).Status != 503 {
		t.Fatalf("a POST without an idempotency key was retried: %v", err)
	}

	c = newTestClient(t)
	failNext(t, 503, 1)
	wh, err := c.CreateWebhook(WithIdempotencyKey(ctx, "idem-1"), in)
	if err != nil {
		t.Fatalf("a POST with an idempotency key was not retried: %v", err)
	}
	if wh.Secret == nil || !strings.HasPrefix(*wh.Secret, "whsec_") || wh.Name != "LIMS" {
		t.Fatalf("unexpected webhook: %+v", wh)
	}
	log := serverLog(t)
	if len(log) != 2 || log[1].IdempotencyKey == nil || *log[1].IdempotencyKey != "idem-1" {
		t.Fatalf("unexpected requests: %+v", log)
	}

	c = newTestClient(t)
	failNext(t, 502, 1)
	if _, err := c.RegisterSample(ctx, "ws_1", "prj_1", SampleRegistrationInput{Code: "S-1"}); err != nil {
		t.Fatalf("registerSample is safe to repeat but was not retried: %v", err)
	}
}

func TestDownloadFile(t *testing.T) {
	c := newTestClient(t)
	b, err := c.DownloadFile(ctx, "ws_1", "prj_1", DownloadFileParams{Area: AreaResult, Path: "out/file1.txt", Generation: "1700000000000000", Start: 1, End: 3})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "ell" {
		t.Fatalf("got %q", b)
	}
	log := serverLog(t)
	if log[0].Range == nil || *log[0].Range != "bytes=1-3" || log[0].Query["generation"] != "1700000000000000" || log[0].Query["path"] != "out/file1.txt" {
		t.Fatalf("unexpected request: %+v", log[0])
	}
}

func TestDownloadToVerifiesCRC(t *testing.T) {
	old := downloadChunk
	downloadChunk = 2
	defer func() { downloadChunk = old }()
	c := newTestClient(t)
	var buf bytes.Buffer
	st, err := c.DownloadTo(ctx, "ws_1", "prj_1", FileParams{Area: AreaResult, Path: "out/file1.txt"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != "hello" || st.CRC32C != "9a71bb4c" {
		t.Fatalf("got %q, stat %+v", buf.String(), st)
	}
	var ranges []string
	for _, e := range serverLog(t) {
		if e.Range != nil {
			ranges = append(ranges, *e.Range)
		}
	}
	if strings.Join(ranges, " ") != "bytes=0-1 bytes=2-3 bytes=4-4" {
		t.Fatalf("ranges %v", ranges)
	}

	dest := filepath.Join(t.TempDir(), "file1.txt")
	if _, err := c.DownloadToFile(ctx, "ws_1", "prj_1", FileParams{Area: AreaResult, Path: "out/file1.txt"}, dest); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "hello" {
		t.Fatalf("file holds %q", b)
	}
}

func TestCRC32CBigEndianHex(t *testing.T) {
	h := fmt.Sprintf("%08x", crc32Of([]byte("hello")))
	if h != "9a71bb4c" {
		t.Fatalf("crc32c(hello) = %s", h)
	}
}

func TestEveryOperation(t *testing.T) {
	c := newTestClient(t)
	check := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := c.ListProjects(ctx, "ws_1", &ListOptions{Limit: 5})
	check("listProjects", err)
	_, err = c.ListSamples(ctx, "ws_1", "prj_1", nil)
	check("listSamples", err)
	s, err := c.GetSampleByCode(ctx, "ws_1", "prj_1", GetSampleByCodeParams{Code: "S-0009"})
	check("getSampleByCode", err)
	if err == nil && s.Code != "S-0009" {
		t.Errorf("getSampleByCode code %q", s.Code)
	}
	_, err = c.ListFiles(ctx, "ws_1", "prj_1", ListFilesParams{Area: AreaDrive})
	check("listFiles", err)
	st, err := c.StatFile(ctx, "ws_1", "prj_1", FileParams{Area: AreaDrive, Path: "a b/c.txt"})
	check("statFile", err)
	if err == nil && st.Path != "a b/c.txt" {
		t.Errorf("statFile path %q", st.Path)
	}
	l, err := c.LinkFile(ctx, "ws_1", "prj_1", LinkFileParams{Area: AreaDrive, Path: "c.txt", ExpiresMinutes: 5})
	check("linkFile", err)
	if err == nil && l.URL == "" {
		t.Error("linkFile gave no url")
	}
	up := UploadInput{Area: AreaDrive, Path: "c.txt", Size: 5, CRC32C: "9a71bb4c", SHA256: strings.Repeat("0", 64)}
	us, err := c.StartUpload(ctx, "ws_1", "prj_1", up)
	check("startUpload", err)
	if err == nil && (us.SessionURL == "" || us.Complete()) {
		t.Errorf("startUpload %+v", us)
	}
	up.TransferID = strings.Repeat("a", 64)
	us, err = c.ResumeUpload(ctx, "ws_1", "prj_1", up)
	check("resumeUpload", err)
	if err == nil && us.Offset != 2 {
		t.Errorf("resumeUpload offset %d", us.Offset)
	}
	uc, err := c.ConfirmUpload(ctx, "ws_1", "prj_1", up)
	check("confirmUpload", err)
	if err == nil && (uc.State != "complete" || uc.Ready == nil || !*uc.Ready) {
		t.Errorf("confirmUpload %+v", uc)
	}
	_, err = c.ListRuns(ctx, "ws_1", "prj_1", nil)
	check("listRuns", err)
	ev, err := c.ListEvents(ctx, nil)
	check("listEvents", err)
	if err == nil && (ev.Last == nil || *ev.Last != "evt_1") {
		t.Errorf("listEvents last %v", ev.Last)
	}
	whs, err := c.ListWebhooks(ctx, nil)
	check("listWebhooks", err)
	if err == nil && (len(whs.Data) != 1 || whs.Next != nil) {
		t.Errorf("listWebhooks %+v", whs)
	}
	_, err = c.GetWebhook(ctx, "whk_1")
	check("getWebhook", err)
	wh, err := c.UpdateWebhook(ctx, "whk_1", WebhookChange{Name: Ptr("Renamed"), Enabled: Ptr(false)})
	check("updateWebhook", err)
	if err == nil && (wh.Name != "Renamed" || wh.Enabled) {
		t.Errorf("updateWebhook %+v", wh)
	}
	check("deleteWebhook", c.DeleteWebhook(ctx, "whk_1"))
	d, err := c.SendTestEvent(ctx, "whk_1")
	check("sendTestEvent", err)
	if err == nil && d.EventID != "evt_test" {
		t.Errorf("sendTestEvent %+v", d)
	}
	rs, err := c.RotateWebhookSecret(ctx, "whk_1")
	check("rotateWebhookSecret", err)
	if err == nil && (rs.Secret == nil || rs.ID != "whk_1") {
		t.Errorf("rotateWebhookSecret %+v", rs)
	}
	_, err = c.ListDeliveries(ctx, "whk_1", nil)
	check("listDeliveries", err)
	d, err = c.Redeliver(ctx, "whk_1", "evt_7")
	check("redeliver", err)
	if err == nil && d.EventID != "evt_7" {
		t.Errorf("redeliver %+v", d)
	}

	for _, e := range serverLog(t) {
		if e.Method == "PATCH" {
			if len(e.Body) != 2 || e.Body["name"] != "Renamed" || e.Body["enabled"] != false {
				t.Errorf("patch body %+v", e.Body)
			}
		}
		if strings.HasSuffix(e.Path, "/uploads/start") {
			if _, present := e.Body["transferId"]; present {
				t.Errorf("start sent a transferId: %+v", e.Body)
			}
		}
	}
}

func TestKeyFromEnvironment(t *testing.T) {
	t.Setenv("BIOLAB_API_KEY", "")
	t.Setenv("BIOLAB_TEST_API_KEY", "")
	if _, err := NewClient(); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("want ErrNoAPIKey, got %v", err)
	}
	t.Setenv("BIOLAB_API_KEY", "blr_live")
	c, err := NewClient()
	if err != nil || c.apiKey != "blr_live" || c.baseURL != DefaultBaseURL || c.timeout != DefaultTimeout || c.maxRetries != 3 {
		t.Fatalf("live client: %+v %v", c, err)
	}
	if _, err := NewClient(WithTest()); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("test client must read BIOLAB_TEST_API_KEY only, got %v", err)
	}
	t.Setenv("BIOLAB_TEST_API_KEY", "blr_test")
	c, err = NewClient(WithTest(), WithTimeout(5*time.Second))
	if err != nil || c.apiKey != "blr_test" || c.baseURL != TestBaseURL || c.timeout != 5*time.Second {
		t.Fatalf("test client: %+v %v", c, err)
	}
}

func TestConnectionError(t *testing.T) {
	c, err := NewClient(WithAPIKey(testKey), WithBaseURL("http://127.0.0.1:1/v1"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Me(ctx)
	var ce *ConnectionError
	if !errors.As(err, &ce) || ce.Timeout {
		t.Fatalf("want a non-timeout *ConnectionError, got %T %v", err, err)
	}
	var ae *APIError
	if errors.As(err, &ae) {
		t.Fatal("a network failure must not be an *APIError")
	}
}

func TestTimeout(t *testing.T) {
	slow := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	c, err := NewClient(WithAPIKey(testKey), WithHTTPClient(slow), WithTimeout(20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Me(ctx)
	var ce *ConnectionError
	if !errors.As(err, &ce) || !ce.Timeout {
		t.Fatalf("want a timeout *ConnectionError, got %T %v", err, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
