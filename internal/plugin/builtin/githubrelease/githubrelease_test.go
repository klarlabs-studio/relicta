package githubrelease

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/relicta-tech/relicta/v4/pkg/plugin"
)

// Plainly fake: a token-shaped value would read as a leaked credential to
// secret scanners, and the step does not check the format anyway.
const testToken = "test-token-that-must-never-appear-in-output"

// fakeGitHub records what the step sent and answers like the GitHub REST API.
type fakeGitHub struct {
	t  *testing.T
	mu sync.Mutex

	createStatus int
	uploadStatus map[string]int // asset name -> status; default 201

	// existing are the releases GET /releases lists (drafts included).
	existing []map[string]any
	// raceOnCreate makes the create answer 422 already_exists and then lists
	// raceRelease, as when CI creates the release at the same moment.
	raceOnCreate bool
	raceRelease  map[string]any
	patches      int

	createBodies []map[string]any
	uploads      map[string][]byte
	authHeaders  []string
	paths        []string
}

func newFakeGitHub(t *testing.T) (*fakeGitHub, *httptest.Server) {
	t.Helper()
	f := &fakeGitHub{t: t, createStatus: http.StatusCreated, uploadStatus: map[string]int{}, uploads: map[string][]byte{}}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.authHeaders = append(f.authHeaders, r.Header.Get("Authorization"))
	f.paths = append(f.paths, r.Method+" "+r.URL.Path)

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/repos/acme/widget/releases":
		if r.URL.Query().Get("per_page") != "100" {
			f.t.Errorf("release list without per_page=100: %s", r.URL.RawQuery)
		}
		_ = json.NewEncoder(w).Encode(f.existing)
	case r.Method == http.MethodPatch || r.Method == http.MethodPut || r.Method == http.MethodDelete:
		f.patches++
		f.t.Errorf("changed an existing release: %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusMethodNotAllowed)
	case r.Method == http.MethodPost && r.URL.Path == "/api/repos/acme/widget/releases" && f.raceOnCreate:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.createBodies = append(f.createBodies, body)
		f.existing = append(f.existing, f.raceRelease)
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"message":"Validation Failed","errors":[{"resource":"Release","code":"already_exists","field":"tag_name"}]}`)
	case r.Method == http.MethodPost && r.URL.Path == "/api/repos/acme/widget/releases":
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("create body is not JSON: %v", err)
		}
		f.createBodies = append(f.createBodies, body)
		if f.createStatus != http.StatusCreated {
			w.WriteHeader(f.createStatus)
			_, _ = io.WriteString(w, `{"message":"Bad credentials","documentation_url":"https://docs.github.com/rest"}`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":42,"html_url":"https://github.com/acme/widget/releases/tag/v1.2.3","upload_url":"https://evil.example/should-not-be-used{?name,label}"}`)
		f.existing = append(f.existing, map[string]any{"id": 42, "tag_name": body["tag_name"], "html_url": "https://github.com/acme/widget/releases/tag/v1.2.3", "draft": body["draft"], "body": body["body"], "assets": []any{}})
	case r.Method == http.MethodPost && (r.URL.Path == "/uploads/repos/acme/widget/releases/42/assets" || r.URL.Path == "/uploads/repos/acme/widget/releases/7/assets"):
		name := r.URL.Query().Get("name")
		data, _ := io.ReadAll(r.Body)
		if st, ok := f.uploadStatus[name]; ok && st != http.StatusCreated {
			w.WriteHeader(st)
			_, _ = io.WriteString(w, `{"message":"Validation Failed"}`)
			return
		}
		f.uploads[name] = data
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"browser_download_url":"https://github.com/acme/widget/releases/download/v1.2.3/`+name+`"}`)
	default:
		f.t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestStep(srv *httptest.Server, dir string) *Step {
	s := New()
	s.apiBase = srv.URL + "/api/"
	s.uploadBase = srv.URL + "/uploads/"
	s.httpClient = srv.Client()
	s.workDir = dir
	s.inCI = func() bool { return true } // most tests describe the CI run
	return s
}

// onWorkstation makes the environment look like a person's computer.
func onWorkstation(t *testing.T) {
	t.Helper()
	t.Setenv("CI", "")
	t.Setenv("GITHUB_ACTIONS", "")
	t.Setenv(EnvLocal, "")
}

func releaseCtx() plugin.ReleaseContext {
	return plugin.ReleaseContext{
		Version:         "1.2.3",
		TagName:         "v1.2.3",
		RepositoryOwner: "acme",
		RepositoryName:  "widget",
		ReleaseNotes:    "## Notes\n- a fix",
		Changelog:       "changelog text",
		CommitSHA:       "0123456789abcdef0123456789abcdef01234567",
	}
}

func execute(t *testing.T, s *Step, cfg map[string]any, dryRun bool) *plugin.ExecuteResponse {
	t.Helper()
	resp, err := s.Execute(context.Background(), plugin.ExecuteRequest{
		Hook:    plugin.HookPostPublish,
		Config:  cfg,
		Context: releaseCtx(),
		DryRun:  dryRun,
	})
	if err != nil {
		t.Fatalf("Execute returned error: %v", err)
	}
	if resp == nil {
		t.Fatal("Execute returned nil response")
	}
	return resp
}

func assertNoToken(t *testing.T, resp *plugin.ExecuteResponse) {
	t.Helper()
	all := resp.Message + "\n" + resp.Error
	for k, v := range resp.Outputs {
		all += "\n" + k + "=" + toString(v)
	}
	if strings.Contains(all, testToken) {
		t.Fatalf("token leaked into the response: %q", all)
	}
}

func toString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestInfo_MatchesThePlugin(t *testing.T) {
	info := New().GetInfo()
	if info.Name != "github" {
		t.Fatalf("name = %q, want github", info.Name)
	}
	want := map[plugin.Hook]bool{plugin.HookPostPublish: true, plugin.HookOnSuccess: true, plugin.HookOnError: true}
	if len(info.Hooks) != len(want) {
		t.Fatalf("hooks = %v", info.Hooks)
	}
	for _, h := range info.Hooks {
		if !want[h] {
			t.Fatalf("unexpected hook %q", h)
		}
	}
}

func TestCreatesReleaseWithTheSameFieldsAsThePlugin(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	t.Setenv("GH_TOKEN", "")
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, map[string]any{
		"draft":                  true,
		"prerelease":             true,
		"generate_release_notes": true,
		"discussion_category":    "Announcements",
	}, false)

	if !resp.Success {
		t.Fatalf("step failed: %s", resp.Error)
	}
	if len(f.createBodies) != 1 {
		t.Fatalf("create calls = %d, want 1", len(f.createBodies))
	}
	b := f.createBodies[0]
	checks := map[string]any{
		"tag_name":                 "v1.2.3",
		"name":                     "Release 1.2.3",
		"body":                     "## Notes\n- a fix",
		"draft":                    true,
		"prerelease":               true,
		"generate_release_notes":   true,
		"discussion_category_name": "Announcements",
		"target_commitish":         "0123456789abcdef0123456789abcdef01234567",
	}
	for k, want := range checks {
		if b[k] != want {
			t.Errorf("%s = %#v, want %#v", k, b[k], want)
		}
	}
	if f.authHeaders[0] != "Bearer "+testToken {
		t.Errorf("Authorization header = %q", f.authHeaders[0])
	}
	if resp.Outputs["release_url"] != "https://github.com/acme/widget/releases/tag/v1.2.3" {
		t.Errorf("release_url = %v", resp.Outputs["release_url"])
	}
	if resp.Outputs["tag_name"] != "v1.2.3" {
		t.Errorf("tag_name = %v", resp.Outputs["tag_name"])
	}
	assertNoToken(t, resp)
}

func TestBodyFallsBackToChangelogAndDefaultsAreFalse(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	rc := releaseCtx()
	rc.ReleaseNotes = ""

	resp, err := s.Execute(context.Background(), plugin.ExecuteRequest{Hook: plugin.HookPostPublish, Config: map[string]any{"draft": false}, Context: rc})
	if err != nil || !resp.Success {
		t.Fatalf("step failed: %v %+v", err, resp)
	}
	b := f.createBodies[0]
	if b["body"] != "changelog text" {
		t.Errorf("body = %#v, want the changelog", b["body"])
	}
	for _, k := range []string{"draft", "prerelease", "generate_release_notes"} {
		if b[k] != false {
			t.Errorf("%s = %#v, want false", k, b[k])
		}
	}
	if _, ok := b["discussion_category_name"]; ok {
		t.Errorf("discussion_category_name sent without being configured")
	}
}

func TestOwnerRepoAndTokenFromConfigWin(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "env-token-not-used")
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	rc := releaseCtx()
	rc.RepositoryOwner, rc.RepositoryName = "other", "thing"

	resp, err := s.Execute(context.Background(), plugin.ExecuteRequest{
		Hook:    plugin.HookPostPublish,
		Config:  map[string]any{"owner": "acme", "repo": "widget", "token": testToken},
		Context: rc,
	})
	if err != nil || !resp.Success {
		t.Fatalf("step failed: %v %+v", err, resp)
	}
	if f.authHeaders[0] != "Bearer "+testToken {
		t.Errorf("config token not used: %q", f.authHeaders[0])
	}
}

func TestTokenOrder_GHTokenWhenGitHubTokenUnset(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, nil, false)
	if !resp.Success {
		t.Fatalf("step failed: %s", resp.Error)
	}
	if f.authHeaders[0] != "Bearer "+testToken {
		t.Errorf("GH_TOKEN not used: %q", f.authHeaders[0])
	}
}

func TestMissingTokenFailsWithoutCallingGitHub(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, nil, false)
	if resp.Success {
		t.Fatal("step succeeded without a token")
	}
	if !strings.Contains(resp.Error, "GITHUB_TOKEN") {
		t.Errorf("error does not say how to set the token: %q", resp.Error)
	}
	if len(f.paths) != 0 {
		t.Errorf("GitHub was called without a token: %v", f.paths)
	}

	v, err := s.Validate(context.Background(), map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Valid {
		t.Error("Validate accepted a config without any token")
	}
}

func TestMissingOwnerOrRepoFails(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	_, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	rc := releaseCtx()
	rc.RepositoryOwner = ""

	resp, err := s.Execute(context.Background(), plugin.ExecuteRequest{Hook: plugin.HookPostPublish, Context: rc})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Success || !strings.Contains(resp.Error, "owner") {
		t.Fatalf("want a failure naming the owner, got %+v", resp)
	}
}

func TestDryRunCallsNothing(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, map[string]any{"draft": true}, true)
	if !resp.Success {
		t.Fatalf("dry run failed: %s", resp.Error)
	}
	if len(f.paths) != 0 {
		t.Errorf("dry run called GitHub: %v", f.paths)
	}
	if !strings.Contains(resp.Message, "acme/widget") || !strings.Contains(resp.Message, "v1.2.3") {
		t.Errorf("dry-run message = %q", resp.Message)
	}
	assertNoToken(t, resp)
}

func TestCreateFailureFailsTheStepWithoutTheToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.createStatus = http.StatusUnauthorized
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, nil, false)
	if resp.Success {
		t.Fatal("step succeeded although GitHub refused the release")
	}
	if !strings.Contains(resp.Error, "401") || !strings.Contains(resp.Error, "Bad credentials") {
		t.Errorf("error does not carry GitHub's answer: %q", resp.Error)
	}
	assertNoToken(t, resp)
}

func TestNetworkErrorDoesNotLeakTheToken(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	_, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	s.apiBase = "http://127.0.0.1:1/api/" // nothing listens on port 1

	resp := execute(t, s, nil, false)
	if resp.Success {
		t.Fatal("step succeeded without reaching GitHub")
	}
	assertNoToken(t, resp)
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUploadsEveryAssetTheGlobsMatch(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	dir := t.TempDir()
	writeFile(t, dir, "dist/a_linux.tar.gz", "AAA")
	writeFile(t, dir, "dist/b_darwin.tar.gz", "BBBB")
	writeFile(t, dir, "dist/c.zip", "C")
	writeFile(t, dir, "dist/checksums.txt", "sums")
	s := newTestStep(srv, dir)

	resp := execute(t, s, map[string]any{"assets": []any{"dist/*.tar.gz", "dist/*.zip", "dist/checksums.txt"}}, false)
	if !resp.Success {
		t.Fatalf("step failed: %s", resp.Error)
	}
	want := map[string]string{"a_linux.tar.gz": "AAA", "b_darwin.tar.gz": "BBBB", "c.zip": "C", "checksums.txt": "sums"}
	if len(f.uploads) != len(want) {
		t.Fatalf("uploaded %v, want %v", keys(f.uploads), keys(want))
	}
	for name, content := range want {
		if string(f.uploads[name]) != content {
			t.Errorf("%s uploaded as %q, want %q", name, f.uploads[name], content)
		}
	}
	if len(resp.Artifacts) != len(want) {
		t.Errorf("artifacts = %d, want %d", len(resp.Artifacts), len(want))
	}
	for _, p := range f.paths {
		if strings.Contains(p, "should-not-be-used") {
			t.Errorf("used the upload_url from the response: %s", p)
		}
	}
	for _, h := range f.authHeaders {
		if h != "Bearer "+testToken {
			t.Errorf("request without the token: %q", h)
		}
	}
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestFailedUploadFailsTheStep(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.uploadStatus["b.tar.gz"] = http.StatusUnprocessableEntity
	dir := t.TempDir()
	writeFile(t, dir, "dist/a.tar.gz", "A")
	writeFile(t, dir, "dist/b.tar.gz", "B")
	s := newTestStep(srv, dir)

	resp := execute(t, s, map[string]any{"assets": []any{"dist/*.tar.gz"}}, false)
	if resp.Success {
		t.Fatal("step succeeded although an upload failed")
	}
	if !strings.Contains(resp.Error, "b.tar.gz") || !strings.Contains(resp.Error, "422") {
		t.Errorf("error does not name the failed asset and status: %q", resp.Error)
	}
	if !strings.Contains(resp.Error, "https://github.com/acme/widget/releases/tag/v1.2.3") {
		t.Errorf("error does not say the release exists: %q", resp.Error)
	}
	if string(f.uploads["a.tar.gz"]) != "A" {
		t.Errorf("the other asset was not uploaded")
	}
	assertNoToken(t, resp)
}

func TestAssetPatternThatMatchesNothingFailsTheStep(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, map[string]any{"assets": []any{"dist/*.tar.gz"}}, false)
	if resp.Success {
		t.Fatal("step succeeded although no asset matched")
	}
	if !strings.Contains(resp.Error, "dist/*.tar.gz") {
		t.Errorf("error does not name the pattern: %q", resp.Error)
	}
	if len(f.createBodies) != 0 {
		t.Errorf("release created before the assets were known to exist")
	}
}

func TestAssetsOutsideTheWorkingDirectoryAreRefused(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	outside := t.TempDir()
	writeFile(t, outside, "secret.txt", "do not upload")
	dir := t.TempDir()
	writeFile(t, dir, "dist/ok.txt", "ok")
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "dist", "link.txt")); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}

	for name, pattern := range map[string]string{
		"dot-dot":  "../" + filepath.Base(outside) + "/secret.txt",
		"absolute": filepath.Join(outside, "secret.txt"),
		"symlink":  "dist/link.txt",
	} {
		t.Run(name, func(t *testing.T) {
			f, srv := newFakeGitHub(t)
			s := newTestStep(srv, dir)
			resp := execute(t, s, map[string]any{"assets": []any{"dist/ok.txt", pattern}}, false)
			if resp.Success {
				t.Fatal("step succeeded with an asset outside the working directory")
			}
			for n, data := range f.uploads {
				if strings.Contains(string(data), "do not upload") {
					t.Fatalf("uploaded the outside file as %s", n)
				}
			}
			if len(f.createBodies) != 0 {
				t.Errorf("release created although an asset was refused")
			}
		})
	}
}

func TestOtherHooksSucceedWithoutCallingGitHub(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	for _, h := range []plugin.Hook{plugin.HookOnSuccess, plugin.HookOnError} {
		resp, err := s.Execute(context.Background(), plugin.ExecuteRequest{Hook: h, Context: releaseCtx()})
		if err != nil || resp == nil || !resp.Success {
			t.Fatalf("%s: %v %+v", h, err, resp)
		}
	}
	if len(f.paths) != 0 {
		t.Errorf("GitHub called for on-success/on-error: %v", f.paths)
	}
}

// ciRelease is a release CI made for the tag before relicta's step ran.
func ciRelease(draft bool, assets ...string) map[string]any {
	as := make([]any, 0, len(assets))
	for _, a := range assets {
		as = append(as, map[string]any{"name": a})
	}
	return map[string]any{
		"id": 7, "tag_name": "v1.2.3", "draft": draft,
		"html_url": "https://github.com/acme/widget/releases/tag/v1.2.3",
		"body":     "notes written by CI", "assets": as,
	}
}

// Order 1: CI already published the release. The step leaves it alone.
func TestExistingRelease_LeftUnchanged(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.existing = []map[string]any{ciRelease(false)}
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, map[string]any{"draft": false, "generate_release_notes": true}, false)
	if !resp.Success {
		t.Fatalf("step failed on an existing release: %s", resp.Error)
	}
	if len(f.createBodies) != 0 || f.patches != 0 {
		t.Fatalf("existing release was recreated or changed: creates=%d patches=%d", len(f.createBodies), f.patches)
	}
	if !strings.Contains(resp.Message, "already exists") || !strings.Contains(resp.Message, "unchanged") {
		t.Errorf("message does not say the release was left as it was: %q", resp.Message)
	}
	if resp.Outputs["existing"] != true || resp.Outputs["release_id"] != int64(7) {
		t.Errorf("outputs = %v", resp.Outputs)
	}
	assertNoToken(t, resp)
}

// A draft made by CI counts as the release for the tag, so no second one appears.
func TestExistingDraftRelease_IsFoundToo(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.existing = []map[string]any{{"id": 3, "tag_name": "v0.9.0", "draft": false}, ciRelease(true)}
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, nil, false)
	if !resp.Success || len(f.createBodies) != 0 {
		t.Fatalf("draft release not found: success=%v creates=%d", resp.Success, len(f.createBodies))
	}
	if !strings.Contains(resp.Message, "draft") {
		t.Errorf("message does not say the existing release is a draft: %q", resp.Message)
	}
}

// Assets are added to an existing release only when configured, and a
// file CI already uploaded under the same name is not replaced.
func TestExistingRelease_UploadsOnlyConfiguredMissingAssets(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.existing = []map[string]any{ciRelease(false, "a.tar.gz")}
	dir := t.TempDir()
	writeFile(t, dir, "dist/a.tar.gz", "mine")
	writeFile(t, dir, "dist/b.tar.gz", "B")
	s := newTestStep(srv, dir)

	resp := execute(t, s, map[string]any{"assets": []any{"dist/*.tar.gz"}}, false)
	if !resp.Success {
		t.Fatalf("step failed: %s", resp.Error)
	}
	if _, replaced := f.uploads["a.tar.gz"]; replaced {
		t.Error("replaced an asset CI had uploaded")
	}
	if string(f.uploads["b.tar.gz"]) != "B" {
		t.Errorf("missing asset not uploaded: %v", keys(f.uploads))
	}
	if !strings.Contains(resp.Message, "a.tar.gz") {
		t.Errorf("message does not name the asset it left alone: %q", resp.Message)
	}
}

// Order 2: relicta's step creates the release first, then a second run
// (CI, or a retry of publish) finds it and changes nothing.
func TestRelictaFirstThenSecondRunChangesNothing(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())

	first := execute(t, s, nil, false)
	if !first.Success || len(f.createBodies) != 1 || first.Outputs["existing"] == true {
		t.Fatalf("first run did not create the release: %+v", first)
	}
	second := execute(t, s, nil, false)
	if !second.Success {
		t.Fatalf("second run failed: %s", second.Error)
	}
	if len(f.createBodies) != 1 || f.patches != 0 {
		t.Fatalf("second run created or changed a release: creates=%d patches=%d", len(f.createBodies), f.patches)
	}
	if second.Outputs["existing"] != true {
		t.Errorf("second run did not report the existing release: %v", second.Outputs)
	}
}

// Both at once: the create loses with already_exists; the step treats the
// winner as the existing release instead of failing.
func TestCreateRaceAlreadyExistsIsNotAFailure(t *testing.T) {
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.raceOnCreate = true
	f.raceRelease = ciRelease(false)
	s := newTestStep(srv, t.TempDir())

	resp := execute(t, s, nil, false)
	if !resp.Success {
		t.Fatalf("lost race failed the step: %s", resp.Error)
	}
	if resp.Outputs["existing"] != true || f.patches != 0 {
		t.Errorf("race winner not treated as existing: %v patches=%d", resp.Outputs, f.patches)
	}
	assertNoToken(t, resp)
}

func TestDefaultTimeoutIsMinutes(t *testing.T) {
	if DefaultTimeout < 5*time.Minute {
		t.Fatalf("DefaultTimeout = %v; uploads need minutes", DefaultTimeout)
	}
	if got := New().DefaultRunTimeout(); got != DefaultTimeout {
		t.Fatalf("DefaultRunTimeout() = %v, want %v", got, DefaultTimeout)
	}
}

// On a person's computer the step creates nothing by default: CI publishes
// the release there. The publish succeeds and the message says why.
func TestWorkstationDefault_CreatesNothingAndSaysWhy(t *testing.T) {
	onWorkstation(t)
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_TOKEN", "")
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	s.inCI = detectCI

	resp := execute(t, s, map[string]any{"draft": false, "assets": []any{"dist/*.tar.gz"}}, false)
	if !resp.Success {
		t.Fatalf("publish failed on a workstation: %s", resp.Error)
	}
	if len(f.paths) != 0 {
		t.Fatalf("called GitHub on a workstation: %v", f.paths)
	}
	for _, want := range []string{"CI publishes the release", "local: true", "--github-release"} {
		if !strings.Contains(resp.Message, want) {
			t.Errorf("message %q does not contain %q", resp.Message, want)
		}
	}
	if resp.Outputs["skipped"] != true {
		t.Errorf("outputs = %v, want skipped", resp.Outputs)
	}

	v, err := s.Validate(context.Background(), map[string]any{"draft": false})
	if err != nil || !v.Valid {
		t.Fatalf("a workstation without a token must load the step: %+v %v", v, err)
	}
}

func TestWorkstationDryRunSaysItWouldSkip(t *testing.T) {
	onWorkstation(t)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	s.inCI = detectCI

	resp := execute(t, s, nil, true)
	if !resp.Success || len(f.paths) != 0 || !strings.Contains(resp.Message, "local: true") {
		t.Fatalf("dry run on a workstation: %+v calls=%v", resp, f.paths)
	}
}

func TestWorkstationWithLocalTrue_Creates(t *testing.T) {
	onWorkstation(t)
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	s.inCI = detectCI

	resp := execute(t, s, map[string]any{"local": true}, false)
	if !resp.Success || len(f.createBodies) != 1 {
		t.Fatalf("local: true did not create the release: %+v creates=%d", resp, len(f.createBodies))
	}
	if _, sent := f.createBodies[0]["local"]; sent {
		t.Error("the local switch was sent to GitHub")
	}
}

func TestWorkstationWithFlag_Creates(t *testing.T) {
	onWorkstation(t)
	t.Setenv(EnvLocal, "true") // what --github-release sets
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	s := newTestStep(srv, t.TempDir())
	s.inCI = detectCI

	resp := execute(t, s, nil, false)
	if !resp.Success || len(f.createBodies) != 1 {
		t.Fatalf("the flag did not create the release: %+v creates=%d", resp, len(f.createBodies))
	}
}

func TestCI_Creates(t *testing.T) {
	for _, env := range []string{"CI", "GITHUB_ACTIONS"} {
		t.Run(env, func(t *testing.T) {
			onWorkstation(t)
			t.Setenv(env, "true")
			t.Setenv("GITHUB_TOKEN", testToken)
			f, srv := newFakeGitHub(t)
			s := newTestStep(srv, t.TempDir())
			s.inCI = detectCI

			resp := execute(t, s, nil, false)
			if !resp.Success || len(f.createBodies) != 1 {
				t.Fatalf("%s=true did not create the release: %+v", env, resp)
			}
		})
	}
}

func TestCI_ExistingReleaseLeftUnchanged(t *testing.T) {
	onWorkstation(t)
	t.Setenv("GITHUB_ACTIONS", "true")
	t.Setenv("GITHUB_TOKEN", testToken)
	f, srv := newFakeGitHub(t)
	f.existing = []map[string]any{ciRelease(false)}
	s := newTestStep(srv, t.TempDir())
	s.inCI = detectCI

	resp := execute(t, s, nil, false)
	if !resp.Success || len(f.createBodies) != 0 || f.patches != 0 || resp.Outputs["existing"] != true {
		t.Fatalf("existing release in CI: %+v creates=%d patches=%d", resp, len(f.createBodies), f.patches)
	}
}
