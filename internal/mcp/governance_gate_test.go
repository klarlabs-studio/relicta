package mcp

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/relicta-tech/relicta/v4/internal/application/governance"
	domainrelease "github.com/relicta-tech/relicta/v4/internal/domain/release"
)

// Agents approve and publish through MCP. With governance switched on and not started, both must
// stop with the same refusal as the CLI, before the use case runs.
func TestAdapter_ApproveAndPublishStopWhenTheGateIsMissing(t *testing.T) {
	services, err := domainrelease.NewServices(domainrelease.Config{})
	if err != nil {
		t.Fatal(err)
	}
	gate := governance.Gate{Enabled: true, InitErr: errors.New("policy directory unreadable")}
	adapter := NewAdapter(WithReleaseServices(services), WithGovernanceGate(gate), WithRepoRoot(t.TempDir()))

	_, err = adapter.Approve(context.Background(), ApproveInput{ReleaseID: "r1"})
	if err == nil || !strings.Contains(err.Error(), "governance") {
		t.Errorf("approve: want the governance refusal, got %v", err)
	}
	_, err = adapter.Publish(context.Background(), PublishInput{ReleaseID: "r1"})
	if err == nil || !strings.Contains(err.Error(), "governance") {
		t.Errorf("publish: want the governance refusal, got %v", err)
	}
}

func TestAdapter_NoGateWhenGovernanceIsOff(t *testing.T) {
	services, err := domainrelease.NewServices(domainrelease.Config{})
	if err != nil {
		t.Fatal(err)
	}
	adapter := NewAdapter(WithReleaseServices(services), WithGovernanceGate(governance.Gate{}), WithRepoRoot(t.TempDir()))
	_, err = adapter.Approve(context.Background(), ApproveInput{ReleaseID: "r1"})
	if err != nil && strings.Contains(err.Error(), "governance gate") {
		t.Errorf("governance is off; the gate must not refuse: %v", err)
	}
}
