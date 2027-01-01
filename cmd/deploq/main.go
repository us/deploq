package main

import (
	"fmt"
	"os"
)

// Build-time variables (set via ldflags)
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "serve":
		if err := runServe(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "deploy":
		if err := runDeploy(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "init":
		if err := runInit(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "validate":
		if err := runValidate(); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	case "version":
		fmt.Printf("deploq %s (commit: %s, built: %s)\n", version, commit, date)
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", cmd)
		printUsage()
		os.Exit(1)
	}
}

// warnExtraArgs says which config is used when arguments are left over: in
// "deploy app -config other.yaml" the flag comes too late and has no effect.
func warnExtraArgs(extra []string, configPath string) {
	if len(extra) > 0 {
		fmt.Fprintf(os.Stderr, "warning: ignoring %q, using the config %s (flags go before other arguments)\n", extra, configPath)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `deploq — lightweight git push deploy tool

Usage:
  deploq <command> [options]

Commands:
  serve       Start webhook server
  deploy      Manually deploy a project
  init        Generate deploq.yaml config
  validate    Validate config file
  version     Print version info
  help        Show this help

Use "deploq <command> -h" for command-specific help.
`)
}
