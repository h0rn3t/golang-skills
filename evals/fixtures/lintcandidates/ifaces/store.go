// Package ifaces holds a constructor that returns its only implementation as
// an interface, and an interface with many methods.
package ifaces

import "errors"

// Store reads and writes records.
type Store interface {
	Get(id string) (string, error)
	Put(id, v string) error
}

type memStore struct{ m map[string]string }

func (s *memStore) Get(id string) (string, error) {
	v, ok := s.m[id]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}

func (s *memStore) Put(id, v string) error {
	s.m[id] = v
	return nil
}

// NewStore returns the in-memory store as the interface.
func NewStore() Store { return &memStore{m: map[string]string{}} }

// Concrete is the store a constructor returns as itself.
type Concrete struct{ m map[string]string }

// NewConcrete returns the concrete type.
func NewConcrete() *Concrete { return &Concrete{m: map[string]string{}} }

// Admin is a wide interface.
type Admin interface {
	A()
	B()
	C()
	D()
	E()
	F()
	G()
	H()
	I()
	J()
	K()
}
