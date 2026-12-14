// Package settings keeps the user's preferences: the account name, the
// authentication method, and app options. Passwords never go here; they live in
// the system credential store (package credentials).
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// DefaultMethod is the authentication method used for new installs.
const DefaultMethod = "LDAP3"

// Methods are the authentication methods the gateway accepts.
var Methods = []string{"LDAP3", "LDAP2", "LDAP", "default_method_localdb"}

// Preferences is the JSON stored in the user data directory.
//
// DisableNotify is inverted on purpose: an older config written before the
// option existed lacks the field, and a missing field keeps notifications on.
type Preferences struct {
	Username                 string  `json:"username,omitempty"`
	Method                   string  `json:"auth_method,omitempty"`
	Remember                 bool    `json:"remember,omitempty"`
	BackgroundCloseExplained bool    `json:"background_close_explained,omitempty"`
	ShowLog                  bool    `json:"show_log,omitempty"`
	SplitWidth               float32 `json:"split_width,omitempty"`
	OpenAtLogin              bool    `json:"open_at_login,omitempty"`
	DisableNotify            bool    `json:"disable_notify,omitempty"`
	AutoConnect              bool    `json:"auto_connect,omitempty"`
	Appearance               string  `json:"appearance,omitempty"`
}

// NotifyOnConnect reports whether a successful connection should notify.
func (p Preferences) NotifyOnConnect() bool { return !p.DisableNotify }

// Normalize fills defaults missing from new or upgraded config files.
func (p *Preferences) Normalize() {
	if !slices.Contains(Methods, p.Method) {
		p.Method = DefaultMethod
	}
	if p.SplitWidth < 320 {
		p.SplitWidth = 460
	}
	switch p.Appearance {
	case "light", "dark", "system":
	default:
		p.Appearance = "system"
	}
}

// Load reads preferences at path, returning normalized defaults if missing or invalid.
func Load(path string) Preferences {
	var p Preferences
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	p.Normalize()
	return p
}

// Save writes preferences atomically with mode 0600, creating parent directories.
func Save(path string, p Preferences) error {
	if path == "" {
		return errors.New("settings: empty preferences path")
	}
	p.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
