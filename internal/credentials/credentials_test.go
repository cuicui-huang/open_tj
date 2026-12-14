package credentials

import (
	"errors"
	"strings"
	"testing"
)

type memoryStore struct {
	cred  Credentials
	found bool
	err   error
}

func (m *memoryStore) Load() (Credentials, bool, error) {
	if m.err != nil {
		return Credentials{}, false, m.err
	}
	return m.cred, m.found, nil
}

func (m *memoryStore) Save(c Credentials) error {
	if m.err != nil {
		return m.err
	}
	m.cred = c
	m.found = true
	return nil
}

func (m *memoryStore) Delete() error {
	if m.err != nil {
		return m.err
	}
	m.cred = Credentials{}
	m.found = false
	return nil
}

func TestCredentialsRedaction(t *testing.T) {
	c := Credentials{Username: "u", Password: "super-secret-password"}
	if strings.Contains(c.String(), "super-secret-password") {
		t.Fatalf("String leaked secret: %q", c.String())
	}
}

func TestMemoryStoreLifecycle(t *testing.T) {
	var s Store = &memoryStore{}
	if _, found, err := s.Load(); err != nil || found {
		t.Fatalf("unexpected initial state: found=%v err=%v", found, err)
	}
	if err := s.Save(Credentials{Username: "2250001", Password: "pw"}); err != nil {
		t.Fatal(err)
	}
	got, found, err := s.Load()
	if err != nil || !found || got.Username != "2250001" || got.Password != "pw" {
		t.Fatalf("unexpected load: %+v found=%v err=%v", got, found, err)
	}
	if err := s.Delete(); err != nil {
		t.Fatal(err)
	}
	if _, found, err := s.Load(); err != nil || found {
		t.Fatalf("expected deleted state: found=%v err=%v", found, err)
	}
	s.(*memoryStore).err = errors.New("boom")
	if _, _, err := s.Load(); err == nil {
		t.Fatal("expected propagated error")
	}
}
