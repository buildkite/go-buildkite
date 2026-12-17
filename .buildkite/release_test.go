package release_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type apiRequest struct {
	Method string
	Path   string
	Auth   string
	Body   map[string]any
}

type fixtureConfig struct {
	env           map[string]string
	headChangelog string
	baseChangelog string
	pulls         []map[string]any
	pr            map[string]any
	eventPages    [][]map[string]any
	releaseStatus int
	postRefStatus int
}

const defaultBaseChangelog = `## [v5.40.0](https://github.com/buildkite/go-buildkite/compare/v5.39.0...v5.40.0) (2026-12-16)

* Expose the queue key in Queue Insights responses [#474](https://github.com/buildkite/go-buildkite/pull/474)
`

const defaultHeadChangelog = `## [v5.41.0](https://github.com/buildkite/go-buildkite/compare/v5.40.0...v5.41.0) (2026-12-17)

Keep ` + "`$(echo notes)`" + ` literal.

* Add automated release workflow [#476](https://github.com/buildkite/go-buildkite/pull/476)

` + defaultBaseChangelog

func defaultPR() map[string]any {
	return map[string]any{
		"number":           476,
		"title":            "release: v5.41.0",
		"merged_at":        "2026-12-17T00:00:00Z",
		"merge_commit_sha": "abc123",
		"base": map[string]any{
			"ref":  "main",
			"repo": map[string]any{"full_name": "buildkite/go-buildkite"},
		},
		"labels": []map[string]string{{"name": "release"}},
	}
}

func defaultEvents() [][]map[string]any {
	return [][]map[string]any{
		{
			{"event": "labeled", "label": map[string]string{"name": "release"}},
			{"event": "merged", "commit_id": "abc123"},
		},
	}
}

// External writes are replaced with local shims while the real curl and jq
// binaries run against a local HTTP server so request headers, payloads,
// status-code handling, and jq filters are exercised end to end.
func runFixture(t *testing.T, cfg fixtureConfig, args ...string) (string, []apiRequest, string, error) {
	t.Helper()
	realCurl, err := exec.LookPath("curl")
	if err != nil {
		t.Fatalf("curl is required for release tests: %v", err)
	}
	if _, err := exec.LookPath("jq"); err != nil {
		t.Fatalf("jq is required for release tests: %v", err)
	}

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".buildkite", "steps"), 0o750); err != nil {
		t.Fatal(err)
	}
	scriptData, err := os.ReadFile("release-pr.sh")
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G306,G703 -- test fixture copies executable release script into t.TempDir.
	if err := os.WriteFile(filepath.Join(dir, ".buildkite", "release-pr.sh"), scriptData, 0o700); err != nil {
		t.Fatal(err)
	}

	const lintStub = `#!/usr/bin/env bash
set -euo pipefail
echo "lint" >> "$ACTION_LOG"
[[ "${FAIL_LINT:-0}" == 0 ]] || exit 1
`
	// #nosec G306 -- test fixture writes executable stub into t.TempDir.
	if err := os.WriteFile(filepath.Join(dir, ".buildkite", "steps", "lint.sh"), []byte(lintStub), 0o700); err != nil {
		t.Fatal(err)
	}

	headChangelog := cfg.headChangelog
	if headChangelog == "" {
		headChangelog = defaultHeadChangelog
	}
	baseChangelog := cfg.baseChangelog
	if baseChangelog == "" {
		baseChangelog = defaultBaseChangelog
	}
	if err := os.WriteFile(filepath.Join(dir, "head_changelog.md"), []byte(headChangelog), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "base_changelog.md"), []byte(baseChangelog), 0o600); err != nil {
		t.Fatal(err)
	}

	pr := cfg.pr
	if pr == nil {
		pr = defaultPR()
	}
	pulls := cfg.pulls
	if pulls == nil {
		pulls = []map[string]any{pr}
	}
	eventPages := cfg.eventPages
	if eventPages == nil {
		eventPages = defaultEvents()
	}
	releaseStatus := cfg.releaseStatus
	if releaseStatus == 0 {
		releaseStatus = http.StatusNotFound
	}

	var requests []apiRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var bodyMap map[string]any
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &bodyMap)
			}
		}
		requests = append(requests, apiRequest{
			Method: r.Method,
			Path:   r.URL.Path,
			Auth:   r.Header.Get("Authorization"),
			Body:   bodyMap,
		})
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/pulls/"):
			_ = json.NewEncoder(w).Encode(pr)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/commits/") && strings.HasSuffix(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode(pulls)
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/issues/") && strings.HasSuffix(r.URL.Path, "/events"):
			page := 1
			if rawPage := r.URL.Query().Get("page"); rawPage != "" {
				if parsed, err := strconv.Atoi(rawPage); err == nil && parsed > 0 {
					page = parsed
				}
			}
			if page <= len(eventPages) {
				_ = json.NewEncoder(w).Encode(eventPages[page-1])
			} else {
				_ = json.NewEncoder(w).Encode([]any{})
			}
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/releases/tags/"):
			w.WriteHeader(releaseStatus)
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/refs"):
			if cfg.postRefStatus != 0 {
				w.WriteHeader(cfg.postRefStatus)
				_, _ = w.Write([]byte(`{"message":"Resource not accessible by personal access token"}`))
				return
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"ref":"refs/tags/v5.41.0"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/releases"):
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"html_url":"https://github.com/buildkite/go-buildkite/releases/tag/v5.41.0"}`))
		default:
			t.Errorf("unexpected HTTP request: %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)

	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}

	const shim = `#!/usr/bin/env bash
set -euo pipefail
case "$(basename "$0")" in
  git)
    case "$1" in
      rev-parse) echo "${HEAD_COMMIT:-abc123}" ;;
      fetch) exit 0 ;;
      merge-base) echo "base" ;;
      show)
        case "$2" in
          HEAD:CHANGELOG.md) cat "$FIXTURE_DIR/head_changelog.md" ;;
          *:CHANGELOG.md) cat "$FIXTURE_DIR/base_changelog.md" ;;
          *) exit 99 ;;
        esac ;;
      ls-remote)
        echo "git $*" >> "$ACTION_LOG"
        [[ "${REMOTE_ERROR:-0}" == 0 ]] || exit 128
        if [[ "$*" == *"refs/tags/v5.*"* ]]; then
          printf '%s\n' "${REMOTE_V5_TAGS:-old000 refs/tags/v5.40.0}"
        else
          if [[ -n "${REMOTE_TAG_REFS:-}" ]]; then
            printf '%s\n' "$REMOTE_TAG_REFS"
          fi
        fi ;;
      *) exit 99 ;;
    esac ;;
  curl)
    rewritten=()
    for arg in "$@"; do
      rewritten+=("${arg/https:\/\/api.github.com/$API_URL}")
    done
    exec "$REAL_CURL" "${rewritten[@]}" ;;
  go)
    echo "go $*" >> "$ACTION_LOG"
    [[ "${FAIL_TEST:-0}" == 0 ]] || exit 1 ;;
  buildkite-agent)
    if [[ "$1 $2 $3" == "secret get GO_BUILDKITE_RELEASE_TOKEN" ]]; then
      echo "secret get GO_BUILDKITE_RELEASE_TOKEN" >> "$ACTION_LOG"
      printf '%s' "${RELEASE_TOKEN:-write-token}"
    else
      exit 99
    fi ;;
esac
`
	for _, name := range []string{"git", "curl", "go", "buildkite-agent"} {
		// #nosec G306 -- test fixture writes executable shims into t.TempDir.
		if err := os.WriteFile(filepath.Join(bin, name), []byte(shim), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	actionLogPath := filepath.Join(dir, "actions.log")
	cmdArgs := append([]string{filepath.Join(".buildkite", "release-pr.sh")}, args...)
	// #nosec G204 -- test invokes local release-pr.sh with fixed subcommands.
	cmd := exec.Command("bash", cmdArgs...)
	cmd.Dir = dir
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "BUILDKITE_") &&
			!strings.HasPrefix(entry, "GH_") &&
			!strings.HasPrefix(entry, "GITHUB_") &&
			!strings.HasPrefix(entry, "MISE_GITHUB_TOKEN=") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	defaults := map[string]string{
		"PATH":                    bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"REAL_CURL":               realCurl,
		"API_URL":                 server.URL,
		"FIXTURE_DIR":             dir,
		"ACTION_LOG":              actionLogPath,
		"MISE_GITHUB_TOKEN":       "read-token",
		"BUILDKITE_PIPELINE_SLUG": "go-buildkite-release",
		"BUILDKITE_BRANCH":        "main",
		"BUILDKITE_COMMIT":        "abc123",
		"BUILDKITE_PULL_REQUEST":  "false",
		"BUILDKITE_SOURCE":        "webhook",
		"BUILDKITE_GITHUB_EVENT":  "push",
	}
	for k, v := range cfg.env {
		defaults[k] = v
	}
	for k, v := range defaults {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	out, runErr := cmd.CombinedOutput()
	actionsBytes, _ := os.ReadFile(actionLogPath)
	return string(out), requests, string(actionsBytes), runErr
}

func TestCheckPR(t *testing.T) {
	realChangelog, err := os.ReadFile("../CHANGELOG.md")
	if err != nil {
		t.Fatalf("read repo CHANGELOG.md: %v", err)
	}
	largeBase := defaultBaseChangelog + "\n" + string(realChangelog)
	largeHead := defaultHeadChangelog + "\n" + string(realChangelog)

	tests := []struct {
		name      string
		cfg       fixtureConfig
		wantError bool
	}{
		{
			name: "non-PR build skips checks without API calls",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_PULL_REQUEST": "false"}},
		},
		{
			name: "valid release PR passes including large changelog without SIGPIPE",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				headChangelog: largeHead,
				baseChangelog: largeBase,
			},
		},
		{
			name: "ordinary PR without changelog bump passes",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "477"},
				headChangelog: defaultBaseChangelog,
				baseChangelog: defaultBaseChangelog,
				pr: map[string]any{
					"title":  "Fix retry backoff",
					"base":   map[string]any{"ref": "main", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []any{},
				},
			},
		},
		{
			name: "ordinary PR fixing date or compare link on current top heading passes",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "479"},
				headChangelog: strings.Replace(defaultBaseChangelog, "2026-12-16", "2026-12-15", 1),
				baseChangelog: defaultBaseChangelog,
				pr: map[string]any{
					"title":  "Fix date in v5.40.0 changelog heading",
					"base":   map[string]any{"ref": "main", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []any{},
				},
			},
		},
		{
			name: "stacked non-release PR targeting feature branch passes",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "478"},
				headChangelog: defaultHeadChangelog,
				baseChangelog: defaultBaseChangelog,
				pr: map[string]any{
					"title":  "Follow-up tweak",
					"base":   map[string]any{"ref": "feat/release_prep", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []any{},
				},
			},
		},
		{
			name: "release PR targeting non-main branch fails",
			cfg: fixtureConfig{
				env: map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				pr: map[string]any{
					"title":  "release: v5.41.0",
					"base":   map[string]any{"ref": "v4", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []map[string]string{{"name": "release"}},
				},
			},
			wantError: true,
		},
		{
			name: "changelog bump without release label fails",
			cfg: fixtureConfig{
				env: map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				pr: map[string]any{
					"title":  "release: v5.41.0",
					"base":   map[string]any{"ref": "main", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []any{},
				},
			},
			wantError: true,
		},
		{
			name: "changelog bump with wrong title fails",
			cfg: fixtureConfig{
				env: map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				pr: map[string]any{
					"title":  "Changelog for v5.41.0",
					"base":   map[string]any{"ref": "main", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []map[string]string{{"name": "release"}},
				},
			},
			wantError: true,
		},
		{
			name: "case-mismatched release title fails",
			cfg: fixtureConfig{
				env: map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				pr: map[string]any{
					"title":  "Release: v5.41.0",
					"base":   map[string]any{"ref": "main", "repo": map[string]any{"full_name": "buildkite/go-buildkite"}},
					"labels": []map[string]string{{"name": "release"}},
				},
			},
			wantError: true,
		},
		{
			name: "release label without changelog bump fails",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				headChangelog: defaultBaseChangelog,
				baseChangelog: defaultBaseChangelog,
			},
			wantError: true,
		},
		{
			name: "malformed top heading without brackets fails",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				headChangelog: "## v5.41.0 (2026-12-17)\n\n* Notes\n\n" + defaultBaseChangelog,
			},
			wantError: true,
		},
		{
			name: "prerelease version fails",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				headChangelog: "## [v5.41.0-rc1] (2026-12-17)\n\n* Notes\n\n" + defaultBaseChangelog,
			},
			wantError: true,
		},
		{
			name: "empty release notes body fails",
			cfg: fixtureConfig{
				env:           map[string]string{"BUILDKITE_PULL_REQUEST": "476"},
				headChangelog: "## [v5.41.0] (2026-12-17)\n\n" + defaultBaseChangelog,
			},
			wantError: true,
		},
		{
			name: "version older than latest remote tag fails",
			cfg: fixtureConfig{
				env: map[string]string{
					"BUILDKITE_PULL_REQUEST": "476",
					"REMOTE_V5_TAGS":         "old000 refs/tags/v5.42.0",
				},
			},
			wantError: true,
		},
		{
			name: "existing remote tag fails",
			cfg: fixtureConfig{
				env: map[string]string{
					"BUILDKITE_PULL_REQUEST": "476",
					"REMOTE_V5_TAGS":         "old000 refs/tags/v5.40.0\nabc123 refs/tags/v5.41.0",
				},
			},
			wantError: true,
		},
		{
			name: "remote ls-remote failure fails closed",
			cfg: fixtureConfig{
				env: map[string]string{
					"BUILDKITE_PULL_REQUEST": "476",
					"REMOTE_ERROR":           "1",
				},
			},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, reqs, _, err := runFixture(t, tt.cfg, "check")
			if (err != nil) != tt.wantError {
				t.Fatalf("err = %v, wantError = %v\n%s", err, tt.wantError, out)
			}
			for _, req := range reqs {
				if req.Method != http.MethodGet {
					t.Fatalf("check performed unexpected write: %s %s", req.Method, req.Path)
				}
			}
		})
	}
}

func TestPublishRelease(t *testing.T) {
	t.Run("authorized release runs CI, checks tags after CI, then tags and publishes", func(t *testing.T) {
		out, reqs, actions, err := runFixture(t, fixtureConfig{}, "publish")
		if err != nil {
			t.Fatalf("publish failed: %v\n%s", err, out)
		}

		lines := strings.Split(strings.TrimSpace(actions), "\n")
		wantOrder := []string{
			"lint",
			"go test -count=1 ./...",
			"go test ./.buildkite",
			"git ls-remote --tags origin refs/tags/v5.41.0 refs/tags/v5.41.0^{}",
			"secret get GO_BUILDKITE_RELEASE_TOKEN",
		}
		if len(lines) != len(wantOrder) {
			t.Fatalf("unexpected actions (%d):\n%s", len(lines), actions)
		}
		for i, want := range wantOrder {
			if lines[i] != want {
				t.Fatalf("action[%d] = %q, want %q\nall:\n%s", i, lines[i], want, actions)
			}
		}

		var createdRef, createdRelease *apiRequest
		for i := range reqs {
			req := &reqs[i]
			switch {
			case req.Method == http.MethodPost && strings.HasSuffix(req.Path, "/git/refs"):
				createdRef = req
			case req.Method == http.MethodPost && strings.HasSuffix(req.Path, "/releases"):
				createdRelease = req
			}
		}
		if createdRef == nil || createdRef.Auth != "Bearer write-token" ||
			createdRef.Body["ref"] != "refs/tags/v5.41.0" || createdRef.Body["sha"] != "abc123" {
			t.Fatalf("unexpected tag ref creation: %+v", createdRef)
		}
		if createdRelease == nil || createdRelease.Auth != "Bearer write-token" ||
			createdRelease.Body["tag_name"] != "v5.41.0" ||
			createdRelease.Body["target_commitish"] != "abc123" ||
			createdRelease.Body["name"] != "v5.41.0" ||
			createdRelease.Body["make_latest"] != "legacy" {
			t.Fatalf("unexpected release creation: %+v", createdRelease)
		}
		body, _ := createdRelease.Body["body"].(string)
		if !strings.Contains(body, "Keep `$(echo notes)` literal.") || strings.Contains(body, "v5.40.0) (2026-12-16)") {
			t.Fatalf("unexpected release body:\n%s", body)
		}
	})

	t.Run("ordinary PR exits zero without running CI or fetching write token", func(t *testing.T) {
		pr := defaultPR()
		pr["title"] = "Fix pagination bug"
		pr["labels"] = []any{}
		out, reqs, actions, err := runFixture(t, fixtureConfig{
			headChangelog: defaultBaseChangelog,
			pr:            pr,
			eventPages:    [][]map[string]any{{{"event": "merged", "commit_id": "abc123"}}},
		}, "publish")
		if err != nil {
			t.Fatalf("unexpected error: %v\n%s", err, out)
		}
		if actions != "" {
			t.Fatalf("ordinary PR ran actions:\n%s", actions)
		}
		for _, req := range reqs {
			if req.Method != http.MethodGet {
				t.Fatalf("ordinary PR made write: %s %s", req.Method, req.Path)
			}
		}
	})

	t.Run("post-merge labeling and rename cannot retroactively authorize an ordinary PR", func(t *testing.T) {
		out, reqs, actions, err := runFixture(t, fixtureConfig{
			eventPages: [][]map[string]any{{
				{"event": "merged", "commit_id": "abc123"},
				{"event": "labeled", "label": map[string]string{"name": "release"}},
				{"event": "renamed", "rename": map[string]string{"from": "Fix bug", "to": "release: v5.41.0"}},
			}},
		}, "publish")
		if err != nil {
			t.Fatalf("unexpected error: %v\n%s", err, out)
		}
		if actions != "" {
			t.Fatalf("post-merge tampering triggered actions:\n%s", actions)
		}
		for _, req := range reqs {
			if req.Method != http.MethodGet {
				t.Fatalf("post-merge tampering made write: %s %s", req.Method, req.Path)
			}
		}
	})

	t.Run("post-merge unlabel and rename still allows retry across paginated events", func(t *testing.T) {
		page1 := make([]map[string]any, 0, 100)
		page1 = append(page1, map[string]any{"event": "labeled", "label": map[string]string{"name": "release"}})
		for len(page1) < 100 {
			page1 = append(page1, map[string]any{"event": "reviewed"})
		}
		page2 := []map[string]any{
			{"event": "merged", "commit_id": "abc123"},
			{"event": "unlabeled", "label": map[string]string{"name": "release"}},
			{"event": "renamed", "rename": map[string]string{"from": "release: v5.41.0", "to": "Renamed after merge"}},
		}
		pr := defaultPR()
		pr["title"] = "Renamed after merge"
		pr["labels"] = []any{}

		out, reqs, _, err := runFixture(t, fixtureConfig{
			env: map[string]string{
				"REMOTE_TAG_REFS": "tagobj refs/tags/v5.41.0\nabc123 refs/tags/v5.41.0^{}",
			},
			pr:            pr,
			eventPages:    [][]map[string]any{page1, page2},
			releaseStatus: http.StatusNotFound,
		}, "publish")
		if err != nil {
			t.Fatalf("retry after post-merge edits failed: %v\n%s", err, out)
		}
		var postedRef, postedRelease bool
		for _, req := range reqs {
			if req.Method == http.MethodPost && strings.HasSuffix(req.Path, "/git/refs") {
				postedRef = true
			}
			if req.Method == http.MethodPost && strings.HasSuffix(req.Path, "/releases") {
				postedRelease = true
			}
		}
		if postedRef || !postedRelease {
			t.Fatalf("retry expected skip tag + create release, got postedRef=%v postedRelease=%v", postedRef, postedRelease)
		}
	})

	t.Run("retry skips release creation when already published (HTTP 200)", func(t *testing.T) {
		out, reqs, _, err := runFixture(t, fixtureConfig{
			env:           map[string]string{"REMOTE_TAG_REFS": "abc123 refs/tags/v5.41.0"},
			releaseStatus: http.StatusOK,
		}, "publish")
		if err != nil {
			t.Fatalf("already-published retry failed: %v\n%s", err, out)
		}
		for _, req := range reqs {
			if req.Method != http.MethodGet {
				t.Fatalf("already-published retry wrote: %s %s", req.Method, req.Path)
			}
		}
	})

	t.Run("retry fails closed on non-404 release lookup error", func(t *testing.T) {
		out, reqs, _, err := runFixture(t, fixtureConfig{
			env:           map[string]string{"REMOTE_TAG_REFS": "abc123 refs/tags/v5.41.0"},
			releaseStatus: http.StatusInternalServerError,
		}, "publish")
		if err == nil {
			t.Fatalf("expected error on HTTP 500 lookup:\n%s", out)
		}
		for _, req := range reqs {
			if req.Method == http.MethodPost {
				t.Fatalf("failed lookup still wrote: %s %s", req.Method, req.Path)
			}
		}
	})

	t.Run("retry of older release succeeds after newer release shipped", func(t *testing.T) {
		pr := defaultPR()
		pr["title"] = "release: v5.40.0"
		out, reqs, _, err := runFixture(t, fixtureConfig{
			env: map[string]string{
				"REMOTE_V5_TAGS": "newer0 refs/tags/v5.41.0",
			},
			headChangelog: defaultBaseChangelog,
			baseChangelog: "## [v5.39.0](https://github.com/buildkite/go-buildkite/compare/v5.38.0...v5.39.0) (2026-12-14)\n\n* Previous\n",
			pr:            pr,
		}, "publish")
		if err != nil {
			t.Fatalf("older release retry failed: %v\n%s", err, out)
		}
		var foundLegacy bool
		for _, req := range reqs {
			if req.Method == http.MethodPost && strings.HasSuffix(req.Path, "/releases") &&
				req.Body["tag_name"] == "v5.40.0" && req.Body["make_latest"] == "legacy" {
				foundLegacy = true
			}
		}
		if !foundLegacy {
			t.Fatalf("expected v5.40.0 release with make_latest=legacy, got %+v", reqs)
		}
	})

	t.Run("GitHub API error body is printed on failed POST", func(t *testing.T) {
		out, _, _, err := runFixture(t, fixtureConfig{
			postRefStatus: http.StatusForbidden,
		}, "publish")
		if err == nil {
			t.Fatalf("expected error on HTTP 403 tag creation:\n%s", out)
		}
		if !strings.Contains(out, "Resource not accessible by personal access token") {
			t.Fatalf("expected GitHub error body in output, got:\n%s", out)
		}
	})

	failureCases := []struct {
		name string
		cfg  fixtureConfig
	}{
		{
			name: "wrong pipeline slug cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_PIPELINE_SLUG": "go-buildkite"}},
		},
		{
			name: "non-main branch cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_BRANCH": "feature"}},
		},
		{
			name: "PR build cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_PULL_REQUEST": "476"}},
		},
		{
			name: "tag build cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_TAG": "v5.41.0"}},
		},
		{
			name: "manual UI build cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_SOURCE": "ui"}},
		},
		{
			name: "non-push webhook event cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"BUILDKITE_GITHUB_EVENT": "pull_request"}},
		},
		{
			name: "mismatched checkout commit cannot publish",
			cfg:  fixtureConfig{env: map[string]string{"HEAD_COMMIT": "other999"}},
		},
		{
			name: "missing merge event fails closed",
			cfg:  fixtureConfig{eventPages: [][]map[string]any{{{"event": "labeled", "label": map[string]string{"name": "release"}}}}},
		},
		{
			name: "release label with wrong title fails visibly",
			cfg: fixtureConfig{
				pr: func() map[string]any {
					p := defaultPR()
					p["title"] = "Changelog for v5.41.0"
					return p
				}(),
			},
		},
		{
			name: "release title without release label at merge fails visibly",
			cfg:  fixtureConfig{eventPages: [][]map[string]any{{{"event": "merged", "commit_id": "abc123"}}}},
		},
		{
			name: "authorized release with unchanged changelog fails visibly",
			cfg:  fixtureConfig{headChangelog: defaultBaseChangelog},
		},
		{
			name: "lint failure stops before tag check or write token",
			cfg:  fixtureConfig{env: map[string]string{"FAIL_LINT": "1"}},
		},
		{
			name: "test failure stops before tag check or write token",
			cfg:  fixtureConfig{env: map[string]string{"FAIL_TEST": "1"}},
		},
		{
			name: "tag pointing to different commit fails before write token",
			cfg:  fixtureConfig{env: map[string]string{"REMOTE_TAG_REFS": "other999 refs/tags/v5.41.0"}},
		},
		{
			name: "annotated tag pointing to different commit fails before write token",
			cfg:  fixtureConfig{env: map[string]string{"REMOTE_TAG_REFS": "tagobj refs/tags/v5.41.0\nother999 refs/tags/v5.41.0^{}"}},
		},
	}

	for _, tt := range failureCases {
		t.Run(tt.name, func(t *testing.T) {
			out, reqs, actions, err := runFixture(t, tt.cfg, "publish")
			if err == nil {
				t.Fatalf("expected failure, got success:\n%s", out)
			}
			if strings.Contains(actions, "GO_BUILDKITE_RELEASE_TOKEN") {
				t.Fatalf("failed publish must not fetch write token:\n%s", actions)
			}
			for _, req := range reqs {
				if req.Method != http.MethodGet {
					t.Fatalf("failed publish made write: %s %s", req.Method, req.Path)
				}
			}
		})
	}
}

func TestPipelineGuards(t *testing.T) {
	mainYAML, err := os.ReadFile("pipeline.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mainYAML), "go test ./.buildkite") ||
		!strings.Contains(string(mainYAML), ".buildkite/release-pr.sh check") {
		t.Fatal("pipeline.yml must run release tests and release-pr.sh check")
	}
	if strings.Contains(string(mainYAML), "GO_BUILDKITE_RELEASE_TOKEN") {
		t.Fatal("public pipeline.yml must never reference GO_BUILDKITE_RELEASE_TOKEN")
	}

	releaseYAML, err := os.ReadFile("pipeline.release.yml")
	if err != nil {
		t.Fatal(err)
	}
	text := string(releaseYAML)
	wantCondition := `if: build.branch == "main" && build.source == "webhook" && build.source_event == "push" && build.pull_request.id == null && build.tag == null`
	for _, want := range []string{
		"- group:",
		wantCondition,
		"command: .buildkite/release-pr.sh publish",
		"concurrency: 1",
		"concurrency_group: go-buildkite/release",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("pipeline.release.yml missing %q", want)
		}
	}
	if strings.Contains(text, "GO_BUILDKITE_RELEASE_TOKEN") {
		t.Fatal("pipeline.release.yml must fetch GO_BUILDKITE_RELEASE_TOKEN only after CI passes, not inject it via secrets")
	}
}
