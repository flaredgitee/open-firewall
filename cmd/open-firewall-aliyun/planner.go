package main

import "strings"

// rule is the vendor-neutral firewall rule model used for planning. ECS adds
// two fields the Lighthouse model lacks: the server-assigned rule id (sgr-…,
// used for precise revoke and the modify fast path) and priority.
type rule struct {
	Protocol    string
	Port        string
	Action      string
	Priority    string
	Description string
	IPv4Cidr    string // "" when absent (host-length prefix stripped)
	IPv6Cidr    string // "" when absent (host-length prefix stripped)
	RuleID      string // sgr-… server rule id, "" for planned rules
}

// calculateDesiredRules compares the current ingress rules against the
// detected IP and returns the complete desired ruleset, or nil when no update
// is needed.
//
// Decision logic — same spec as the Tencent tool (kept in parity by the
// documented behavioral contract, not by shared code):
//   - the IP family is detected by the presence of ":";
//   - if ANY existing rule of the matching family has an exactly equal CIDR
//     field, the current IP is already allowed — no update;
//   - otherwise every rule whose description == ruleName is dropped and one
//     new marker rule (ALL / -1/-1 / accept / priority 1 on the current IP)
//     is appended.
//
// ECS encodings differ from Lighthouse: port "-1/-1" (not "ALL"), action
// "accept", IPv4 CIDR written with an explicit /32, IPv6 with /128.
func calculateDesiredRules(current []rule, ip, appName string) []rule {
	isV6 := strings.Contains(ip, ":")

	for _, r := range current {
		ruleIP := r.IPv4Cidr
		if isV6 {
			ruleIP = r.IPv6Cidr
		}
		if ruleIP == ip {
			return nil
		}
	}

	kept := make([]rule, 0, len(current))
	for _, r := range current {
		if r.Description != appName {
			kept = append(kept, r)
		}
	}

	marked := rule{
		Protocol:    "ALL",
		Port:        "-1/-1",
		Action:      "accept",
		Priority:    "1",
		Description: appName,
	}
	if isV6 {
		marked.IPv6Cidr = ip
	} else {
		marked.IPv4Cidr = ip
	}

	return append(kept, marked)
}
