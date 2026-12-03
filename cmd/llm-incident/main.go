package main

import (
	"os"

	"github.com/Trysac/sk031-llm-incident-runbook"
)

func main() {
	code := llmincidentrunbook.RunCLI(os.Args[1:], os.ReadFile, os.Stdout, os.Stderr)
	os.Exit(code)
}
