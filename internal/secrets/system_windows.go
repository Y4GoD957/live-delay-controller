package secrets

import (
	"errors"
	"fmt"
	"strings"

	"github.com/danieljoos/wincred"
)

const targetPrefix = "LiveDelayController/"

type credentialManager struct{}

// System returns the Windows Credential Manager store.
func System() (Store, error) {
	return credentialManager{}, nil
}

func (credentialManager) Get(id string) (string, error) {
	c, err := wincred.GetGenericCredential(targetPrefix + id)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read credential: %w", err)
	}
	return string(c.CredentialBlob), nil
}

func (credentialManager) Set(id, secret string) error {
	c := wincred.NewGenericCredential(targetPrefix + id)
	c.CredentialBlob = []byte(secret)
	c.Persist = wincred.PersistLocalMachine // this user, this computer
	if err := c.Write(); err != nil {
		return fmt.Errorf("write credential: %w", err)
	}
	return nil
}

func (credentialManager) Delete(id string) error {
	c, err := wincred.GetGenericCredential(targetPrefix + id)
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read credential: %w", err)
	}
	if err := c.Delete(); err != nil {
		return fmt.Errorf("delete credential: %w", err)
	}
	return nil
}

// List implements Lister: the ids of every entry under the application's name.
func (credentialManager) List() ([]string, error) {
	all, err := wincred.List()
	if errors.Is(err, wincred.ErrElementNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list credentials: %w", err)
	}
	var ids []string
	for _, c := range all {
		if id, ok := strings.CutPrefix(c.TargetName, targetPrefix); ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
