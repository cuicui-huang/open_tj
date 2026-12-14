//go:build android

package androidplugin

import (
	"context"
	"errors"

	"github.com/egoist/mygo"
)

type nativeBridge struct{}

// Default returns the live MyGo native plugin bridge on Android.
func Default() Bridge {
	return nativeBridge{}
}

func (nativeBridge) Available() bool {
	return mygo.Native(PluginID).Available()
}

func (nativeBridge) Status(ctx context.Context) (Status, error) {
	var out Status
	err := mygo.Native(PluginID).Call(ctx, "getStatus", nil, &out)
	return out, wrapPluginError(err)
}

func (nativeBridge) RequestNotificationPermission(ctx context.Context) (bool, error) {
	var out struct {
		Granted bool `json:"granted"`
	}
	err := mygo.Native(PluginID).Call(ctx, "requestNotificationPermission", nil, &out)
	return out.Granted, wrapPluginError(err)
}

func (nativeBridge) PrepareVPN(ctx context.Context) (bool, error) {
	var out struct {
		Granted bool `json:"granted"`
	}
	err := mygo.Native(PluginID).Call(ctx, "prepareVpn", nil, &out)
	return out.Granted, wrapPluginError(err)
}

func (nativeBridge) StartService(ctx context.Context, detail string) (NetworkEvent, error) {
	var out NetworkEvent
	err := mygo.Native(PluginID).Call(ctx, "startService", map[string]any{
		"detail": detail,
	}, &out)
	return out, wrapPluginError(err)
}

func (nativeBridge) ResolveHost(ctx context.Context, host string) (ResolveResult, error) {
	var out ResolveResult
	err := mygo.Native(PluginID).Call(ctx, "resolveHost", map[string]any{
		"host": host,
	}, &out)
	return out, wrapPluginError(err)
}

func (nativeBridge) ProtectSocket(ctx context.Context, fd int, expectedGeneration int64) error {
	err := mygo.Native(PluginID).Call(ctx, "protectSocket", map[string]any{
		"fd":                 fd,
		"expectedGeneration": expectedGeneration,
	}, nil)
	return wrapPluginError(err)
}

func (nativeBridge) EstablishTunnel(ctx context.Context, req TunnelRequest) (TunnelResult, error) {
	var out TunnelResult
	err := mygo.Native(PluginID).Call(ctx, "establishTunnel", req, &out)
	return out, wrapPluginError(err)
}

func (nativeBridge) UpdateNotification(ctx context.Context, title, detail string, connected bool) error {
	err := mygo.Native(PluginID).Call(ctx, "updateNotification", map[string]any{
		"title":     title,
		"detail":    detail,
		"connected": connected,
	}, nil)
	return wrapPluginError(err)
}

func (nativeBridge) StopService(ctx context.Context) error {
	err := mygo.Native(PluginID).Call(ctx, "stopService", nil, nil)
	return wrapPluginError(err)
}

func (nativeBridge) LoadLegacyAccount(ctx context.Context) (LegacyAccount, error) {
	var out LegacyAccount
	err := mygo.Native(PluginID).Call(ctx, "loadLegacyAccount", nil, &out)
	return out, wrapPluginError(err)
}

func (nativeBridge) ClearLegacyAccount(ctx context.Context) error {
	err := mygo.Native(PluginID).Call(ctx, "clearLegacyAccount", nil, nil)
	return wrapPluginError(err)
}

func (nativeBridge) Subscribe(handler EventHandler) func() {
	p := mygo.Native(PluginID)
	var offs []func()
	if handler.OnNetworkChanged != nil {
		offs = append(offs, p.On("networkChanged", func(raw []byte) {
			if ev, ok := UnmarshalEvent[NetworkEvent](raw); ok {
				handler.OnNetworkChanged(ev)
			}
		}))
	}
	if handler.OnRevoked != nil {
		offs = append(offs, p.On("revoked", func([]byte) {
			handler.OnRevoked()
		}))
	}
	if handler.OnDisconnectRequest != nil {
		offs = append(offs, p.On("disconnectRequested", func([]byte) {
			handler.OnDisconnectRequest()
		}))
	}
	if handler.OnServiceDestroyed != nil {
		offs = append(offs, p.On("serviceDestroyed", func([]byte) {
			handler.OnServiceDestroyed()
		}))
	}
	return func() {
		for _, off := range offs {
			if off != nil {
				off()
			}
		}
	}
}

func wrapPluginError(err error) error {
	if err == nil {
		return nil
	}
	var ne *mygo.NativeError
	if errors.As(err, &ne) {
		return &NativeError{Code: ne.Code, Message: ne.Message}
	}
	return err
}
