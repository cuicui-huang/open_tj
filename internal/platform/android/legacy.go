package android

import (
	"context"

	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/settings"
	androidplugin "open-tj.local/opentj/native/android"
)

// MigrateLegacyAccount reads saved 0.2.1 SharedPreferences + Android Keystore
// credentials through bridge without clearing legacy data until Cleanup runs.
func MigrateLegacyAccount(ctx context.Context, bridge androidplugin.Bridge) platform.MigratedAccount {
	if bridge == nil || !bridge.Available() {
		return platform.MigratedAccount{}
	}
	legacy, err := bridge.LoadLegacyAccount(ctx)
	if err != nil || !legacy.Found {
		return platform.MigratedAccount{}
	}
	prefs := settings.Preferences{
		Username: legacy.Username,
		Method:   legacy.Method,
		Remember: legacy.Remember,
	}
	prefs.Normalize()
	return platform.MigratedAccount{
		Found:           true,
		Prefs:           prefs,
		Creds:           credentials.Credentials{Username: legacy.Username, Password: legacy.Password},
		HasPassword:     legacy.Remember && legacy.Password != "",
		DecryptionError: legacy.DecryptionError,
		Cleanup: func() {
			_ = bridge.ClearLegacyAccount(context.Background())
		},
	}
}
