//go:build darwin

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/egoist/mygo"

	"open-tj.local/opentj/internal/app"
	"open-tj.local/opentj/internal/credentials"
	"open-tj.local/opentj/internal/diagnostics"
	"open-tj.local/opentj/internal/logging"
	"open-tj.local/opentj/internal/platform"
	"open-tj.local/opentj/internal/platform/darwin"
	"open-tj.local/opentj/internal/settings"
)

const backgroundCloseTitle = "Open TJ 会继续在菜单栏运行"

func handleHeadless(args []string) bool {
	if len(args) == 5 && args[1] == "--helper" {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		if err := darwin.RunHelper(ctx, args[2], args[3], args[4]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return true
	}
	if len(args) == 3 && args[1] == "--diagnose" {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		_ = json.NewEncoder(os.Stdout).Encode(diagnostics.ProbeSites(ctx, args[2]))
		return true
	}
	return false
}

func requestSingleInstanceLock() bool {
	return mygo.App.RequestSingleInstanceLock()
}

func newCredentialStore() credentials.Store {
	return credentials.NewKeychain(credentials.DefaultService, darwin.LegacyKeychain)
}

func createLogSink(logsDir string) *logging.Sink {
	return logging.NewSink(filepath.Join(logsDir, "connections-go.jsonl"))
}

func loadInitialPreferences(prefsPath string) (settings.Preferences, bool) {
	prefs := settings.Load(prefsPath)
	if _, err := os.Stat(prefsPath); os.IsNotExist(err) {
		legacy := darwin.LegacyDefaults("local.motionvpn.prototype")
		if legacy.Username != "" {
			prefs.Username = legacy.Username
		}
		prefs.Method = legacy.Method
		prefs.Remember = legacy.Remember
		prefs.Normalize()
		if prefs.Username != "" {
			return prefs, true
		}
	}
	return prefs, false
}

func runPostReadyMigration(string, credentials.Store, *app.Service) {}

func newPlatformTunnelProvider(_, _ func()) platform.TunnelProvider {
	return darwin.NewProvider("")
}

func platformCapabilities(context.Context) platform.Capabilities {
	return platform.Capabilities{
		Platform:                "darwin",
		SupportsOpenAtLogin:     true,
		SupportsTray:            true,
		SupportsWindowShortcuts: true,
		SupportsFileLogs:        true,
		SupportsSleepWake:       true,
		VpnAuthorized:           true,
		NotificationAuthorized:  true,
		NetworkAvailable:        true,
		CanOpenTunnel:           true,
	}
}

func platformSetOpenAtLogin(on bool) error {
	return mygo.App.SetOpenAtLogin(on)
}

func platformOpenAtLogin() bool {
	return mygo.App.OpenAtLogin()
}

func platformRequestVpnPermission(context.Context) (bool, error)          { return true, nil }
func platformRequestNotificationPermission(context.Context) (bool, error) { return true, nil }

type darwinTrayAdapter struct {
	svc *app.Service
}

func (a darwinTrayAdapter) State() darwin.TrayState {
	return darwin.TrayState{
		Connected:   a.svc.Connected(),
		Active:      a.svc.Active(),
		Stopping:    a.svc.Stopping(),
		DownloadBPS: a.svc.DownloadBPS(),
	}
}

func (a darwinTrayAdapter) OpenMain()   { a.svc.OpenMainWindow() }
func (a darwinTrayAdapter) Connect()    { a.svc.ConnectSaved() }
func (a darwinTrayAdapter) Disconnect() { _ = a.svc.Disconnect() }

func wirePlatformLifecycle(window *mygo.Window, svc *app.Service) func() {
	var (
		tray     *darwin.Tray
		quitting bool
	)

	mygo.App.OnWindowAllClosed(func() {
		// Keep running in the menu bar; quitting is explicit.
	})
	mygo.App.OnActivate(func(visible bool) {
		if !visible && window != nil {
			window.Show()
			window.Focus()
		}
	})
	mygo.App.OnSecondInstance(func([]string, string) {
		if window != nil {
			window.Show()
			window.Focus()
		}
	})
	mygo.App.OnBeforeQuit(func(event *mygo.QuitEvent) {
		if quitting {
			return
		}
		quitting = true
		if svc.Active() {
			event.PreventDefault()
			svc.RequestQuit(func() { mygo.App.Quit() })
		}
	})

	window.OnClose(func(event *mygo.CloseEvent) {
		if quitting {
			return
		}
		event.PreventDefault()
		window.Hide()
		if !svc.BackgroundCloseExplained() {
			svc.MarkBackgroundCloseExplained()
			go alreadyInMenuBar()
		}
	})

	t, err := darwin.NewTray(darwinTrayAdapter{svc: svc})
	if err != nil {
		log.Println("tray:", err)
	} else {
		tray = t
	}

	// Poll/refresh tray when VPN state/traffic emits via periodic hook or event wrapper.
	stopTraySync := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if tray != nil {
					tray.Refresh()
				}
			case <-stopTraySync:
				return
			}
		}
	}()

	mygo.Power.OnSuspend(svc.Sleep)
	mygo.Power.OnResume(svc.Wake)

	return func() {
		close(stopTraySync)
		if tray != nil {
			tray.Destroy()
		}
	}
}

func alreadyInMenuBar() {
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageInfo,
		Title:         backgroundCloseTitle,
		Message:       backgroundCloseTitle,
		Detail:        "关闭窗口不会断开 VPN。你可以从菜单栏查看状态、断开连接或重新打开窗口。选择“退出 Open TJ”会先断开并恢复网络。",
		Buttons:       []string{"继续在后台运行"},
		DefaultButton: 0,
	})
}
