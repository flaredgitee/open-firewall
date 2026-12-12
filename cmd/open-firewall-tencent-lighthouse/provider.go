package main

import (
	"fmt"

	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common"
	"github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/common/profile"
	lighthouse "github.com/tencentcloud/tencentcloud-sdk-go/tencentcloud/lighthouse/v20200324"
)

// newClient builds the Lighthouse client via the SDK's profile credential
// provider: env TENCENTCLOUD_CREDENTIALS_FILE, else ~/.tencentcloud/credentials
// (INI [default] with secret_id/secret_key). The Go SDK has NO
// /etc/tencentcloud/credentials step and NO in-tool fallback is wanted
// (principal ruling): deployment points the env var at the
// sops-rendered file.
func newClient(region string) (*lighthouse.Client, error) {
	cred, err := common.DefaultProfileProvider().GetCredential()
	if err != nil {
		return nil, fmt.Errorf("credential: %w", err)
	}
	return lighthouse.NewClient(cred, region, profile.NewClientProfile())
}

// fetchRules returns ALL firewall rules of the instance, paginating with
// Limit=100 (the API default of 20 would silently truncate — a truncated
// fetch must never shrink the ruleset on ModifyFirewallRules, which replaces
// the WHOLE set).
func fetchRules(client *lighthouse.Client, instanceID string) ([]rule, error) {
	var rules []rule
	offset := int64(0)
	for {
		req := lighthouse.NewDescribeFirewallRulesRequest()
		req.InstanceId = common.StringPtr(instanceID)
		req.Offset = common.Int64Ptr(offset)
		req.Limit = common.Int64Ptr(100)

		resp, err := client.DescribeFirewallRules(req)
		if err != nil {
			return nil, err
		}
		batch := resp.Response.FirewallRuleSet
		for _, info := range batch {
			rules = append(rules, rule{
				Protocol:    deref(info.Protocol),
				Port:        deref(info.Port),
				Action:      deref(info.Action),
				Description: deref(info.FirewallRuleDescription),
				IPv4Cidr:    deref(info.CidrBlock),
				IPv6Cidr:    deref(info.Ipv6CidrBlock),
			})
		}
		if len(batch) < 100 {
			return rules, nil
		}
		offset += int64(len(batch))
	}
}

// updateRules submits the complete desired ruleset. ModifyFirewallRules is an
// atomic full-ruleset replace — no partial state is possible server-side.
func updateRules(client *lighthouse.Client, instanceID string, rules []rule) error {
	sdkRules := make([]*lighthouse.FirewallRule, 0, len(rules))
	for _, r := range rules {
		sdkRules = append(sdkRules, &lighthouse.FirewallRule{
			Protocol:                common.StringPtr(r.Protocol),
			Port:                    common.StringPtr(r.Port),
			Action:                  common.StringPtr(r.Action),
			FirewallRuleDescription: common.StringPtr(r.Description),
			CidrBlock:               optionalPtr(r.IPv4Cidr),
			Ipv6CidrBlock:           optionalPtr(r.IPv6Cidr),
		})
	}

	req := lighthouse.NewModifyFirewallRulesRequest()
	req.InstanceId = common.StringPtr(instanceID)
	req.FirewallRules = sdkRules

	_, err := client.ModifyFirewallRules(req)
	return err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func optionalPtr(s string) *string {
	if s == "" {
		return nil
	}
	return common.StringPtr(s)
}
