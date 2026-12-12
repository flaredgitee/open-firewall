package main

import (
	"fmt"
	"strings"

	"github.com/alibabacloud-go/darabonba-openapi/v2/client"
	ecs "github.com/alibabacloud-go/ecs-20140526/v4/client"
	"github.com/alibabacloud-go/tea/tea"
	"github.com/aliyun/credentials-go/credentials"
)

// newClient builds the ECS client. Credentials go through the credentials-go
// DEFAULT chain (NewCredential(nil)): environment variables
// ALIBABA_CLOUD_ACCESS_KEY_ID / ALIBABA_CLOUD_ACCESS_KEY_SECRET first, then
// the credential file, then other chain steps. How the secrets are provisioned
// is deployment's business — this tool only consumes the chain.
func newClient(region string) (*ecs.Client, error) {
	cred, err := credentials.NewCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("credential: %w", err)
	}
	conf := &client.Config{
		Credential: cred,
		RegionId:   tea.String(region),
		Endpoint:   tea.String("ecs." + region + ".aliyuncs.com"),
	}
	return ecs.NewClient(conf)
}

// stripHostPrefix turns a host-length CIDR into a bare IP so the planner's
// exact-match works ("1.2.3.4/32" -> "1.2.3.4", ".../128" likewise). Any other
// prefix length is kept verbatim (a covering range must NOT compare equal to
// a bare IP).
func stripHostPrefix(cidr string) string {
	if strings.HasSuffix(cidr, "/32") || strings.HasSuffix(cidr, "/128") {
		i := strings.LastIndex(cidr, "/")
		return cidr[:i]
	}
	return cidr
}

// fetchIngressRules returns the security group's INGRESS rules, following
// NextToken pagination. Only ingress rules are managed: the tool's purpose is
// allowing the machine's current IP inbound. Host-length prefixes are stripped
// so the planner compares bare IPs.
func fetchIngressRules(c *ecs.Client, region, sgID string) ([]rule, error) {
	var rules []rule
	nextToken := ""
	for {
		req := &ecs.DescribeSecurityGroupAttributeRequest{
			RegionId:        tea.String(region),
			SecurityGroupId: tea.String(sgID),
			Direction:       tea.String("ingress"),
			MaxResults:      tea.Int32(1000),
		}
		if nextToken != "" {
			req.NextToken = tea.String(nextToken)
		}

		resp, err := c.DescribeSecurityGroupAttribute(req)
		if err != nil {
			return nil, err
		}
		if resp.Body == nil || resp.Body.Permissions == nil {
			return rules, nil
		}
		for _, p := range resp.Body.Permissions.Permission {
			if tea.StringValue(p.Direction) != "ingress" {
				continue
			}
			rules = append(rules, rule{
				Protocol:    tea.StringValue(p.IpProtocol),
				Port:        tea.StringValue(p.PortRange),
				Action:      tea.StringValue(p.Policy),
				Priority:    tea.StringValue(p.Priority),
				Description: tea.StringValue(p.Description),
				IPv4Cidr:    stripHostPrefix(tea.StringValue(p.SourceCidrIp)),
				IPv6Cidr:    stripHostPrefix(tea.StringValue(p.Ipv6SourceCidrIp)),
				RuleID:      tea.StringValue(p.SecurityGroupRuleId),
			})
		}
		if resp.Body.NextToken == nil || tea.StringValue(resp.Body.NextToken) == "" {
			return rules, nil
		}
		nextToken = tea.StringValue(resp.Body.NextToken)
	}
}

// marked returns the current rules this tool owns (description == ruleName).
func marked(rules []rule, appName string) []rule {
	var out []rule
	for _, r := range rules {
		if r.Description == appName {
			out = append(out, r)
		}
	}
	return out
}

// updateRules applies the desired state to ECS. There is NO atomic
// full-ruleset replace (unlike Lighthouse ModifyFirewallRules), so the change
// is a diff: authorize the new marker rule FIRST, then revoke the stale marker
// rules by their sgr- ids — authorize-before-revoke keeps the machine
// reachable throughout. Crash between the two calls leaves both rules present;
// the residue clears at the next real IP change (revoke of ALL stale marker
// rules), and until then the old IP merely stays allowed.
//
// Fast path: when exactly ONE marker rule exists and its family matches the
// new IP, ModifySecurityGroupRule swaps the CIDR in a single server-side
// atomic call. A family change goes through the authorize+revoke path because
// in-place family switching is not exercised here.
func updateRules(c *ecs.Client, region, sgID string, current, desired []rule, ip, appName string) error {
	isV6 := strings.Contains(ip, ":")
	markedOld := marked(current, appName)

	// Fast path: single marker rule, same family, different CIDR.
	if len(markedOld) == 1 {
		old := markedOld[0]
		oldCIDR := old.IPv4Cidr
		if isV6 {
			oldCIDR = old.IPv6Cidr
		}
		if oldCIDR != "" && old.RuleID != "" {
			req := &ecs.ModifySecurityGroupRuleRequest{
				RegionId:            tea.String(region),
				SecurityGroupId:     tea.String(sgID),
				SecurityGroupRuleId: tea.String(old.RuleID),
				IpProtocol:          tea.String("ALL"),
				PortRange:           tea.String("-1/-1"),
				Policy:              tea.String("accept"),
				Priority:            tea.String("1"),
				Description:         tea.String(appName),
			}
			if isV6 {
				req.Ipv6SourceCidrIp = tea.String(ip + "/128")
			} else {
				req.SourceCidrIp = tea.String(ip + "/32")
			}
			_, err := c.ModifySecurityGroupRule(req)
			return err
		}
	}

	// General path: authorize new, then revoke stale marker rules by id.
	var newRule ecs.AuthorizeSecurityGroupRequestPermissions
	newRule.IpProtocol = tea.String("ALL")
	newRule.PortRange = tea.String("-1/-1")
	newRule.Policy = tea.String("accept")
	newRule.Priority = tea.String("1")
	newRule.Description = tea.String(appName)
	if isV6 {
		newRule.Ipv6SourceCidrIp = tea.String(ip + "/128")
	} else {
		newRule.SourceCidrIp = tea.String(ip + "/32")
	}

	authReq := &ecs.AuthorizeSecurityGroupRequest{
		RegionId:        tea.String(region),
		SecurityGroupId: tea.String(sgID),
		Permissions:     []*ecs.AuthorizeSecurityGroupRequestPermissions{&newRule},
	}
	if _, err := c.AuthorizeSecurityGroup(authReq); err != nil {
		return fmt.Errorf("authorize new rule: %w", err)
	}

	var ids []*string
	for _, r := range markedOld {
		if r.RuleID != "" {
			ids = append(ids, tea.String(r.RuleID))
		}
	}
	if len(ids) > 0 {
		revokeReq := &ecs.RevokeSecurityGroupRequest{
			RegionId:            tea.String(region),
			SecurityGroupId:     tea.String(sgID),
			SecurityGroupRuleId: ids,
		}
		if _, err := c.RevokeSecurityGroup(revokeReq); err != nil {
			return fmt.Errorf("revoke stale rules: %w", err)
		}
	}
	return nil
}
