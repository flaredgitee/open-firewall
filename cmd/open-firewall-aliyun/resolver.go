package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// resolveIP executes the configured shell command (no shell — the command is
// whitespace-split into argv, same contract as the Tencent tool) and returns
// its trimmed stdout. The output is NOT validated as an IP address; only exit
// status and non-emptiness are checked. Merges stderr into stdout.
func resolveIP(command string) (string, error) {
	parts := strings.Fields(command)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty ipCommand")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, parts[0], parts[1:]...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", fmt.Errorf("Command timed out")
	}
	if err != nil {
		return "", fmt.Errorf("Command failed: %v: %s", err, strings.TrimSpace(string(out)))
	}
	ip := strings.TrimSpace(string(out))
	if ip == "" {
		return "", fmt.Errorf("Command returned empty output")
	}
	return ip, nil
}
