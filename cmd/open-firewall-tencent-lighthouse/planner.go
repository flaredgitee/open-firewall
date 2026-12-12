package main

import "strings"

// rule is the vendor-neutral firewall rule model used for planning.
type rule struct {
	Protocol    string
	Port        string
	Action      string
	Description string
	IPv4Cidr    string // "" when absent
	IPv6Cidr    string // "" when absent
}

// calculateDesiredRules compares the current rules against the detected IP and
// returns the complete desired ruleset, or nil when no update is needed.
//
// Decision logic:
//   - the IP family is detected by the presence of ":";
//   - if ANY existing rule of the matching family has an exactly equal CIDR
//     field, the current IP is already allowed — no update;
//   - otherwise every rule whose description == ruleName is dropped and one
//     new marker rule (ALL / ALL / ACCEPT on the current IP) is appended.
//
// Lighthouse encodings: port "ALL", action "ACCEPT", CIDR written bare.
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
		Port:        "ALL",
		Action:      "ACCEPT",
		Description: appName,
	}
	if isV6 {
		marked.IPv6Cidr = ip
	} else {
		marked.IPv4Cidr = ip
	}

	return append(kept, marked)
}
