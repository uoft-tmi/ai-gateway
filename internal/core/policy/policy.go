// Package policy decides what to do with a request, given what was detected.
package policy

import "github.com/uoft-tmi/ai-gateway/internal/core/detect"

// Action is the decision for a request.
type Action string

// The actions a policy can choose.
const (
	Allow      Action = "allow"
	Redact     Action = "redact"
	Block      Action = "block"
	RouteLocal Action = "route_local"
)

// Policy chooses an action for a set of findings.
type Policy interface {
	Decide(findings []detect.Finding) (Action, error)
}

// Default blocks any request with findings. Replace it with rules loaded from
// policies/policy.yaml.
type Default struct{}

// Decide implements Policy.
func (Default) Decide(findings []detect.Finding) (Action, error) {
	if len(findings) > 0 {
		return Block, nil
	}
	return Allow, nil
}
