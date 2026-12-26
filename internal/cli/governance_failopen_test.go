package cli

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/relicta-tech/relicta/v4/internal/application/governance"
	"github.com/relicta-tech/relicta/v4/internal/config"
	domainrelease "github.com/relicta-tech/relicta/v4/internal/domain/release"
)

// A release gate that is configured and silently absent: governance is switched on, but the
// service did not start, or its evaluation failed in strict mode, and publish went ahead.

type govInitFailedApp struct {
	govTestApp
	initErr error
}

func (a govInitFailedApp) GovernanceInitError() error { return a.initErr }

func withGovernanceConfig(t *testing.T, enabled, strict bool) {
	t.Helper()
	orig := cfg
	t.Cleanup(func() { cfg = orig })
	cfg = config.DefaultConfig()
	cfg.Governance.Enabled = enabled
	cfg.Governance.StrictMode = strict
}

func TestPublishGovernanceGate_StopsWhenGovernanceDidNotStart(t *testing.T) {
	withGovernanceConfig(t, true, false)
	rel := newTestReleaseWithCommits(t, "failopen-1")
	app := govInitFailedApp{
		govTestApp: govTestApp{gitRepo: stubGitRepo{}, releaseRepo: testReleaseRepo{latest: rel}},
		initErr:    errors.New("policy directory unreadable"),
	}
	if _, err := publishGovernanceGate(context.Background(), app, "run"); err == nil {
		t.Fatal("governance is enabled but did not start, and publish went ahead")
	}
}

func TestPublishGovernanceGate_StopsWhenStrictEvaluationFails(t *testing.T) {
	withGovernanceConfig(t, true, true)
	rel := newTestReleaseWithCommits(t, "failopen-2")
	// hasGov with no service: evaluateGovernanceForPublish fails.
	app := govTestApp{gitRepo: stubGitRepo{}, releaseRepo: testReleaseRepo{latest: rel}, hasGov: true}
	if _, err := publishGovernanceGate(context.Background(), app, "run"); err == nil {
		t.Fatal("strict governance could not evaluate the release, and publish went ahead")
	}
}

func TestPublishGovernanceGate_NothingWhenGovernanceIsOff(t *testing.T) {
	withGovernanceConfig(t, false, true)
	rel := newTestReleaseWithCommits(t, "failopen-3")
	app := govInitFailedApp{
		govTestApp: govTestApp{gitRepo: stubGitRepo{}, releaseRepo: testReleaseRepo{latest: rel}},
		initErr:    errors.New("irrelevant"),
	}
	if _, err := publishGovernanceGate(context.Background(), app, "run"); err != nil {
		t.Fatalf("governance is switched off; publish must not depend on it: %v", err)
	}
}

func TestPublishGovernanceGate_StopsWhenAPolicyDidNotLoad(t *testing.T) {
	withGovernanceConfig(t, true, false)
	root := t.TempDir()
	dir := filepath.Join(root, ".relicta", "policies")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.policy"), []byte(`rule "x" { when {`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc, err := governance.NewServiceFromConfig(context.Background(), &config.GovernanceConfig{Enabled: true}, root, slog.Default(), nil)
	if err != nil {
		t.Fatal(err)
	}
	rel := newTestReleaseWithCommits(t, "failopen-4")
	app := govTestApp{gitRepo: stubGitRepo{}, releaseRepo: testReleaseRepo{latest: rel}, govSvc: svc, hasGov: true}
	_, err = publishGovernanceGate(context.Background(), app, "run")
	if err == nil || !strings.Contains(err.Error(), "broken.policy") {
		t.Fatalf("a policy that did not load must stop the publish by name, got %v", err)
	}
}

// Case 4: the release cannot be loaded for evaluation. Strict mode stops the publish; advisory
// mode goes on with a warning.
func TestPublishGovernanceGate_ReleaseThatCannotBeLoaded(t *testing.T) {
	for _, strict := range []bool{true, false} {
		withGovernanceConfig(t, true, strict)
		app := govTestApp{
			gitRepo:     stubGitRepo{},
			releaseRepo: testReleaseRepo{err: errors.New("run store unreadable")},
			govSvc:      newGovernanceService(t),
			hasGov:      true,
		}
		_, err := publishGovernanceGate(context.Background(), app, "run")
		if strict && err == nil {
			t.Error("strict: a release that could not be loaded for evaluation was published")
		}
		if !strict && err != nil {
			t.Errorf("advisory: want a warning, not a stop: %v", err)
		}
	}
}

// Approve is the other half of the same promise: with governance switched on and not started,
// approving would put a release in the approved state no policy looked at.
func TestRunApprove_StopsWhenGovernanceDidNotStart(t *testing.T) {
	origOutput, origYes, origDry, origCI := outputJSON, approveYes, dryRun, ciMode
	t.Cleanup(func() { outputJSON, approveYes, dryRun, ciMode = origOutput, origYes, origDry, origCI })
	withGovernanceConfig(t, true, false)
	outputJSON, approveYes, dryRun, ciMode = false, true, true, false

	rel := newNotesReadyRelease(t, "approve-gate")
	app := testCLIApp{
		gitRepo:         stubGitRepo{},
		releaseRepo:     testReleaseRepo{latest: rel},
		releaseServices: &domainrelease.Services{Repository: &portsReleaseRepoStub{run: rel}},
	}
	withStubContainerApp(t, app)
	cmd := &cobra.Command{}
	cmd.SetContext(context.Background())

	err := runApprove(cmd, nil)
	if err == nil || !strings.Contains(err.Error(), "governance") {
		t.Fatalf("governance is enabled but did not start; approve must stop, got %v", err)
	}
}
