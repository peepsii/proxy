package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		config  Config
		wantErr bool
	}{
		{name: "default", config: defaultConfig()},
		{name: "empty port", config: Config{Users: defaultConfig().Users}, wantErr: true},
		{name: "non numeric port", config: Config{Port: "abc", Users: defaultConfig().Users}, wantErr: true},
		{name: "port out of range", config: Config{Port: "70000", Users: defaultConfig().Users}, wantErr: true},
		{name: "no users", config: Config{Port: "8080"}, wantErr: true},
		{name: "empty password", config: Config{Port: "8080", Users: []User{{Username: "a"}}}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.config.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestCreateAndLoadDefaultConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")

	created, err := createDefaultConfigIfNotExist(path)
	if err != nil {
		t.Fatalf("createDefaultConfigIfNotExist: %v", err)
	}
	if !created {
		t.Fatal("expected the config file to be created")
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("config file permissions = %o, want 600", perm)
		}
	}

	created, err = createDefaultConfigIfNotExist(path)
	if err != nil {
		t.Fatalf("second createDefaultConfigIfNotExist: %v", err)
	}
	if created {
		t.Error("existing config file must not be overwritten")
	}

	config, err := loadConfig(path)
	if err != nil {
		t.Fatalf("loadConfig: %v", err)
	}
	if config.Port != "8080" || len(config.Users) != 1 {
		t.Errorf("unexpected config: %+v", config)
	}
	if !config.usesDefaultCredentials() {
		t.Error("expected default credentials to be detected")
	}
}

func TestLoadConfigErrors(t *testing.T) {
	dir := t.TempDir()

	if _, err := loadConfig(filepath.Join(dir, "missing.json")); err == nil {
		t.Error("expected an error for a missing file")
	}

	invalidJSON := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalidJSON, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(invalidJSON); err == nil {
		t.Error("expected an error for invalid JSON")
	}

	invalidConfig := filepath.Join(dir, "no-users.json")
	if err := os.WriteFile(invalidConfig, []byte(`{"port":"8080","users":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(invalidConfig); err == nil {
		t.Error("expected a validation error for a config without users")
	}
}
