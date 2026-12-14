// Package credentials stores the VPN password in the system credential store
// (macOS Keychain / Android Keystore via mygo.Secrets).
package credentials

import (
	"encoding/json"
	"errors"

	"github.com/egoist/mygo"
)

// Credentials is what the credential store keeps: the account and its password.
type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// String redacts the password so credentials are never printed to logs.
func (Credentials) String() string { return "Credentials(redacted)" }

// Store is the interface the app uses so tests can replace the system store.
type Store interface {
	Load() (Credentials, bool, error)
	Save(Credentials) error
	Delete() error
}

// LegacyService is the Keychain service used by earlier versions on macOS.
const LegacyService = "local.motionvpn.prototype.credentials"

// DefaultService is the service name passed to mygo.Secrets.
const DefaultService = LegacyService

const key = "credentials"

// Keychain stores credentials in mygo.Secrets under Service, optionally
// falling back to a one-time legacy reader.
type Keychain struct {
	Service    string
	LoadLegacy func() (Credentials, bool, error)
}

// NewKeychain returns a credential store. An empty service uses DefaultService.
func NewKeychain(service string, loadLegacy func() (Credentials, bool, error)) Keychain {
	if service == "" {
		service = DefaultService
	}
	return Keychain{Service: service, LoadLegacy: loadLegacy}
}

func (k Keychain) store() mygo.SecretsModule {
	return mygo.Secrets.Service(k.Service)
}

// Load reads the stored credentials, falling back once to LoadLegacy if no
// entry exists in mygo.Secrets yet.
func (k Keychain) Load() (Credentials, bool, error) {
	data, err := k.store().Get(key)
	if err == nil {
		var c Credentials
		if err := json.Unmarshal(data, &c); err != nil {
			return Credentials{}, false, err
		}
		return c, c.Username != "" && c.Password != "", nil
	}
	if !errors.Is(err, mygo.ErrSecretNotFound) {
		return Credentials{}, false, err
	}
	if k.LoadLegacy == nil {
		return Credentials{}, false, nil
	}
	legacy, found, lerr := k.LoadLegacy()
	if lerr != nil || !found || legacy.Username == "" || legacy.Password == "" {
		return Credentials{}, false, lerr
	}
	_ = k.Save(legacy)
	return legacy, true, nil
}

// Save stores the credentials.
func (k Keychain) Save(c Credentials) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return k.store().Set(key, data)
}

// Delete removes stored credentials. Deleting a missing item is not an error.
func (k Keychain) Delete() error {
	err := k.store().Delete(key)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil
	}
	return err
}
