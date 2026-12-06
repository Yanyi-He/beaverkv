package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTokenFilesRejectPublicPermissionsAndShortSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 32)), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := TokenFile(path); err == nil {
		t.Fatal("public token file accepted")
	}
	_ = os.Chmod(path, 0600)
	if token, err := TokenFile(path); err != nil || len(token) != 32 {
		t.Fatal("private token rejected")
	}
	_ = os.WriteFile(path, []byte("short"), 0600)
	if _, err := TokenFile(path); err == nil {
		t.Fatal("short token accepted")
	}
}
