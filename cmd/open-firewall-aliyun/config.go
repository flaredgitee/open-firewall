package main

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// AppConfig for the Alibaba Cloud ECS variant. Unlike the Tencent tool the
// target is a SECURITY GROUP id (sg-...), not an instance id: the ECS
// security-group APIs are keyed by security group, and instances can belong
// to several groups — the config pins exactly which one this tool manages.
type AppConfig struct {
	SecurityGroupID string `toml:"securityGroupId"`
	RuleName        string `toml:"ruleName"`
	IPCommand       string `toml:"ipCommand"`
	Region          string `toml:"region"`
}

// loadConfig reads the TOML config and validates required fields. Region has
// NO default here (unlike the Tencent tool) — an ECS region is always explicit.
func loadConfig(path string) (AppConfig, bool) {
	var cfg AppConfig
	if _, err := os.Stat(path); err != nil {
		fmt.Println("Config file not found:", path)
		return cfg, false
	}
	if _, err := toml.DecodeFile(path, &cfg); err != nil {
		fmt.Println("Failed to parse config:", err)
		return cfg, false
	}
	if cfg.SecurityGroupID == "" || cfg.RuleName == "" || cfg.IPCommand == "" || cfg.Region == "" {
		fmt.Println("Failed to parse config: securityGroupId, ruleName, ipCommand and region are required")
		return cfg, false
	}
	return cfg, true
}
