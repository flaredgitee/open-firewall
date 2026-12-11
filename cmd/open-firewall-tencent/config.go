package main

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

// AppConfig is the TOML config schema: instanceId, ruleName, ipCommand,
// region — field names are stable so config files survive tool upgrades.
type AppConfig struct {
	InstanceID string `toml:"instanceId"`
	RuleName   string `toml:"ruleName"`
	IPCommand  string `toml:"ipCommand"`
	Region     string `toml:"region"`
}

// loadConfig reads the TOML config, applies the region default, and validates
// required fields. It returns ok=false (after printing the reason) when the
// file is missing or invalid.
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
	if cfg.Region == "" {
		cfg.Region = "ap-beijing"
	}
	if cfg.InstanceID == "" || cfg.RuleName == "" || cfg.IPCommand == "" {
		fmt.Println("Failed to parse config: instanceId, ruleName and ipCommand are required")
		return cfg, false
	}
	return cfg, true
}
