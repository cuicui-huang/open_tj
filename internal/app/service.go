package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/logging"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/settings"
	"open-tj.local/opentj/internal/tunnel"
	"open-tj.local/opentj/internal/vpn"
)

const (
	maxLogEntries = 2000
	historyLength = 60
)

// Runner is the VPN supervisor interface driven by Service.
type Runner interface {
	Run(context.Context, protocol.Credentials)
	Sleep()
	Wake()
}

// Config configures an app Service.
type Config struct {
	VPN                           vpn.Config
	Log                           *logging.Sink
	Store                         credentials.Store
	Prefs                         settings.Preferences
	SavePrefs                     func(settings.Preferences) error
	Version                       string
	Now                           func() time.Time
	NewRunner                     func(vpn.Config, vpn.Reporter) Runner
	ProbeFn                       func(context.Context, string) []diagnostics.ProbeResult
	Notify                        func(title, body string)
	GetCapabilities               func(context.Context) platform.Capabilities
	SetOpenAtLogin                func(bool) error
	OpenAtLogin                   func() bool
	RequestVpnPermission          func(context.Context) (bool, error)
	RequestNotificationPermission func(context.Context) (bool, error)
	OpenMain                      func()
	Quit                          func()
	OnStateChange                 func()
	// DisableEvents turns off MyGo Event broadcasts in headless unit tests.
	DisableEvents bool
	// BroadcastOverride intercepts event broadcasts in unit tests.
	BroadcastOverride func(name string, payload any)
}

// Service owns the authoritative Open TJ state and exposes typed bindings for React.
type Service struct {
	cfg Config

	mu                  sync.Mutex
	prefs               settings.Preferences
	cachedPassword      string
	hasStoredCredential bool
	credentialError     string
	loginError          string

	seq       uint64
	sessionID uint64

	vpnState         vpn.State
	status           string
	detail           string
	iface            string
	active           bool
	stopping         bool
	connected        bool
	connectedAt      time.Time
	lastError        string
	gatewayReason    int
	recoveryRequired bool
	restoreFailures  []string
	tunnelDNS        []string

	uploadBPS     float64
	downloadBPS   float64
	uploadBytes   int64
	downloadBytes int64
	uploadHistory []float64
	downHistory   []float64

	probes     []diagnostics.ProbeResult
	probesAt   time.Time
	checking   bool
	diagGen    uint64
	diagCancel context.CancelFunc

	entries []logging.Entry
	nextID  int

	runner    Runner
	cancel    context.CancelFunc
	onStopped func()
}

// New creates a configured Service ready for MyGo binding.
func New(cfg Config) *Service {
	if cfg.NewRunner == nil {
		cfg.NewRunner = func(v vpn.Config, r vpn.Reporter) Runner { return vpn.New(v, r) }
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.ProbeFn == nil {
		cfg.ProbeFn = diagnostics.ProbeSites
	}
	if cfg.VPN.Gateway == "" {
		cfg.VPN.Gateway = vpn.DefaultGateway
	}
	if cfg.Notify == nil {
		cfg.Notify = func(title, body string) {
			n := mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body})
			go func() { _ = n.Show() }()
		}
	}
	prefs := cfg.Prefs
	prefs.Normalize()

	return &Service{
		cfg:                 cfg,
		prefs:               prefs,
		hasStoredCredential: prefs.Remember && strings.TrimSpace(prefs.Username) != "",
		vpnState:            vpn.StateIdle,
		status:              "未连接",
		detail:              "输入同济 VPN 账号后连接",
	}
}

// ---- Bound MyGo Service Methods (called from React via OpenTJ.*) ----

// GetSnapshot returns the complete authoritative application state without secrets.
func (s *Service) GetSnapshot(ctx context.Context) AppSnapshot {
	caps := s.resolveCapabilities(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()

	return AppSnapshot{
		Seq:                 s.seq,
		SessionID:           s.sessionID,
		Version:             s.versionLocked(),
		Gateway:             s.cfg.VPN.Gateway,
		FirstLaunch:         strings.TrimSpace(s.prefs.Username) == "",
		HasStoredCredential: s.hasStoredCredential,
		CredentialError:     s.credentialError,
		LoginError:          s.loginError,
		Preferences:         s.prefsStateLocked(),
		VPN:                 s.vpnPayloadLocked(),
		Traffic:             s.trafficLocked(),
		Diagnostics:         s.diagnosticsLocked(),
		Capabilities:        caps,
		Logs:                s.queryLogsLocked(LogQuery{Level: "all", Limit: 500}),
	}
}

// Connect validates credentials (lazily reading the system store if needed),
// persists non-secret preferences, and starts the VPN supervisor.
func (s *Service) Connect(ctx context.Context, req ConnectRequest) error {
	caps := s.resolveCapabilities(ctx)
	if !caps.CanOpenTunnel {
		errMsg := "当前平台或版本无法建立 VPN 隧道"
		s.addLog("warning", "app", errMsg)
		return errors.New(errMsg)
	}

	username := strings.TrimSpace(req.Username)
	method := req.Method
	if !slices.Contains(settings.Methods, method) {
		method = settings.DefaultMethod
	}

	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		return errors.New("已有连接正在进行中")
	}
	if username == "" {
		username = strings.TrimSpace(s.prefs.Username)
	}
	password := req.Password
	remember := req.Remember
	useSaved := req.UseSavedPassword || (password == "" && remember)
	cached := s.cachedPassword
	s.mu.Unlock()

	if username == "" {
		return errors.New("请输入同济大学账号")
	}

	if password == "" && useSaved && s.cfg.Store != nil {
		stored, found, err := s.cfg.Store.Load()
		if err != nil {
			friendly := friendlyCredentialError(err)
			s.mu.Lock()
			s.credentialError = friendly
			s.mu.Unlock()
			s.addLog("warning", "app", "无法读取系统凭据："+err.Error())
			s.emitPreferences()
			return errors.New(friendly)
		}
		if found && (stored.Username == "" || stored.Username == username || username == "") {
			if username == "" {
				username = stored.Username
			}
			password = stored.Password
			s.mu.Lock()
			s.credentialError = ""
			s.hasStoredCredential = true
			s.mu.Unlock()
		}
	}
	if password == "" {
		password = cached
	}
	if password == "" {
		return errors.New("请输入校园 VPN 密码")
	}

	// Update preferences & credential store before starting the tunnel.
	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		return errors.New("已有连接正在进行中")
	}
	s.prefs.Username = username
	s.prefs.Method = method
	s.prefs.Remember = remember
	if remember {
		s.cachedPassword = password
		s.hasStoredCredential = true
	} else {
		s.cachedPassword = ""
		s.hasStoredCredential = false
	}
	s.credentialError = ""
	prefsCopy := s.prefs
	s.mu.Unlock()

	if s.cfg.SavePrefs != nil {
		_ = s.cfg.SavePrefs(prefsCopy)
	}
	if s.cfg.Store != nil {
		if remember {
			if err := s.cfg.Store.Save(credentials.Credentials{
				Username: username,
				Password: password,
			}); err != nil {
				s.addLog("error", "app", "无法保存系统凭据："+err.Error())
			}
		} else {
			_ = s.cfg.Store.Delete()
		}
	}
	s.emitPreferences()

	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		return errors.New("已有连接正在进行中")
	}
	s.cancelDiagnosticsLocked()
	s.sessionID++
	sessionID := s.sessionID
	s.active = true
	s.stopping = false
	s.connected = false
	s.connectedAt = time.Time{}
	s.iface = ""
	s.lastError = ""
	s.gatewayReason = 0
	s.recoveryRequired = false
	s.restoreFailures = nil
	s.tunnelDNS = nil
	s.probes = nil
	s.probesAt = time.Time{}
	s.checking = false
	s.uploadBPS, s.downloadBPS = 0, 0
	s.uploadBytes, s.downloadBytes = 0, 0
	s.uploadHistory, s.downHistory = nil, nil
	s.vpnState = vpn.StateAuthorizing
	s.status = "正在连接"
	s.detail = "正在准备系统隧道…"

	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	rep := &sessionReporter{svc: s, sessionID: sessionID}
	runner := s.cfg.NewRunner(s.cfg.VPN, rep)
	s.runner = runner
	s.mu.Unlock()

	s.addLog("info", "app", "开始连接 "+s.cfg.VPN.Gateway+" · 认证方式 "+method)
	s.emitVPNState(sessionID)
	s.emitDiagnostics(sessionID)
	s.emitTraffic(sessionID, tunnel.TrafficSample{})

	cred := protocol.Credentials{
		Username: username,
		Password: password,
		Method:   method,
	}
	go func() {
		runner.Run(runCtx, cred)
		s.finishSession(sessionID)
	}()
	return nil
}

// Disconnect cancels the active VPN session and waits cleanly in background for
// network restoration.
func (s *Service) Disconnect() error {
	s.mu.Lock()
	if !s.active || s.stopping {
		s.mu.Unlock()
		return nil
	}
	s.stopping = true
	s.vpnState = vpn.StateDisconnecting
	s.status = "正在断开"
	s.detail = "正在关闭隧道并恢复网络设置…"
	s.cancelDiagnosticsLocked()
	cancel := s.cancel
	sessionID := s.sessionID
	s.mu.Unlock()

	s.addLog("info", "app", "收到断开请求，等待网络恢复")
	s.emitVPNState(sessionID)
	s.emitDiagnostics(sessionID)
	if cancel != nil {
		cancel()
	}
	return nil
}

// UpdatePreferences updates preferences and optionally login-item status.
func (s *Service) UpdatePreferences(req PreferencesRequest) (PreferencesState, error) {
	if req.OpenAtLogin != nil && s.cfg.SetOpenAtLogin != nil {
		if err := s.cfg.SetOpenAtLogin(*req.OpenAtLogin); err != nil {
			s.mu.Lock()
			s.loginError = "无法更改开机启动：" + err.Error()
			out := s.prefsStateLocked()
			s.mu.Unlock()
			s.addLog("error", "app", "无法更改开机启动："+err.Error())
			s.emitPreferences()
			return out, err
		}
		s.mu.Lock()
		s.loginError = ""
		s.mu.Unlock()
	}

	s.mu.Lock()
	modifiesAccount := req.Username != nil || req.Method != nil || req.Remember != nil
	if s.active && modifiesAccount {
		out := s.prefsStateLocked()
		s.mu.Unlock()
		return out, errors.New("连接进行中，请先断开后再修改账号信息")
	}

	if req.Username != nil {
		s.prefs.Username = strings.TrimSpace(*req.Username)
	}
	if req.Method != nil && slices.Contains(settings.Methods, *req.Method) {
		s.prefs.Method = *req.Method
	}
	deleteStored := false
	if req.Remember != nil {
		s.prefs.Remember = *req.Remember
		if !*req.Remember {
			s.cachedPassword = ""
			s.hasStoredCredential = false
			deleteStored = true
		}
	}
	if req.AutoConnect != nil {
		s.prefs.AutoConnect = *req.AutoConnect
	}
	if req.NotifyConnect != nil {
		s.prefs.DisableNotify = !*req.NotifyConnect
	}
	if req.OpenAtLogin != nil {
		s.prefs.OpenAtLogin = *req.OpenAtLogin
	}
	if req.Appearance != nil {
		s.prefs.Appearance = *req.Appearance
	}
	s.prefs.Normalize()
	prefsCopy := s.prefs
	out := s.prefsStateLocked()
	s.mu.Unlock()

	if deleteStored && s.cfg.Store != nil {
		_ = s.cfg.Store.Delete()
	}
	if s.cfg.SavePrefs != nil {
		if err := s.cfg.SavePrefs(prefsCopy); err != nil {
			return out, err
		}
	}
	s.emitPreferences()
	return out, nil
}

// ForgetCredentials removes any stored password from the system store.
func (s *Service) ForgetCredentials() error {
	s.mu.Lock()
	if s.active {
		s.mu.Unlock()
		return errors.New("请先断开 VPN 连接后再清除已保存凭据")
	}
	s.cachedPassword = ""
	s.hasStoredCredential = false
	s.credentialError = ""
	s.prefs.Remember = false
	prefsCopy := s.prefs
	s.mu.Unlock()

	if s.cfg.Store != nil {
		if err := s.cfg.Store.Delete(); err != nil {
			return err
		}
	}
	if s.cfg.SavePrefs != nil {
		_ = s.cfg.SavePrefs(prefsCopy)
	}
	s.addLog("info", "app", "已清除系统保存的 VPN 密码")
	s.emitPreferences()
	return nil
}

// RefreshDiagnostics runs campus connectivity probes over the active tunnel,
// cancelling any previous manual probe so stale results never overwrite current state.
func (s *Service) RefreshDiagnostics() error {
	s.mu.Lock()
	if !s.connected || s.stopping {
		s.mu.Unlock()
		return errors.New("请先连接 VPN 后再执行诊断")
	}
	s.cancelDiagnosticsLocked()
	diagCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	s.diagCancel = cancel
	s.diagGen++
	diagGen := s.diagGen
	sessionID := s.sessionID
	s.checking = true
	dns := ""
	if len(s.tunnelDNS) > 0 {
		dns = s.tunnelDNS[0]
	}
	s.mu.Unlock()

	s.emitDiagnostics(sessionID)

	go func() {
		defer cancel()
		results := s.cfg.ProbeFn(diagCtx, dns)
		if diagCtx.Err() != nil {
			return
		}
		s.mu.Lock()
		stale := s.sessionID != sessionID || s.diagGen != diagGen || !s.connected || s.stopping
		if !stale {
			s.checking = false
			s.probes = results
			s.probesAt = s.cfg.Now()
		}
		s.mu.Unlock()
		if !stale {
			s.addLog("info", "diagnostics", diagnostics.ProbeSummary(results))
			s.emitDiagnostics(sessionID)
		}
	}()
	return nil
}

// GetLogs queries filtered in-memory logs.
func (s *Service) GetLogs(query LogQuery) LogPage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.queryLogsLocked(query)
}

// ClearLogs clears all in-memory log entries and notifies the frontend.
func (s *Service) ClearLogs() error {
	s.mu.Lock()
	s.entries = nil
	sessionID := s.sessionID
	s.mu.Unlock()
	s.emitLogReset(sessionID)
	return nil
}

// GetCapabilities returns current platform capabilities and permission states.
func (s *Service) GetCapabilities(ctx context.Context) platform.Capabilities {
	return s.resolveCapabilities(ctx)
}

// RequestVpnPermission prompts for Android VPN consent when needed.
func (s *Service) RequestVpnPermission(ctx context.Context) (bool, error) {
	if s.cfg.RequestVpnPermission == nil {
		return true, nil
	}
	granted, err := s.cfg.RequestVpnPermission(ctx)
	s.emitCapabilities(ctx)
	return granted, err
}

// RequestNotificationPermission prompts for Android 13+ notification permission.
func (s *Service) RequestNotificationPermission(ctx context.Context) (bool, error) {
	if s.cfg.RequestNotificationPermission == nil {
		return true, nil
	}
	granted, err := s.cfg.RequestNotificationPermission(ctx)
	s.emitCapabilities(ctx)
	return granted, err
}

// OpenMainWindow raises the main desktop window from the menu bar popover.
func (s *Service) OpenMainWindow() {
	if s.cfg.OpenMain != nil {
		s.cfg.OpenMain()
	}
}

// QuitApp initiates graceful shutdown, waiting for network restoration first.
func (s *Service) QuitApp() {
	if s.cfg.Quit != nil {
		s.cfg.Quit()
	}
}

// GetLicenses returns third-party license notices for the Settings page.
func (s *Service) GetLicenses() []LicenseNotice {
	return []LicenseNotice{
		{Name: "Open TJ", License: "MIT", Detail: "同济大学校园 VPN 跨平台客户端 (macOS & Android)"},
		{Name: "MyGo (github.com/egoist/mygo)", License: "MIT", Detail: "跨平台应用框架、类型化 Bindings/Events 与原生打包"},
		{Name: "Liquid Glass UI & @ui-sdk", License: "MIT", Detail: "WebGL2 液态玻璃组件库与无障碍交互内核"},
		{Name: "React / Tailwind CSS / Lucide", License: "MIT / ISC", Detail: "共享界面渲染、样式系统与线性图标"},
		{Name: "Go Standard Library & golang.org/x/sys", License: "BSD-3-Clause", Detail: "网络协议栈、TLS 与跨平台系统接口"},
	}
}

// ---- Lifecycle & Desktop Integration Helpers ----

// Active reports whether a VPN session or reconnect loop is running.
func (s *Service) Active() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active
}

// Stopping reports whether disconnection is currently in progress.
func (s *Service) Stopping() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopping
}

// Connected reports whether the tunnel is currently up.
func (s *Service) Connected() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.connected
}

// DownloadBPS returns the latest download rate in bytes/second (for macOS tray).
func (s *Service) DownloadBPS() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.downloadBPS
}

// ConnectSaved starts a connection using the currently saved username/credentials
// (used by macOS menu bar tray and startup AutoConnect).
func (s *Service) ConnectSaved() bool {
	s.mu.Lock()
	req := ConnectRequest{
		Username:         s.prefs.Username,
		Method:           s.prefs.Method,
		Remember:         s.prefs.Remember,
		UseSavedPassword: true,
	}
	s.mu.Unlock()
	if err := s.Connect(context.Background(), req); err != nil {
		s.OpenMainWindow()
		return false
	}
	return true
}

// MaybeAutoConnect runs at launch when AutoConnect is enabled, lazily loading
// stored credentials from the system keychain/keystore when available.
func (s *Service) MaybeAutoConnect() {
	s.mu.Lock()
	auto := s.prefs.AutoConnect
	remember := s.prefs.Remember
	user := strings.TrimSpace(s.prefs.Username)
	method := s.prefs.Method
	s.mu.Unlock()
	if !auto {
		return
	}
	if !remember || user == "" {
		s.addLog("info", "app", "已开启启动时自动连接，但没有保存完整的账号，已跳过")
		return
	}
	if err := s.Connect(context.Background(), ConnectRequest{
		Username:         user,
		Method:           method,
		Remember:         true,
		UseSavedPassword: true,
	}); err != nil {
		s.addLog("info", "app", "启动时自动连接未能启动："+err.Error())
	}
}

// ApplyMigratedPreferences applies post-launch migrated preferences and emits an
// app:preferences event so the frontend reflects the migrated state cleanly.
func (s *Service) ApplyMigratedPreferences(prefs settings.Preferences, hasStoredCredential bool) {
	prefs.Normalize()
	s.mu.Lock()
	s.prefs = prefs
	s.hasStoredCredential = hasStoredCredential || (prefs.Remember && strings.TrimSpace(prefs.Username) != "")
	s.credentialError = ""
	s.loginError = ""
	s.mu.Unlock()
	if s.cfg.SavePrefs != nil {
		_ = s.cfg.SavePrefs(prefs)
	}
	s.emitPreferences()
}

// RequestQuit disconnects an active session before calling quit so host network
// settings are always restored prior to process exit.
func (s *Service) RequestQuit(quit func()) {
	s.mu.Lock()
	if !s.active {
		s.mu.Unlock()
		quit()
		return
	}
	s.onStopped = quit
	alreadyStopping := s.stopping
	s.mu.Unlock()
	if !alreadyStopping {
		_ = s.Disconnect()
	}
}

// Sleep notifies the active supervisor of macOS system sleep.
func (s *Service) Sleep() {
	s.mu.Lock()
	runner := s.runner
	s.mu.Unlock()
	if runner != nil {
		runner.Sleep()
	}
}

// Wake notifies the active supervisor of macOS system wake.
func (s *Service) Wake() {
	s.mu.Lock()
	runner := s.runner
	s.mu.Unlock()
	if runner != nil {
		runner.Wake()
	}
}

// BackgroundCloseExplained reports whether the hide-to-tray notice has been shown.
func (s *Service) BackgroundCloseExplained() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prefs.BackgroundCloseExplained
}

// MarkBackgroundCloseExplained persists that the hide-to-tray notice was shown.
func (s *Service) MarkBackgroundCloseExplained() {
	s.mu.Lock()
	s.prefs.BackgroundCloseExplained = true
	prefsCopy := s.prefs
	s.mu.Unlock()
	if s.cfg.SavePrefs != nil {
		_ = s.cfg.SavePrefs(prefsCopy)
	}
}

// NotifyCapabilitiesChanged refreshes and broadcasts capabilities (e.g., on Android resume).
func (s *Service) NotifyCapabilitiesChanged(ctx context.Context) {
	s.emitCapabilities(ctx)
}

// AddLog records a sanitized log entry in memory and broadcasts it.
func (s *Service) AddLog(level, component, message string) {
	s.addLog(level, component, message)
}

// ---- Internal State & Event Emitters ----

func (s *Service) finishSession(sessionID uint64) {
	s.mu.Lock()
	if s.sessionID != sessionID {
		s.mu.Unlock()
		return
	}
	s.active = false
	s.stopping = false
	s.connected = false
	s.connectedAt = time.Time{}
	s.iface = ""
	s.tunnelDNS = nil
	s.cancelDiagnosticsLocked()
	s.probes = nil
	s.probesAt = time.Time{}
	s.checking = false
	s.cancel = nil
	s.runner = nil
	if s.vpnState == vpn.StateConnecting || s.vpnState == vpn.StateAuthorizing ||
		s.vpnState == vpn.StateConnected || s.vpnState == vpn.StateDisconnecting ||
		s.vpnState == vpn.StateReconnecting || s.vpnState == vpn.StateSuspended {
		if s.recoveryRequired {
			s.vpnState = vpn.StateRecoveryRequired
		} else {
			s.vpnState = vpn.StateIdle
		}
	}
	cb := s.onStopped
	s.onStopped = nil
	s.mu.Unlock()

	s.emitVPNState(sessionID)
	s.emitDiagnostics(sessionID)
	if cb != nil {
		cb()
	}
}

func (s *Service) cancelDiagnosticsLocked() {
	if s.diagCancel != nil {
		s.diagCancel()
		s.diagCancel = nil
	}
	s.diagGen++
	s.checking = false
}

func (s *Service) resolveCapabilities(ctx context.Context) platform.Capabilities {
	if s.cfg.GetCapabilities != nil {
		return s.cfg.GetCapabilities(ctx)
	}
	return platform.Capabilities{
		Platform:      "unknown",
		CanOpenTunnel: s.cfg.VPN.Provider != nil && s.cfg.VPN.Provider.Supported(),
	}
}

func (s *Service) versionLocked() string {
	if s.cfg.Version != "" {
		return s.cfg.Version
	}
	return mygo.App.Version()
}

func (s *Service) prefsStateLocked() PreferencesState {
	openAtLogin := s.prefs.OpenAtLogin
	if s.cfg.OpenAtLogin != nil {
		openAtLogin = s.cfg.OpenAtLogin()
	}
	return PreferencesState{
		Username:        s.prefs.Username,
		Method:          s.prefs.Method,
		Remember:        s.prefs.Remember,
		AutoConnect:     s.prefs.AutoConnect,
		NotifyOnConnect: s.prefs.NotifyOnConnect(),
		OpenAtLogin:     openAtLogin,
		Appearance:      s.prefs.Appearance,
	}
}

func (s *Service) vpnPayloadLocked() VPNStatePayload {
	connectedAt := ""
	if !s.connectedAt.IsZero() {
		connectedAt = s.connectedAt.UTC().Format(time.RFC3339Nano)
	}
	return VPNStatePayload{
		State:            s.vpnState,
		Status:           s.status,
		Detail:           s.detail,
		Interface:        s.iface,
		ConnectedAt:      connectedAt,
		Active:           s.active,
		Stopping:         s.stopping,
		Connected:        s.connected,
		Error:            s.lastError,
		GatewayReason:    s.gatewayReason,
		RecoveryRequired: s.recoveryRequired,
		RestoreFailures:  append([]string(nil), s.restoreFailures...),
	}
}

func (s *Service) trafficLocked() TrafficSnapshot {
	return TrafficSnapshot{
		UploadBPS:     s.uploadBPS,
		DownloadBPS:   s.downloadBPS,
		UploadBytes:   s.uploadBytes,
		DownloadBytes: s.downloadBytes,
		UploadHistory: append([]float64(nil), s.uploadHistory...),
		DownHistory:   append([]float64(nil), s.downHistory...),
	}
}

func (s *Service) diagnosticsLocked() DiagnosticsSnapshot {
	updatedAt := ""
	if !s.probesAt.IsZero() {
		updatedAt = s.probesAt.UTC().Format(time.RFC3339Nano)
	}
	return DiagnosticsSnapshot{
		Checking:  s.checking,
		UpdatedAt: updatedAt,
		Probes:    append([]diagnostics.ProbeResult(nil), s.probes...),
	}
}

func (s *Service) queryLogsLocked(q LogQuery) LogPage {
	var warnings, errs int
	filtered := make([]logging.Entry, 0, len(s.entries))
	search := strings.ToLower(strings.TrimSpace(q.Search))
	level := q.Level
	if level == "" {
		level = "all"
	}
	for _, entry := range s.entries {
		switch entry.Level {
		case "warning":
			warnings++
		case "error":
			errs++
		}
		if level != "all" && entry.Level != level {
			continue
		}
		if search != "" && !matchesLogSearch(entry, search) {
			continue
		}
		filtered = append(filtered, entry)
	}
	total := len(filtered)
	offset := max(0, q.Offset)
	if offset >= total {
		return LogPage{Entries: []logging.Entry{}, Total: total, Warnings: warnings, Errors: errs}
	}
	limit := q.Limit
	if limit <= 0 {
		limit = total
	}
	end := min(total, offset+limit)
	return LogPage{
		Entries:  append([]logging.Entry(nil), filtered[offset:end]...),
		Total:    total,
		Warnings: warnings,
		Errors:   errs,
	}
}

func matchesLogSearch(entry logging.Entry, query string) bool {
	for _, field := range []string{entry.Message, entry.Component, entry.Level} {
		if strings.Contains(strings.ToLower(field), query) {
			return true
		}
	}
	return false
}

func (s *Service) addLog(level, component, message string) {
	clean := logging.Sanitize(message)
	s.mu.Lock()
	if s.nextID == 0 {
		s.nextID = 1
	}
	entry := logging.Entry{
		ID:        s.nextID,
		Timestamp: s.cfg.Now().UTC().Format(time.RFC3339Nano),
		Level:     level,
		Component: component,
		Message:   clean,
	}
	s.nextID++
	s.entries = append(s.entries, entry)
	if len(s.entries) > maxLogEntries {
		drop := len(s.entries) - maxLogEntries
		s.entries = append([]logging.Entry(nil), s.entries[drop:]...)
	}
	var warnings, errs int
	for _, e := range s.entries {
		if e.Level == "warning" {
			warnings++
		} else if e.Level == "error" {
			errs++
		}
	}
	s.seq++
	seq := s.seq
	sessionID := s.sessionID
	s.mu.Unlock()

	s.cfg.Log.Write("log", map[string]any{"level": level, "component": component, "message": clean})
	s.broadcast(EventVPNLog.Name(), VPNLogEvent{
		Seq:       seq,
		SessionID: sessionID,
		Entry:     &entry,
		Warnings:  warnings,
		Errors:    errs,
	})
}

func (s *Service) emitLogReset(sessionID uint64) {
	s.mu.Lock()
	s.seq++
	seq := s.seq
	s.mu.Unlock()
	s.broadcast(EventVPNLog.Name(), VPNLogEvent{
		Seq:       seq,
		SessionID: sessionID,
		Reset:     true,
	})
}

func (s *Service) emitVPNState(sessionID uint64) {
	s.mu.Lock()
	s.seq++
	ev := VPNStateEvent{
		Seq:       s.seq,
		SessionID: sessionID,
		Payload:   s.vpnPayloadLocked(),
	}
	s.mu.Unlock()
	s.broadcast(EventVPNState.Name(), ev)
	if s.cfg.OnStateChange != nil {
		s.cfg.OnStateChange()
	}
}

func (s *Service) emitTraffic(sessionID uint64, sample tunnel.TrafficSample) {
	s.mu.Lock()
	s.seq++
	ev := VPNTrafficEvent{
		Seq:       s.seq,
		SessionID: sessionID,
		Sample:    sample,
		Snapshot:  s.trafficLocked(),
	}
	s.mu.Unlock()
	s.broadcast(EventVPNTraffic.Name(), ev)
	if s.cfg.OnStateChange != nil {
		s.cfg.OnStateChange()
	}
}

func (s *Service) emitDiagnostics(sessionID uint64) {
	s.mu.Lock()
	s.seq++
	ev := VPNDiagnosticsEvent{
		Seq:       s.seq,
		SessionID: sessionID,
		Payload:   s.diagnosticsLocked(),
	}
	s.mu.Unlock()
	s.broadcast(EventVPNDiagnostics.Name(), ev)
}

func (s *Service) emitPreferences() {
	s.mu.Lock()
	s.seq++
	ev := PreferencesEvent{
		Seq:                 s.seq,
		Preferences:         s.prefsStateLocked(),
		HasStoredCredential: s.hasStoredCredential,
		CredentialError:     s.credentialError,
		LoginError:          s.loginError,
	}
	s.mu.Unlock()
	s.broadcast(EventAppPreferences.Name(), ev)
}

func (s *Service) emitCapabilities(ctx context.Context) {
	caps := s.resolveCapabilities(ctx)
	s.mu.Lock()
	s.seq++
	ev := CapabilitiesEvent{
		Seq:          s.seq,
		Capabilities: caps,
	}
	s.mu.Unlock()
	s.broadcast(EventAppCapabilities.Name(), ev)
}

func (s *Service) broadcast(name string, payload any) {
	if s.cfg.BroadcastOverride != nil {
		s.cfg.BroadcastOverride(name, payload)
		return
	}
	if s.cfg.DisableEvents {
		return
	}
	switch v := payload.(type) {
	case VPNStateEvent:
		_ = EventVPNState.Broadcast(v)
	case VPNTrafficEvent:
		_ = EventVPNTraffic.Broadcast(v)
	case VPNDiagnosticsEvent:
		_ = EventVPNDiagnostics.Broadcast(v)
	case VPNLogEvent:
		_ = EventVPNLog.Broadcast(v)
	case PreferencesEvent:
		_ = EventAppPreferences.Broadcast(v)
	case CapabilitiesEvent:
		_ = EventAppCapabilities.Broadcast(v)
	}
}

// ---- vpn.Reporter bridge scoped by sessionID ----

type sessionReporter struct {
	svc       *Service
	sessionID uint64
}

func (r *sessionReporter) StateChanged(state vpn.State, status, detail string) {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	if !s.stopping || state == vpn.StateIdle || state == vpn.StateRecoveryRequired || state == vpn.StateFailed {
		s.vpnState = state
		s.status = status
		s.detail = detail
	}
	if state == vpn.StateRecoveryRequired {
		s.recoveryRequired = true
	}
	s.mu.Unlock()
	s.emitVPNState(r.sessionID)
}

func (r *sessionReporter) Progress(message, component string, probes []diagnostics.ProbeResult) {
	s := r.svc
	diagUpdated := false
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	if component == "diagnostics" && probes != nil {
		if s.connected && !s.stopping {
			s.probes = probes
			s.probesAt = s.cfg.Now()
			s.checking = false
			diagUpdated = true
		}
	} else if !s.stopping && !s.connected {
		s.detail = message
	}
	s.mu.Unlock()

	s.addLog("info", component, message)
	if diagUpdated {
		s.emitDiagnostics(r.sessionID)
	} else {
		s.emitVPNState(r.sessionID)
	}
	fields := map[string]any{"message": message, "component": component}
	if component == "diagnostics" && probes != nil {
		fields["probes"] = probes
	}
	s.cfg.Log.Write("progress", fields)
}

func (r *sessionReporter) Connected(iface string, dns []string) {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	s.tunnelDNS = append([]string(nil), dns...)
	became := !s.connected && !s.stopping
	if !s.stopping {
		s.vpnState = vpn.StateConnected
		s.status = "已连接"
		s.connected = true
		s.connectedAt = s.cfg.Now()
		s.iface = iface
		s.detail = "IPv4 流量通过 VPN · " + iface
		s.checking = true
	}
	notify := became && s.prefs.NotifyOnConnect() && s.cfg.Notify != nil
	s.mu.Unlock()

	s.addLog("info", "app", "隧道已连接 · "+iface+" · IPv4")
	s.cfg.Log.Write("connected", map[string]any{"interface": iface, "dns": dns})
	s.emitVPNState(r.sessionID)
	s.emitDiagnostics(r.sessionID)
	if notify {
		s.cfg.Notify("Open TJ", "已连接同济校园网")
	}
}

func (r *sessionReporter) Reconnecting(seconds int) {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	s.uploadBPS, s.downloadBPS = 0, 0
	s.connected = false
	s.connectedAt = time.Time{}
	s.iface = ""
	s.tunnelDNS = nil
	s.cancelDiagnosticsLocked()
	s.probes = nil
	s.probesAt = time.Time{}
	if !s.stopping {
		s.vpnState = vpn.StateReconnecting
		s.status = "等待重连"
		s.detail = "连接中断，稍后重试"
	}
	s.mu.Unlock()

	s.addLog("warning", "app", "连接中断，稍后重试")
	s.cfg.Log.Write("reconnecting", map[string]any{"level": "warning", "seconds": seconds})
	s.emitVPNState(r.sessionID)
	s.emitDiagnostics(r.sessionID)
}

func (r *sessionReporter) Sleeping() {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	s.uploadBPS, s.downloadBPS = 0, 0
	s.connected = false
	s.connectedAt = time.Time{}
	s.iface = ""
	s.cancelDiagnosticsLocked()
	if !s.stopping {
		s.vpnState = vpn.StateSuspended
		s.status = "已暂停"
		s.detail = "唤醒电脑后自动连接"
	}
	s.mu.Unlock()

	s.addLog("info", "app", "系统睡眠，连接已暂停")
	s.cfg.Log.Write("sleeping", nil)
	s.emitVPNState(r.sessionID)
}

func (r *sessionReporter) Result(res vpn.Result) {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	s.uploadBPS, s.downloadBPS = 0, 0
	s.connected = false
	s.connectedAt = time.Time{}
	s.iface = ""
	status, detail := res.Summary()
	s.status = status
	s.detail = detail
	if res.Site != nil {
		s.gatewayReason = res.Site.GatewayReason
		s.recoveryRequired = res.Site.HostNetworkModified && !res.Site.NetworkRestored()
		s.restoreFailures = append([]string(nil), res.Site.NetworkRestoreFailures...)
		if res.Site.ConnectionError != "" {
			s.lastError = res.Site.ConnectionError
		}
	}
	if res.Error != "" {
		s.lastError = res.Error
	}
	s.mu.Unlock()

	if res.Site != nil && res.Site.GatewayReason != 0 {
		s.addLog("warning", "gateway", vpn.GatewayMessage(res.Site.GatewayReason))
	}
	if data, err := json.MarshalIndent(res, "", "  "); err == nil {
		s.addLog(res.Level(), "result", string(data))
	}
	s.cfg.Log.Write("result", map[string]any{"level": res.Level(), "result": res})
	s.emitVPNState(r.sessionID)
}

func (r *sessionReporter) Log(level, component, message string) {
	s := r.svc
	s.mu.Lock()
	match := s.sessionID == r.sessionID
	s.mu.Unlock()
	if !match {
		return
	}
	s.addLog(level, component, message)
}

func (r *sessionReporter) Traffic(sample tunnel.TrafficSample) {
	s := r.svc
	s.mu.Lock()
	if s.sessionID != r.sessionID {
		s.mu.Unlock()
		return
	}
	s.uploadBPS, s.downloadBPS = sample.UploadBPS, sample.DownloadBPS
	s.uploadBytes, s.downloadBytes = sample.UploadBytes, sample.DownloadBytes
	s.uploadHistory = appendHistory(s.uploadHistory, sample.UploadBPS)
	s.downHistory = appendHistory(s.downHistory, sample.DownloadBPS)
	s.mu.Unlock()
	s.emitTraffic(r.sessionID, sample)
}

func appendHistory(history []float64, value float64) []float64 {
	history = append(history, value)
	if len(history) > historyLength {
		history = append([]float64(nil), history[len(history)-historyLength:]...)
	}
	return history
}

func friendlyCredentialError(err error) string {
	if err == nil {
		return ""
	}
	raw := strings.TrimSpace(err.Error())
	lower := strings.ToLower(raw)
	switch {
	case strings.Contains(lower, "osstatus -128") ||
		strings.Contains(lower, "user canceled") ||
		strings.Contains(lower, "user cancelled"):
		return "已取消系统钥匙串访问，可在「账号」页重新输入或再次尝试连接"
	case strings.Contains(lower, "osstatus -25300") ||
		strings.Contains(lower, "itemnotfound") ||
		strings.Contains(lower, "not found"):
		return "未在系统钥匙串中找到已保存的密码，请在「账号」页重新输入"
	case strings.Contains(lower, "osstatus -25293") ||
		strings.Contains(lower, "authfailed") ||
		strings.Contains(lower, "denied"):
		return "系统钥匙串拒绝访问，请检查授权或在「账号」页重新输入密码"
	default:
		clean := strings.TrimPrefix(raw, "mygo: secrets: ")
		clean = strings.TrimPrefix(clean, "keychain: read: ")
		clean = strings.TrimPrefix(clean, "keychain: ")
		return "无法读取系统凭据：" + clean
	}
}
