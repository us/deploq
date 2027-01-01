package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func runInit() error {
	const filename = "deploq.yaml"

	if _, err := os.Stat(filename); err == nil {
		return fmt.Errorf("%s already exists — refusing to overwrite", filename)
	}

	// Detect existing compose files
	composeFile := "docker-compose.yml"
	for _, candidate := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if _, err := os.Stat(candidate); err == nil {
			composeFile = candidate
			break
		}
	}

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}
	projectName := toProjectName(filepath.Base(cwd))
	secretVar := "DEPLOQ_SECRET_" + toEnvName(projectName)

	content := fmt.Sprintf(`# deploq configuration
# Documentation: https://github.com/us/deploq

listen: ":9090"

projects:
  %s:
    path: "%s"
    branch: main
    secret: "${%s}"
    compose_file: "%s"
    # deploy_timeout: 15m  # optional, default: 15m
`, projectName, cwd, secretVar, composeFile)

	if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write %s: %w", filename, err)
	}

	fmt.Printf("created %s\n", filename)
	fmt.Println("next, set the webhook secret and check the config:")
	fmt.Printf("  export %s=\"$(openssl rand -hex 20)\"\n", secretVar)
	fmt.Printf("  echo \"$%s\"   # the secret to enter in the webhook settings\n", secretVar)
	fmt.Println("  deploq validate")
	return nil
}

var notInProjectName = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

// toProjectName turns a folder name into one that the config accepts.
func toProjectName(folder string) string {
	if name := strings.Trim(notInProjectName.ReplaceAllString(folder, "-"), "-"); name != "" {
		return name
	}
	return "app"
}

func toEnvName(s string) string {
	result := make([]byte, 0, len(s))
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z':
			result = append(result, c-32) // uppercase
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			result = append(result, c)
		default:
			result = append(result, '_')
		}
	}
	return string(result)
}
