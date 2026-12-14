//go:build android

package main

import (
	"context"
	"os"
	"time"

	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/app"
	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/logging"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/platform/android"
	"open-tj.local/opentj/internal/settings"
	androidplugin "open-tj.local/opentj/native/android"
)

func handleHeadless([]string) bool     { return false }
func requestSingleInstanceLock() bool  { return true }
func createLogSink(string) *logging.Sink { return nil }

func newCredentialStore() credentials.Store {
	return credentials.NewKeychain(credentials.DefaultService, nil)
}

func loadInitialPreferences(prefsPath string) (settings.Preferences, bool) {
	return settings.Load(prefsPath), false
}

func runPostReadyMigration(prefsPath string, store credentials.Store, svc *app.Service) {
	if prefsPath == "" {
		return
	}
	if _, err := os.Stat(prefsPath); !os.IsNotExist(err) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	migrated := android.MigrateLegacyAccount(ctx, androidplugin.Default())
	if !migrated.Found {
		return
	}
	if migrated.HasPassword {
		if store == nil {
			return
		}
		if err := store.Save(migrated.Creds); err != nil {
			// Keep legacy SharedPreferences intact if Keystore migration failed.
			return
		}
	}
	if err := settings.Save(prefsPath, migrated.Prefs); err != nil {
		return
	}
	if migrated.Cleanup != nil {
		migrated.Cleanup()
	}
	if svc != nil {
		svc.ApplyMigratedPreferences(migrated.Prefs, migrated.HasPassword)
	}
}

var activeAndroidProvider *android.Provider

func newPlatformTunnelProvider(onDisconnect, onRevoked func()) platform.TunnelProvider {
	p := android.NewProvider(androidplugin.Default(), android.Hooks{
		OnDisconnectRequested: onDisconnect,
		OnRevoked:             onRevoked,
	})
	activeAndroidProvider = p
	return p
}

func platformCapabilities(ctx context.Context) platform.Capabilities {
	bridge := androidplugin.Default()
	caps := platform.Capabilities{
		Platform:                 "android",
		SupportsVpnPermission:    true,
		SupportsNotifyPermission: true,
		CanOpenTunnel:            bridge.Available(),
	}
	if bridge.Available() {
		qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if st, err := bridge.Status(qCtx); err == nil {
			caps.VpnAuthorized = st.VpnPrepared
			caps.NotificationAuthorized = st.NotificationGranted
			caps.NetworkAvailable = st.NetworkAvailable
			caps.NetworkTransport = st.NetworkTransport
		}
	}
	return caps
}

func platformSetOpenAtLogin(bool) error { return nil }
func platformOpenAtLogin() bool         { return false }

func platformRequestVpnPermission(ctx context.Context) (bool, error) {
	return androidplugin.Default().PrepareVPN(ctx)
}

func platformRequestNotificationPermission(ctx context.Context) (bool, error) {
	return androidplugin.Default().RequestNotificationPermission(ctx)
}

func wirePlatformLifecycle(_ *mygo.Window, svc *app.Service) func() {
	if activeAndroidProvider != nil {
		activeAndroidProvider.StartWatchingEvents()
	}
	// Android foreground VpnService must keep running while the app moves to
	// the background; Power.OnResume only refreshes live permission/network status.
	mygo.Power.OnResume(func() {
		svc.NotifyCapabilitiesChanged(context.Background())
	})
	mygo.App.OnActivate(func(bool) {
		svc.NotifyCapabilitiesChanged(context.Background())
	})
	return nil
}
