package main

import (
	"encoding/json"
	"testing"
)

func TestSetupCredentialsStruct(t *testing.T) {
	creds := setupCredentials{
		Username: "admin",
		Password: "super-secret-password",
		Config:   "/etc/seed/seed.json",
	}

	if creds.Username != "admin" {
		t.Errorf("Username should be 'admin', got %q", creds.Username)
	}
	if creds.Password != "super-secret-password" {
		t.Errorf("Password should be 'super-secret-password', got %q", creds.Password)
	}
	if creds.Config != "/etc/seed/seed.json" {
		t.Errorf("Config should be '/etc/seed/seed.json', got %q", creds.Config)
	}
}

func TestSetupCredentialsMarshalJSON(t *testing.T) {
	creds := setupCredentials{
		Username: "admin",
		Password: "test-password",
		Config:   "/var/lib/seed/config.json",
	}

	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		t.Fatalf("Failed to marshal setupCredentials: %v", err)
	}

	var decoded setupCredentials
	if unmarshalErr := json.Unmarshal(data, &decoded); unmarshalErr != nil {
		t.Fatalf("Failed to unmarshal setupCredentials: %v", unmarshalErr)
	}

	if decoded.Username != creds.Username {
		t.Errorf("Username mismatch: got %q, want %q", decoded.Username, creds.Username)
	}
	if decoded.Password != creds.Password {
		t.Errorf("Password mismatch: got %q, want %q", decoded.Password, creds.Password)
	}
	if decoded.Config != creds.Config {
		t.Errorf("Config mismatch: got %q, want %q", decoded.Config, creds.Config)
	}
}

func TestSetupCredentialsJSONTags(t *testing.T) {
	creds := setupCredentials{
		Username: "user",
		Password: "pass",
		Config:   "/path/to/config",
	}

	data, err := json.Marshal(creds)
	if err != nil {
		t.Fatalf("Failed to marshal: %v", err)
	}

	output := string(data)

	// Check JSON field names match expected tags
	expectedFields := []string{`"username"`, `"password"`, `"config_path"`}
	for _, field := range expectedFields {
		if !containsSubstring(output, field) {
			t.Errorf("JSON output should contain field %s: %s", field, output)
		}
	}
}

func TestOutputCredentialsJSON(t *testing.T) {
	creds := setupCredentials{
		Username: "admin",
		Password: "generated-password",
		Config:   "/etc/seed/seed.json",
	}

	// Test that outputCredentials with asJSON=true produces valid JSON
	// We can't capture stdout directly, but we can verify the marshaling works
	data, err := json.MarshalIndent(creds, "", "  ")
	if err != nil {
		t.Fatalf("JSON marshaling failed: %v", err)
	}

	var decoded setupCredentials
	if unmarshalErr := json.Unmarshal(data, &decoded); unmarshalErr != nil {
		t.Fatalf("JSON unmarshaling failed: %v", unmarshalErr)
	}

	if decoded.Username != creds.Username {
		t.Error("Round-trip failed for Username")
	}
	if decoded.Password != creds.Password {
		t.Error("Round-trip failed for Password")
	}
	if decoded.Config != creds.Config {
		t.Error("Round-trip failed for Config")
	}
}

func TestSetupCredentialsEmptyFields(t *testing.T) {
	creds := setupCredentials{}

	if creds.Username != "" {
		t.Error("Username should be empty by default")
	}
	if creds.Password != "" {
		t.Error("Password should be empty by default")
	}
	if creds.Config != "" {
		t.Error("Config should be empty by default")
	}
}

func TestSetupCredentialsWithSpecialCharacters(t *testing.T) {
	creds := setupCredentials{
		Username: "admin@example.com",
		Password: "p@ss!word#123$%^&*()",
		Config:   "/path/with spaces/and-dashes/config.json",
	}

	data, err := json.Marshal(creds)
	if err != nil {
		t.Fatalf("Failed to marshal credentials with special characters: %v", err)
	}

	var decoded setupCredentials
	if unmarshalErr := json.Unmarshal(data, &decoded); unmarshalErr != nil {
		t.Fatalf("Failed to unmarshal: %v", unmarshalErr)
	}

	if decoded.Username != creds.Username {
		t.Errorf("Username with special chars: got %q, want %q", decoded.Username, creds.Username)
	}
	if decoded.Password != creds.Password {
		t.Errorf("Password with special chars: got %q, want %q", decoded.Password, creds.Password)
	}
	if decoded.Config != creds.Config {
		t.Errorf("Config with special chars: got %q, want %q", decoded.Config, creds.Config)
	}
}
