package governance

import (
	"errors"
	"strings"
	"testing"
)

func TestGate(t *testing.T) {
	svcWithProblem := &Service{policyProblems: []string{"policy file broken.policy: parse error"}}
	cases := []struct {
		name string
		gate Gate
		want string // "" = no gap
	}{
		{"off", Gate{Enabled: false, InitErr: errors.New("x")}, ""},
		{"on and started", Gate{Enabled: true, Service: &Service{}}, ""},
		{"on, did not start", Gate{Enabled: true, InitErr: errors.New("disk full")}, "did not start: disk full"},
		{"on, no service, no reason", Gate{Enabled: true}, "did not start"},
		{"on, policy did not load", Gate{Enabled: true, Service: svcWithProblem}, "broken.policy"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.gate.Require("publish")
			if c.want == "" {
				if err != nil || len(c.gate.Gaps()) != 0 {
					t.Fatalf("want no gap, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "not going to publish") {
				t.Fatalf("want a refusal naming %q, got %v", c.want, err)
			}
		})
	}
}
