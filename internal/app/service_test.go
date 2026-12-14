package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/protocol"
	"open-tj.local/opentj/internal/settings"
	"open-tj.local/opentj/internal/vpn"
)

type fakeStore struct {
	mu    sync.Mutex
	cred  credentials.Credentials
	found bool
	loads atomic.Int32
	err   error
}

func (s *fakeStore) Load() (credentials.Credentials, bool, error) {
	s.loads.Add(1)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return credentials.Credentials{}, false, s.err
	}
	return s.cred, s.found, nil
}
func (s *fakeStore) Save(c credentials.Credentials) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cred = c
	s.found = true
	return nil
}
func (s *fakeStore) Delete() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cred = credentials.Credentials{}
	s.found = false
	return nil
}

type fakeRunner struct {
	runFn func(context.Context, protocol.Credentials, vpn.Reporter)
}

func (r *fakeRunner) Run(ctx context.Context, cred protocol.Credentials) {
	r.runFn(ctx, cred, nil)
}
func (r *fakeRunner) Sleep() {}
func (r *fakeRunner) Wake()  {}

func TestColdStartAutoConnectLoadsCredentialsLazily(t *testing.T) {
	store := &fakeStore{
		cred:  credentials.Credentials{Username: "2250001", Password: "secret-password"},
		found: true,
	}
	started := make(chan protocol.Credentials, 1)
	svc := New(Config{
		Store: store,
		Prefs: settings.Preferences{
			Username:    "2250001",
			Method:      "LDAP3",
			Remember:    true,
			AutoConnect: true,
		},
		GetCapabilities: func(context.Context) platform.Capabilities {
			return platform.Capabilities{Platform: "darwin", CanOpenTunnel: true}
		},
		NewRunner: func(_ vpn.Config, rep vpn.Reporter) Runner {
			return &fakeRunner{runFn: func(ctx context.Context, cred protocol.Credentials, _ vpn.Reporter) {
				started <- cred
				<-ctx.Done()
			}}
		},
		DisableEvents: true,
	})

	// Launch must not touch keychain until MaybeAutoConnect or Connect.
	if store.loads.Load() != 0 {
		t.Fatalf("expected 0 store loads at construction, got %d", store.loads.Load())
	}
	svc.MaybeAutoConnect()
	select {
	case got := <-started:
		if got.Username != "2250001" || got.Password != "secret-password" {
			t.Fatalf("unexpected credentials: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("MaybeAutoConnect did not start connection on cold start")
	}
	if store.loads.Load() != 1 {
		t.Fatalf("expected exactly 1 lazy store load, got %d", store.loads.Load())
	}

	// Snapshot JSON must never leak the password.
	snap := svc.GetSnapshot(context.Background())
	raw, _ := json.Marshal(snap)
	if strings.Contains(string(raw), "secret-password") {
		t.Fatalf("snapshot leaked password: %s", raw)
	}

	// Account modification must be blocked while active.
	newUser := "other"
	if _, err := svc.UpdatePreferences(PreferencesRequest{Username: &newUser}); err == nil {
		t.Fatal("expected error modifying username while connected/active")
	}
	if err := svc.ForgetCredentials(); err == nil {
		t.Fatal("expected error forgetting credentials while active")
	}

	_ = svc.Disconnect()
	deadline := time.Now().Add(time.Second)
	for svc.Active() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if svc.Active() {
		t.Fatal("session stayed active after Disconnect")
	}
}

func TestStaleDiagnosticsRejectedAfterDisconnect(t *testing.T) {
	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})
	svc := New(Config{
		GetCapabilities: func(context.Context) platform.Capabilities {
			return platform.Capabilities{Platform: "android", CanOpenTunnel: true}
		},
		NewRunner: func(_ vpn.Config, rep vpn.Reporter) Runner {
			return &fakeRunner{runFn: func(ctx context.Context, _ protocol.Credentials, _ vpn.Reporter) {
				rep.Connected("tun0", []string{"10.0.0.1"})
				<-ctx.Done()
			}}
		},
		ProbeFn: func(ctx context.Context, _ string) []diagnostics.ProbeResult {
			select {
			case probeStarted <- struct{}{}:
			default:
			}
			<-releaseProbe
			return []diagnostics.ProbeResult{{Label: "校园网关", Status: 200}}
		},
		DisableEvents: true,
	})

	if err := svc.Connect(context.Background(), ConnectRequest{
		Username: "u", Password: "p", Method: "LDAP3",
	}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for !svc.Connected() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := svc.RefreshDiagnostics(); err != nil {
		t.Fatal(err)
	}
	<-probeStarted
	_ = svc.Disconnect()
	close(releaseProbe)
	time.Sleep(30 * time.Millisecond)

	snap := svc.GetSnapshot(context.Background())
	if len(snap.Diagnostics.Probes) != 0 {
		t.Fatalf("stale diagnostics leaked into disconnected snapshot: %+v", snap.Diagnostics)
	}
}

func TestLogFilteringAndForgetCredentials(t *testing.T) {
	store := &fakeStore{cred: credentials.Credentials{Username: "u", Password: "p"}, found: true}
	svc := New(Config{
		Store: store,
		Prefs: settings.Preferences{Username: "u", Remember: true},
		GetCapabilities: func(context.Context) platform.Capabilities {
			return platform.Capabilities{Platform: "darwin", CanOpenTunnel: true}
		},
		DisableEvents: true,
	})

	svc.AddLog("info", "app", "connected with pwd=topsecret")
	svc.AddLog("warning", "network", "slow dns")
	svc.AddLog("error", "gateway", "gateway rejected")

	page := svc.GetLogs(LogQuery{Level: "warning"})
	if page.Total != 1 || page.Warnings != 1 || page.Errors != 1 {
		t.Fatalf("unexpected log page: %+v", page)
	}
	searchPage := svc.GetLogs(LogQuery{Search: "topsecret"})
	if searchPage.Total != 0 {
		t.Fatalf("sanitized secret still matched search: %+v", searchPage)
	}
	if err := svc.ForgetCredentials(); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := store.Load(); found {
		t.Fatal("store was not cleared by ForgetCredentials")
	}
	if err := svc.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetLogs(LogQuery{}); got.Total != 0 {
		t.Fatalf("logs not cleared: %+v", got)
	}
	var _ = errors.New
}

func TestApplyMigratedPreferencesSavesAndBroadcasts(t *testing.T) {
	var saved settings.Preferences
	var emitted []string
	svc := New(Config{
		GetCapabilities: func(context.Context) platform.Capabilities {
			return platform.Capabilities{Platform: "android", CanOpenTunnel: true}
		},
		SavePrefs: func(p settings.Preferences) error {
			saved = p
			return nil
		},
		BroadcastOverride: func(name string, _ any) {
			emitted = append(emitted, name)
		},
	})

	svc.ApplyMigratedPreferences(settings.Preferences{
		Username:    "2350001",
		Method:      "LDAP2",
		Remember:    true,
		AutoConnect: true,
	}, true)

	snap := svc.GetSnapshot(context.Background())
	if snap.FirstLaunch || snap.Preferences.Username != "2350001" || snap.Preferences.Method != "LDAP2" || !snap.HasStoredCredential {
		t.Fatalf("migrated preferences not applied to snapshot: %+v", snap)
	}
	if saved.Username != "2350001" || saved.Method != "LDAP2" || !saved.AutoConnect {
		t.Fatalf("migrated preferences were not persisted: %+v", saved)
	}
	if len(emitted) != 1 || emitted[0] != EventAppPreferences.Name() {
		t.Fatalf("expected app:preferences broadcast, got %v", emitted)
	}
}

func TestFriendlyCredentialError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"canceled", errors.New("mygo: secrets: keychain: read: User canceled the operation. (OSStatus -128)"), "已取消系统钥匙串访问"},
		{"notfound", errors.New("mygo: secrets: keychain: read: errSecItemNotFound (-25300)"), "未在系统钥匙串中找到"},
		{"denied", errors.New("mygo: secrets: permission denied"), "拒绝访问"},
		{"other", errors.New("mygo: secrets: keychain: read: unexpected decode failure"), "无法读取系统凭据：unexpected decode failure"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := friendlyCredentialError(tc.err)
			if tc.want == "" && got != "" {
				t.Fatalf("expected empty string, got %q", got)
			}
			if tc.want != "" && !strings.Contains(got, tc.want) {
				t.Fatalf("expected %q to contain %q", got, tc.want)
			}
		})
	}
}
