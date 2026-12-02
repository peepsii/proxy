package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// User is a set of credentials allowed to use the proxy.
type User struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// Config holds the proxy settings loaded from the JSON configuration file.
type Config struct {
	Port  string `json:"port"`
	Users []User `json:"users"`
}

// defaultConfig returns the configuration written when no file exists yet.
func defaultConfig() Config {
	return Config{
		Port: "8080",
		Users: []User{
			{Username: "username", Password: "password"},
		},
	}
}

// Validate checks that the configuration is usable.
func (c Config) Validate() error {
	port, err := strconv.Atoi(c.Port)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q: must be a number between 1 and 65535", c.Port)
	}

	if len(c.Users) == 0 {
		return errors.New("at least one user must be configured")
	}

	for i, u := range c.Users {
		if u.Username == "" || u.Password == "" {
			return fmt.Errorf("user #%d: username and password must not be empty", i+1)
		}
	}

	return nil
}

// usesDefaultCredentials reports whether the default credentials are still configured.
func (c Config) usesDefaultCredentials() bool {
	def := defaultConfig().Users[0]
	for _, u := range c.Users {
		if u == def {
			return true
		}
	}
	return false
}

// loadConfig reads and validates the configuration from filename.
func loadConfig(filename string) (Config, error) {
	var config Config

	data, err := os.ReadFile(filepath.Clean(filename))
	if err != nil {
		return config, err
	}

	if err := json.Unmarshal(data, &config); err != nil {
		return config, fmt.Errorf("parse %s: %w", filename, err)
	}

	if err := config.Validate(); err != nil {
		return config, fmt.Errorf("validate %s: %w", filename, err)
	}

	return config, nil
}

// createDefaultConfigIfNotExist writes a default configuration file when filename does not exist.
// It reports whether a new file was created.
func createDefaultConfigIfNotExist(filename string) (created bool, err error) {
	if _, err := os.Stat(filename); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}

	data, err := json.MarshalIndent(defaultConfig(), "", "    ")
	if err != nil {
		return false, err
	}
	data = append(data, '\n')

	// The file contains credentials: keep it readable by the owner only.
	if err := os.WriteFile(filename, data, 0o600); err != nil {
		return false, err
	}

	return true, nil
}
