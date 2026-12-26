package api

import (
	"aegis/core/policy"
	"errors"
)

// This bounded pilot uses fixed candidates and never accepts browser history.
// The signed feed and the active Core policy decide which candidates are blocked.
var browserPilotDomains = [...]string{
	"pornhub.com", "www.pornhub.com", "xvideos.com", "www.xvideos.com",
	"xnxx.com", "www.xnxx.com", "xhamster.com", "www.xhamster.com",
}

type browserSnapshot struct {
	DatasetVersion uint64   `json:"dataset_version"`
	PolicyVersion  uint64   `json:"policy_version"`
	Scope          string   `json:"scope"`
	Domains        []string `json:"domains"`
}

func (h *Handler) browserBlockSnapshot() (browserSnapshot, error) {
	if h.host.Intelligence == nil {
		return browserSnapshot{}, errors.New("no verified dataset loaded")
	}
	current := h.host.Intelligence.Status()
	if !current.Available || !current.SignatureVerified || current.DatasetVersion == 0 {
		return browserSnapshot{}, errors.New("no verified dataset loaded")
	}
	s := browserSnapshot{
		DatasetVersion: current.DatasetVersion,
		PolicyVersion:  h.host.Configuration().PolicyVersion,
		Scope:          "PILOT_EXACT_HOSTS",
		Domains:        make([]string, 0, len(browserPilotDomains)),
	}
	for _, name := range browserPilotDomains {
		d, err := h.host.Engine.Evaluate(name)
		if err != nil || d.DatasetVersion != s.DatasetVersion || d.PolicyVersion != s.PolicyVersion {
			return browserSnapshot{}, errors.New("policy changed during sync; retry")
		}
		if d.Action == policy.Block {
			s.Domains = append(s.Domains, name)
		}
	}
	return s, nil
}
