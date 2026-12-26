package cli

import (
	"fmt"

	"github.com/relicta-tech/relicta/v4/internal/application/governance"
)

// governanceInitReporter is implemented by the container: why governance did not start.
type governanceInitReporter interface {
	GovernanceInitError() error
}

// governanceGaps lists why a governance gate that is switched on is not all there: the service
// did not start, or a policy file or folder did not load. Empty when governance is off, so
// nothing changes for a project that does not use it. See governance.Gate.
func governanceGaps(app cliApp) []string {
	if app == nil {
		return nil
	}
	return governanceGate(app).Gaps()
}

// governanceSource is what a gate is read from: the CLI's app or the container itself.
type governanceSource interface {
	HasGovernance() bool
	GovernanceService() *governance.Service
}

// governanceGate is the app's gate, shared with the MCP surface.
func governanceGate(app governanceSource) governance.Gate {
	gate := governance.Gate{Enabled: cfg != nil && cfg.Governance.Enabled}
	if app.HasGovernance() {
		gate.Service = app.GovernanceService()
	}
	if r, ok := app.(governanceInitReporter); ok {
		gate.InitErr = r.GovernanceInitError()
	}
	return gate
}

// requireGovernanceGate stops a release while a governance gate that is switched on is missing
// or incomplete. Publishing past it would ship a release no configured policy looked at.
func requireGovernanceGate(app cliApp) error {
	if app == nil {
		return nil
	}
	return governanceGate(app).Require("publish")
}

// warnGovernanceGaps reports the same gaps for commands that only look ahead (plan, lists).
func warnGovernanceGaps(app cliApp) {
	for _, gap := range governanceGaps(app) {
		printWarning(fmt.Sprintf("Governance: %s; publish will refuse until this is fixed", gap))
	}
}
