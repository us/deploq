package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/us/deploq/internal/config"
)

func TestInitWritesAConfigThatValidates(t *testing.T) {
	for folder, secret := range map[string]string{
		"my-app":      "DEPLOQ_SECRET_MY_APP",
		"my.site.com": "DEPLOQ_SECRET_MY_SITE_COM",
		"my app":      "DEPLOQ_SECRET_MY_APP",
		"äöü":         "DEPLOQ_SECRET_APP",
	} {
		t.Run(folder, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), folder)
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			if err := runInit(); err != nil {
				t.Fatal(err)
			}
			t.Setenv(secret, "0123456789abcdef")
			cfg, err := config.Load("deploq.yaml")
			if err != nil {
				t.Fatal(err)
			}
			if err := cfg.Validate(); err != nil {
				t.Error(err)
			}
		})
	}
}
