package vault

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
)

// Secrets keeps repository passwords on this computer.
type Secrets interface {
	Get(name string) ([]byte, error)
	Put(name string, secret []byte) error
	Kind() string
}

var secretName = regexp.MustCompile(`^[a-z0-9-]{1,32}$`)

// ErrNoSecret means no password is stored under that name.
var ErrNoSecret = errors.New("no saved-copies key on this computer")

// HelperSecrets uses the compiled macOS Keychain helper (vault9.swift):
// one non-synchronising item per name, readable only while this Mac is
// unlocked. Secrets travel over standard input and output only.
type HelperSecrets struct{ Helper string }

func (h *HelperSecrets) Kind() string { return "keychain" }

func (h *HelperSecrets) Get(name string) ([]byte, error) {
	if !secretName.MatchString(name) {
		return nil, errors.New("invalid secret name")
	}
	out, err := exec.Command(h.Helper, "get", name).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 5 {
			return nil, ErrNoSecret
		}
		return nil, errors.New("keychain helper could not read the saved-copies key")
	}
	return bytes.TrimSpace(out), nil
}

func (h *HelperSecrets) Put(name string, secret []byte) error {
	if !secretName.MatchString(name) {
		return errors.New("invalid secret name")
	}
	c := exec.Command(h.Helper, "put", name)
	c.Stdin = bytes.NewReader(secret)
	if err := c.Run(); err != nil {
		return errors.New("keychain helper could not save the saved-copies key")
	}
	return nil
}

// FileSecrets keeps passwords in owner-only files. Evaluation hosts
// without a Keychain only (--insecure-file-store), like remote.FileStore.
type FileSecrets struct{ Dir string }

func (f *FileSecrets) Kind() string { return "insecure-file" }

func (f *FileSecrets) Get(name string) ([]byte, error) {
	if !secretName.MatchString(name) {
		return nil, errors.New("invalid secret name")
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, "secret-"+name))
	if os.IsNotExist(err) {
		return nil, ErrNoSecret
	}
	return bytes.TrimSpace(b), err
}

func (f *FileSecrets) Put(name string, secret []byte) error {
	if !secretName.MatchString(name) {
		return errors.New("invalid secret name")
	}
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	p := filepath.Join(f.Dir, "secret-"+name)
	if err := os.WriteFile(p+".tmp", secret, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// NewPassword returns a random 256-bit repository password.
func NewPassword() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return []byte(base64.RawURLEncoding.EncodeToString(b))
}

// Stored returns a Password function that reads name from s.
func Stored(s Secrets, name string) func() ([]byte, error) {
	return func() ([]byte, error) { return s.Get(name) }
}
