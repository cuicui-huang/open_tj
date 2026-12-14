// Command Open TJ is the cross-platform Tongji campus VPN client built with
// MyGo, Go shared business core, and React + Liquid Glass UI for macOS and Android.
package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/app"
	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/settings"
	"open-tj.local/opentj/internal/vpn"
)

//go:embed VERSION
var embeddedVersion string

func main() {
	if handleHeadless(os.Args) {
		return
	}
	if os.Getenv("MYGO_GENERATE") == "" {
		if !requestSingleInstanceLock() {
			return
		}
	}

	var (
		svc        *app.Service
		mainWindow *mygo.Window
		cleanup    func()
		prefsPath  string
		store      credentials.Store
	)

	cfg := buildServiceConfig(
		func() *mygo.Window { return mainWindow },
		func() *app.Service { return svc },
	)
	cfg.Version = strings.TrimSpace(embeddedVersion)

	// Load preferences synchronously only from local filesystem/defaults; native plugins
	// (Android Keystore / SharedPreferences) must wait until App.WhenReady / App.Run.
	if os.Getenv("MYGO_GENERATE") == "" {
		logsDir, err := mygo.App.Path(mygo.PathLogs)
		if err != nil {
			log.Fatal(err)
		}
		userData, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		prefsPath = filepath.Join(userData, "preferences.json")
		store = newCredentialStore()
		prefs, shouldSave := loadInitialPreferences(prefsPath)
		if shouldSave {
			_ = settings.Save(prefsPath, prefs)
		}

		cfg.Log = createLogSink(logsDir)
		cfg.Store = store
		cfg.Prefs = prefs
		cfg.SavePrefs = func(p settings.Preferences) error {
			return settings.Save(prefsPath, p)
		}
	}

	svc = app.New(cfg)
	mygo.BindAs("OpenTJ", svc.Bindings())

	mygo.App.WhenReady(func() {
		mainWindow = mygo.NewWindow(mygo.WindowOptions{
			Title:           "Open TJ",
			Width:           820,
			Height:          580,
			MinWidth:        420,
			MinHeight:       500,
			StateKey:        "main",
			TitleBarStyle:   mygo.TitleBarHidden,
			Vibrancy:        mygo.VibrancySidebar,
			BackgroundColor: "light-dark(#f5f5f7, #1c1c1e)",
			URL:             "/",
		})

		cleanup = wirePlatformLifecycle(mainWindow, svc)
		go func() {
			runPostReadyMigration(prefsPath, store, svc)
			svc.MaybeAutoConnect()
		}()
	})

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if cleanup != nil {
			cleanup()
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func buildServiceConfig(getWindow func() *mygo.Window, getService func() *app.Service) app.Config {
	provider := newPlatformTunnelProvider(
		func() {
			if svc := getService(); svc != nil {
				_ = svc.Disconnect()
			}
		},
		func() {
			if svc := getService(); svc != nil {
				svc.AddLog("error", "app", "系统已撤销 VPN 授权，连接已停止")
				_ = svc.Disconnect()
			}
		},
	)

	return app.Config{
		VPN: vpn.Config{
			Gateway:  vpn.DefaultGateway,
			Provider: provider,
		},
		GetCapabilities:               platformCapabilities,
		SetOpenAtLogin:                platformSetOpenAtLogin,
		OpenAtLogin:                   platformOpenAtLogin,
		RequestVpnPermission:          platformRequestVpnPermission,
		RequestNotificationPermission: platformRequestNotificationPermission,
		OpenMain: func() {
			if w := getWindow(); w != nil {
				w.Show()
				w.Focus()
			}
		},
		Quit: func() { mygo.App.Quit() },
	}
}

var _ credentials.Store
