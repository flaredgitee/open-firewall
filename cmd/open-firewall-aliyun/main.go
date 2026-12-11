package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	configPath := flag.String("c", "", "TOML config file path (required)")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: %s -c <config.toml>

TOML config fields:
  securityGroupId = target ECS security group id
  ruleName        = description marker identifying the rule this tool owns
  ipCommand       = command printing the current public IP to stdout
  region          = cloud region id (e.g. cn-hangzhou), required
`, os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()
	if *configPath == "" {
		flag.Usage()
		os.Exit(1)
	}

	cfg, ok := loadConfig(*configPath)
	if !ok {
		os.Exit(1)
	}

	client, err := newClient(cfg.Region)
	if err != nil {
		fmt.Println("Failed to build ECS client:", err)
		os.Exit(1)
	}

	fmt.Println("Starting OpenFirewall for", cfg.Region, cfg.SecurityGroupID+"...")

	fmt.Println("Try to get IP with:", cfg.IPCommand)
	ip, err := resolveIP(cfg.IPCommand)
	if err != nil {
		fmt.Println("Failed to get IP:", err)
		os.Exit(1)
	}
	fmt.Println("Got current IP successfully:", ip)

	current, err := fetchIngressRules(client, cfg.Region, cfg.SecurityGroupID)
	if err != nil {
		fmt.Println("Failed to fetch rules:", err)
		os.Exit(1)
	}

	desired := calculateDesiredRules(current, ip, cfg.RuleName)
	if desired == nil {
		fmt.Println("No firewall update needed.")
		return
	}

	fmt.Println("Record new IP", ip, "to server firewall")
	if err := updateRules(client, cfg.Region, cfg.SecurityGroupID, current, desired, ip, cfg.RuleName); err != nil {
		fmt.Println("Failed to update rules:", err)
		os.Exit(1)
	}
	fmt.Println("Record success")
}
