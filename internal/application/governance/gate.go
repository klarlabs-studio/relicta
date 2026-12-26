package governance

import (
	"errors"
	"strings"
)

// Gate is a governance gate as a release action sees it: whether the project switched it on, the
// service if it started, and why it did not.
//
// A release tool whose configured gate is silently absent ships what no policy looked at: the
// service did not start, or a policy file or folder did not load. Every surface that approves or
// publishes (CLI and MCP) asks the gate first. With governance off, nothing is asked.
type Gate struct {
	Enabled bool
	Service *Service
	InitErr error
}

// Gaps names why the gate is not all there; empty when it is, or when governance is off.
func (g Gate) Gaps() []string {
	if !g.Enabled {
		return nil
	}
	if g.Service == nil {
		if g.InitErr != nil {
			return []string{"governance is enabled but it did not start: " + g.InitErr.Error()}
		}
		return []string{"governance is enabled but it did not start"}
	}
	return g.Service.PolicyProblems()
}

// Require refuses the action (e.g. "approve", "publish") while the gate has gaps.
func (g Gate) Require(action string) error {
	gaps := g.Gaps()
	if len(gaps) == 0 {
		return nil
	}
	return errors.New("governance gate incomplete, not going to " + action + ": " +
		strings.Join(gaps, "; ") + " (fix it, or set governance.enabled: false to release without governance)")
}
