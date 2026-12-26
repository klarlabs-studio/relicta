// Package githubrelease is relicta's built-in GitHub release step.
//
// It replaces the external github plugin (relicta-tech/plugin-github v2.0.3)
// and reads the same `plugins: - name: github` configuration: owner, repo,
// token, draft, prerelease, generate_release_notes, discussion_category and
// assets. It runs in-process, so nothing is downloaded and no plugin binary is
// started.
//
// Two things differ from the plugin on purpose:
//   - Every asset must exist below the working directory, and a pattern that
//     matches nothing, a path that leads outside, or a failed upload fails the
//     step. The plugin skipped such assets silently.
//   - All assets are resolved before the release is created, so a missing
//     asset does not leave a release behind.
//
// The token is sent only in the Authorization header to the GitHub API and
// upload hosts. It is never part of a message, an error or an output.
package githubrelease

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/relicta-tech/relicta/v4/pkg/plugin"
)

// Name is the plugin name the built-in step answers to.
const Name = "github"

const (
	defaultAPIBase    = "https://api.github.com/"
	defaultUploadBase = "https://uploads.github.com/"
	// maxErrorBody caps how much of an error answer is read into a message.
	maxErrorBody = 4 << 10
)

// Step is the built-in GitHub release step. It implements plugin.Plugin.
type Step struct {
	apiBase    string
	uploadBase string
	httpClient *http.Client
	workDir    string // "" means the process working directory
}

// New returns the step configured for github.com.
func New() *Step {
	return &Step{
		apiBase:    defaultAPIBase,
		uploadBase: defaultUploadBase,
		httpClient: &http.Client{Timeout: 10 * time.Minute},
	}
}

// config is the github plugin's configuration.
type config struct {
	Owner                string
	Repo                 string
	token                string // never printed
	Draft                bool
	Prerelease           bool
	GenerateReleaseNotes bool
	Assets               []string
	DiscussionCategory   string
}

// GetInfo describes the step like the plugin did.
func (s *Step) GetInfo() plugin.Info {
	return plugin.Info{
		Name:        Name,
		Version:     "builtin",
		Description: "Create GitHub releases and upload assets (built into relicta)",
		Author:      "Relicta",
		Hooks:       []plugin.Hook{plugin.HookPostPublish, plugin.HookOnSuccess, plugin.HookOnError},
	}
}

// Validate requires a token from the config, GITHUB_TOKEN or GH_TOKEN.
func (s *Step) Validate(_ context.Context, raw map[string]any) (*plugin.ValidateResponse, error) {
	if parseConfig(raw).token == "" {
		return &plugin.ValidateResponse{
			Valid:  false,
			Errors: []plugin.ValidationError{{Field: "token", Message: errNoToken}},
		}, nil
	}
	return &plugin.ValidateResponse{Valid: true}, nil
}

const errNoToken = "GitHub token is required (set GITHUB_TOKEN or GH_TOKEN, or configure token)"

// Execute creates the release on post-publish; other hooks only acknowledge.
func (s *Step) Execute(ctx context.Context, req plugin.ExecuteRequest) (*plugin.ExecuteResponse, error) {
	switch req.Hook {
	case plugin.HookPostPublish:
		return s.createRelease(ctx, parseConfig(req.Config), req.Context, req.DryRun), nil
	case plugin.HookOnSuccess:
		return &plugin.ExecuteResponse{Success: true, Message: "Release successful"}, nil
	case plugin.HookOnError:
		return &plugin.ExecuteResponse{Success: true, Message: "Release failed notification acknowledged"}, nil
	default:
		return &plugin.ExecuteResponse{Success: true, Message: fmt.Sprintf("Hook %s not handled", req.Hook)}, nil
	}
}

func failure(format string, args ...any) *plugin.ExecuteResponse {
	return &plugin.ExecuteResponse{Success: false, Error: fmt.Sprintf(format, args...)}
}

func (s *Step) createRelease(ctx context.Context, cfg config, rc plugin.ReleaseContext, dryRun bool) *plugin.ExecuteResponse {
	owner, repo := cfg.Owner, cfg.Repo
	if owner == "" {
		owner = rc.RepositoryOwner
	}
	if repo == "" {
		repo = rc.RepositoryName
	}
	if owner == "" || repo == "" {
		return failure("repository owner and name are required: set owner and repo in the github plugin config, or use a GitHub remote")
	}

	assets, err := s.resolveAssets(cfg.Assets)
	if err != nil {
		return failure("%v", err)
	}

	if dryRun {
		return &plugin.ExecuteResponse{
			Success: true,
			Message: fmt.Sprintf("Would create GitHub release for %s/%s: %s (%d assets)", owner, repo, rc.TagName, len(assets)),
			Outputs: map[string]any{
				"tag_name":   rc.TagName,
				"owner":      owner,
				"repo":       repo,
				"draft":      cfg.Draft,
				"prerelease": cfg.Prerelease,
			},
		}
	}

	if cfg.token == "" {
		return failure("%s", errNoToken)
	}

	body := rc.ReleaseNotes
	if body == "" {
		body = rc.Changelog
	}
	payload := map[string]any{
		"tag_name":               rc.TagName,
		"name":                   "Release " + rc.Version,
		"body":                   body,
		"draft":                  cfg.Draft,
		"prerelease":             cfg.Prerelease,
		"generate_release_notes": cfg.GenerateReleaseNotes,
	}
	if cfg.DiscussionCategory != "" {
		payload["discussion_category_name"] = cfg.DiscussionCategory
	}

	created, err := s.postRelease(ctx, cfg.token, owner, repo, payload)
	if err != nil {
		return failure("create GitHub release %s for %s/%s: %v", rc.TagName, owner, repo, err)
	}

	artifacts := make([]plugin.Artifact, 0, len(assets))
	for _, a := range assets {
		art, err := s.upload(ctx, cfg.token, owner, repo, created.ID, a)
		if err != nil {
			return &plugin.ExecuteResponse{
				Success:   false,
				Error:     fmt.Sprintf("GitHub release %s was created, but uploading %s failed: %v", created.HTMLURL, a.rel, err),
				Outputs:   map[string]any{"release_id": created.ID, "release_url": created.HTMLURL, "tag_name": rc.TagName},
				Artifacts: artifacts,
			}
		}
		artifacts = append(artifacts, art)
	}

	return &plugin.ExecuteResponse{
		Success:   true,
		Message:   fmt.Sprintf("Created GitHub release: %s", created.HTMLURL),
		Outputs:   map[string]any{"release_id": created.ID, "release_url": created.HTMLURL, "tag_name": rc.TagName},
		Artifacts: artifacts,
	}
}

// asset is a file to upload, found below the working directory.
type asset struct {
	rel  string // slash path below the working directory
	name string
	size int64
}

// resolveAssets expands the patterns below the working directory. Every
// pattern must match at least one regular file, and nothing may lead outside
// the working directory: not `..`, not an absolute path, not a symlink.
func (s *Step) resolveAssets(patterns []string) ([]asset, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	dir := s.workDir
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("find the working directory for assets: %w", err)
		}
		dir = wd
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open the working directory for assets: %w", err)
	}
	defer func() { _ = root.Close() }()

	var out []asset
	seen := map[string]bool{}
	for _, p := range patterns {
		clean := filepath.ToSlash(filepath.Clean(p))
		if filepath.IsAbs(p) || !fs.ValidPath(clean) {
			return nil, fmt.Errorf("asset %q is outside the working directory; assets must be below it", p)
		}
		matches, err := fs.Glob(root.FS(), clean)
		if err != nil {
			return nil, fmt.Errorf("asset pattern %q: %w", p, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("asset pattern %q matches no file", p)
		}
		for _, m := range matches {
			if seen[m] {
				continue
			}
			info, err := root.Stat(m)
			if err != nil {
				return nil, fmt.Errorf("asset %q: %w", m, err)
			}
			if !info.Mode().IsRegular() {
				return nil, fmt.Errorf("asset %q is not a regular file", m)
			}
			// root.Stat follows a symlink that stays inside; refuse links
			// anyway, as the plugin did, so what is uploaded is what is named.
			linfo, err := root.Lstat(m)
			if err != nil {
				return nil, fmt.Errorf("asset %q: %w", m, err)
			}
			if linfo.Mode()&fs.ModeSymlink != 0 {
				return nil, fmt.Errorf("asset %q is a symlink; name the file itself", m)
			}
			seen[m] = true
			out = append(out, asset{rel: m, name: path.Base(m), size: info.Size()})
		}
	}
	return out, nil
}

type createdRelease struct {
	ID      int64  `json:"id"`
	HTMLURL string `json:"html_url"`
}

func (s *Step) postRelease(ctx context.Context, token, owner, repo string, payload map[string]any) (*createdRelease, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	u := s.apiBase + "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/releases"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	var out createdRelease
	if err := s.do(req, token, http.StatusCreated, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *Step) upload(ctx context.Context, token, owner, repo string, releaseID int64, a asset) (plugin.Artifact, error) {
	dir := s.workDir
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return plugin.Artifact{}, err
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(a.rel)
	if err != nil {
		return plugin.Artifact{}, err
	}
	defer f.Close()

	// The upload goes to the configured upload host, never to the
	// upload_url in GitHub's answer, so the token only reaches known hosts.
	u := s.uploadBase + "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) +
		"/releases/" + strconv.FormatInt(releaseID, 10) + "/assets?name=" + url.QueryEscape(a.name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, f)
	if err != nil {
		return plugin.Artifact{}, err
	}
	req.ContentLength = a.size
	req.Header.Set("Content-Type", "application/octet-stream")
	var out struct {
		BrowserDownloadURL string `json:"browser_download_url"`
	}
	if err := s.do(req, token, http.StatusCreated, &out); err != nil {
		return plugin.Artifact{}, err
	}
	return plugin.Artifact{Name: a.name, Path: out.BrowserDownloadURL, Type: "url", Size: a.size}, nil
}

// do sends req with the token and decodes a JSON answer with the wanted
// status. Errors carry GitHub's status and message, never the token.
func (s *Step) do(req *http.Request, token string, want int, out any) error {
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return scrub(err, token)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
		var e struct {
			Message string `json:"message"`
		}
		msg := strings.TrimSpace(string(b))
		if json.Unmarshal(b, &e) == nil && e.Message != "" {
			msg = e.Message
		}
		return scrub(fmt.Errorf("GitHub answered %s: %s", resp.Status, msg), token)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out); err != nil {
		return fmt.Errorf("read GitHub's answer: %w", err)
	}
	return nil
}

// scrub removes the token from an error text, in case anything ever echoes it.
func scrub(err error, token string) error {
	if token == "" || !strings.Contains(err.Error(), token) {
		return err
	}
	return fmt.Errorf("%s", strings.ReplaceAll(err.Error(), token, "[token]"))
}

// parseConfig reads the plugin configuration. Token order: config, then
// GITHUB_TOKEN, then GH_TOKEN (the plugin's order). `${VAR}` in config values
// is already expanded by the config loader.
func parseConfig(raw map[string]any) config {
	cfg := config{
		Owner:                str(raw, "owner"),
		Repo:                 str(raw, "repo"),
		token:                str(raw, "token"),
		Draft:                boolean(raw, "draft"),
		Prerelease:           boolean(raw, "prerelease"),
		GenerateReleaseNotes: boolean(raw, "generate_release_notes"),
		Assets:               strSlice(raw, "assets"),
		DiscussionCategory:   str(raw, "discussion_category"),
	}
	if cfg.token == "" {
		cfg.token = os.Getenv("GITHUB_TOKEN")
	}
	if cfg.token == "" {
		cfg.token = os.Getenv("GH_TOKEN")
	}
	return cfg
}

func str(raw map[string]any, key string) string {
	if s, ok := raw[key].(string); ok {
		return s
	}
	return ""
}

func boolean(raw map[string]any, key string) bool {
	switch v := raw[key].(type) {
	case bool:
		return v
	case string:
		b, _ := strconv.ParseBool(v)
		return b
	}
	return false
}

func strSlice(raw map[string]any, key string) []string {
	switch v := raw[key].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
