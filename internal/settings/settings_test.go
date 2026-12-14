package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaultsAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "preferences.json")
	p := Load(path)
	if p.Method != DefaultMethod || p.Appearance != "system" {
		t.Fatalf("defaults = %+v", p)
	}
	p.Username = "student"
	p.Remember = true
	p.Appearance = "dark"
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	loaded := Load(path)
	if loaded.Username != "student" || !loaded.Remember || loaded.Appearance != "dark" {
		t.Fatalf("loaded %+v", loaded)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("permissions: %v %v", info, err)
	}
}

func TestOldFileKeepsNotificationsOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	old := []byte("{\n  \"username\": \"student\",\n  \"auth_method\": \"LDAP3\",\n  \"remember\": true\n}\n")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	p := Load(path)
	if !p.NotifyOnConnect() {
		t.Fatal("old config without disable_notify should notify")
	}
	if p.OpenAtLogin || p.AutoConnect {
		t.Fatalf("old config opted into %+v", p)
	}
	p.DisableNotify = true
	if err := Save(path, p); err != nil {
		t.Fatal(err)
	}
	if loaded := Load(path); loaded.NotifyOnConnect() {
		t.Fatal("explicit opt-out did not survive reload")
	}
}

func TestLoadIgnoresBrokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preferences.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := Load(path); p.Method != DefaultMethod {
		t.Fatalf("method %q", p.Method)
	}
}
