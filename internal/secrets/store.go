// Package secrets stores stream keys in the operating system credential store.
package secrets

import (
	"errors"
	"maps"
	"slices"
	"sync"
)

// ErrNotFound is returned when no secret exists for an id.
var ErrNotFound = errors.New("secret not found")

// Store keeps one secret per id.
type Store interface {
	Get(id string) (string, error)
	Set(id, secret string) error
	Delete(id string) error // deleting a missing secret is not an error
}

// Lister is a Store that can name what it holds.
type Lister interface {
	List() ([]string, error)
}

// Memory is a non-persistent Store for tests.
type Memory struct {
	mu sync.Mutex
	m  map[string]string
}

// Get implements Store.
func (s *Memory) Get(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[id]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

// Set implements Store.
func (s *Memory) Set(id, secret string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]string{}
	}
	s.m[id] = secret
	return nil
}

// Delete implements Store.
func (s *Memory) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
	return nil
}

// List implements Lister.
func (s *Memory) List() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Sorted(maps.Keys(s.m)), nil
}
