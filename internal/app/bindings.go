package app

import (
	"context"

	"open-tj.local/opentj/internal/platform"
)

// Bindings exposes only the JSON-encodable methods intended for the React frontend.
type Bindings struct {
	svc *Service
}

// Bindings returns the frontend-facing RPC facade for mygo.BindAs("OpenTJ", ...).
func (s *Service) Bindings() *Bindings {
	return &Bindings{svc: s}
}

// GetSnapshot returns the full non-secret state snapshot for initial hydration or resume.
func (b *Bindings) GetSnapshot(ctx context.Context) AppSnapshot {
	return b.svc.GetSnapshot(ctx)
}

// Connect initiates a VPN connection using the submitted form and/or stored credentials.
func (b *Bindings) Connect(ctx context.Context, req ConnectRequest) error {
	return b.svc.Connect(ctx, req)
}

// Disconnect stops any active VPN session and waits for host network restoration.
func (b *Bindings) Disconnect() error {
	return b.svc.Disconnect()
}

// UpdatePreferences persists non-secret user preferences and login-item state.
func (b *Bindings) UpdatePreferences(req PreferencesRequest) (PreferencesState, error) {
	return b.svc.UpdatePreferences(req)
}

// ForgetCredentials removes any password saved in the system credential store.
func (b *Bindings) ForgetCredentials() error {
	return b.svc.ForgetCredentials()
}

// RefreshDiagnostics runs campus connectivity probes over the active tunnel.
func (b *Bindings) RefreshDiagnostics() error {
	return b.svc.RefreshDiagnostics()
}

// GetLogs queries filtered in-memory logs.
func (b *Bindings) GetLogs(query LogQuery) LogPage {
	return b.svc.GetLogs(query)
}

// ClearLogs clears all in-memory log entries.
func (b *Bindings) ClearLogs() error {
	return b.svc.ClearLogs()
}

// GetCapabilities returns platform capabilities and live permission states.
func (b *Bindings) GetCapabilities(ctx context.Context) platform.Capabilities {
	return b.svc.GetCapabilities(ctx)
}

// RequestVpnPermission prompts the user for Android VPN permission if required.
func (b *Bindings) RequestVpnPermission(ctx context.Context) (bool, error) {
	return b.svc.RequestVpnPermission(ctx)
}

// RequestNotificationPermission prompts the user for notification permission on Android 13+.
func (b *Bindings) RequestNotificationPermission(ctx context.Context) (bool, error) {
	return b.svc.RequestNotificationPermission(ctx)
}

// OpenMainWindow raises the main window on desktop platforms.
func (b *Bindings) OpenMainWindow() {
	b.svc.OpenMainWindow()
}

// QuitApp initiates graceful shutdown, disconnecting and restoring the network first.
func (b *Bindings) QuitApp() {
	b.svc.QuitApp()
}

// GetLicenses returns third-party license notices for Settings.
func (b *Bindings) GetLicenses() []LicenseNotice {
	return b.svc.GetLicenses()
}
