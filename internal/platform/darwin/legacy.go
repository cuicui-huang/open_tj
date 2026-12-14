//go:build darwin

package darwin

import (
	"encoding/json"
	"os/exec"
	"strings"

	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/settings"
)

// LegacyDefaults reads preferences kept by the earlier SwiftUI client in user
// defaults, preserving username, method, and remember choice across upgrades.
func LegacyDefaults(domain string) settings.Preferences {
	read := func(key string) string {
		out, err := exec.Command("/usr/bin/defaults", "read", domain, key).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	var p settings.Preferences
	p.Username = read("username")
	p.Method = read("authMethod")
	p.Remember = read("remember") == "1"
	p.Normalize()
	return p
}

// LegacyKeychain reads the generic password stored by the SwiftUI client via
// macOS security CLI because that legacy item had no account attribute.
func LegacyKeychain() (credentials.Credentials, bool, error) {
	out, err := exec.Command("/usr/bin/security", "find-generic-password",
		"-s", credentials.LegacyService, "-w").Output()
	if err != nil {
		return credentials.Credentials{}, false, nil
	}
	var c credentials.Credentials
	if err := json.Unmarshal(trimNewline(out), &c); err != nil {
		return credentials.Credentials{}, false, nil
	}
	return c, c.Username != "" && c.Password != "", nil
}

func trimNewline(b []byte) []byte {
	for len(b) > 0 && (b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}
