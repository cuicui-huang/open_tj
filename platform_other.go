//go:build !darwin && !android

package main

import (
	"context"

	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/app"
	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/logging"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/settings"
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

func runPostReadyMigration(string, credentials.Store, *app.Service) {}
func newPlatformTunnelProvider(_, _ func()) platform.TunnelProvider { return nil }
func platformCapabilities(context.Context) platform.Capabilities {
	return platform.Capabilities{Platform: "unsupported"}
}
func platformSetOpenAtLogin(bool) error                                   { return nil }
func platformOpenAtLogin() bool                                           { return false }
func platformRequestVpnPermission(context.Context) (bool, error)          { return false, nil }
func platformRequestNotificationPermission(context.Context) (bool, error) { return false, nil }
func wirePlatformLifecycle(*mygo.Window, *app.Service) func()             { return nil }
