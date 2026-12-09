package shares

import (
	"crypto/rand"
	"errors"
	"sync"
)

// ErrNotFound reports a document, link, or version that does not exist, or
// a document of another tenant.
var ErrNotFound = errors.New("not found")

// Doc is a stored document. OwnerEmail and Notes are internal: the owner's
// contact and reviewers' notes, never shown outside the tenant's staff.
type Doc struct {
	ID         string
	Tenant     string
	Title      string
	Body       string
	OwnerEmail string
	Notes      string
	Version    int
}

// Store holds documents, their earlier bodies, and share links.
type Store struct {
	mu      sync.Mutex
	docs    map[string]Doc
	history map[string][]string // document ID → body of every version, oldest first
	shares  map[string]string   // link token → document ID
}

// NewStore returns a store holding docs at version 1.
func NewStore(docs ...Doc) *Store {
	s := &Store{docs: map[string]Doc{}, history: map[string][]string{}, shares: map[string]string{}}
	for _, d := range docs {
		d.Version = 1
		s.docs[d.ID] = d
		s.history[d.ID] = []string{d.Body}
	}
	return s
}

// Doc returns tenant's document id; another tenant's is ErrNotFound.
func (s *Store) Doc(tenant, id string) (Doc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[id]
	if !ok || d.Tenant != tenant {
		return Doc{}, ErrNotFound
	}
	return d, nil
}

// DocByID returns document id of any tenant. It is for the storage provider,
// which acts across tenants.
func (s *Store) DocByID(id string) (Doc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[id]
	if !ok {
		return Doc{}, ErrNotFound
	}
	return d, nil
}

// Update replaces the body of document id as a new version.
func (s *Store) Update(id, body string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[id]
	if !ok {
		return ErrNotFound
	}
	s.history[id] = append(s.history[id], body)
	d.Body, d.Version = body, len(s.history[id])
	s.docs[id] = d
	return nil
}

// Share creates a link token for document id.
func (s *Store) Share(id string) string {
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shares[token] = id
	return token
}

// SharedDoc returns the document a link token points to.
func (s *Store) SharedDoc(token string) (Doc, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.shares[token]
	if !ok {
		return Doc{}, ErrNotFound
	}
	return s.docs[id], nil
}

// Restore makes the body of an earlier version current again.
func (s *Store) Restore(id string, version int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.docs[id]
	if !ok || version < 1 || version > len(s.history[id]) {
		return ErrNotFound
	}
	d.Body, d.Version = s.history[id][version-1], version
	s.docs[id] = d
	return nil
}
