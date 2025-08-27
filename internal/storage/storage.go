package storage

import (
	"bytes"
	"encoding/gob"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/boltdb/bolt"
)

type Storage interface {
	Save(target string, exp time.Duration) string
	Load(alias string) (string, bool)
	Contains(alias string) bool
}

type TargetDesc struct {
	Target    string
	ExpiresAt time.Time
}

func makeAlias(length int) string {
	const chars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = chars[time.Now().UnixNano()%int64(len(chars))]
	}
	return "/" + string(b)
}

// ===== Bolt DB Store =====
type Store struct {
	urls         *bolt.DB
	expiringTime time.Duration
	aliasLength  int
}

func NewStore(ttl time.Duration, length int, database string) (*Store, error) {
	db, err := bolt.Open(database, 0600, &bolt.Options{Timeout: 1 * time.Second})
	if err != nil {
		return nil, err
	}

	store := &Store{
		urls:         db,
		expiringTime: ttl,
		aliasLength:  length,
	}

	if err := store.urls.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists([]byte("urls"))
		return err
	}); err != nil {
		return nil, err
	}

	return store, nil
}

func (s *Store) Save(target string, exp time.Duration) string {
	var alias string
	desc := TargetDesc{
		Target:    target,
		ExpiresAt: time.Now().Add(exp),
	}

	if err := s.urls.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("urls"))
		if bucket == nil {
			return errors.New("no bucket `urls`")
		}

		for {
			alias = makeAlias(s.aliasLength)
			if bucket.Get([]byte(alias)) != nil {
				continue
			}

			var buffer bytes.Buffer
			encoder := gob.NewEncoder(&buffer)
			encoder.Encode(desc)
			return bucket.Put([]byte(alias), buffer.Bytes())
		}
	}); err != nil {
		return alias
	}

	return alias
}

func (s *Store) Load(alias string) (string, bool) {
	var desc TargetDesc

	if err := s.urls.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("urls"))
		if bucket == nil {
			return errors.New("no bucket `urls`")
		}

		value := bucket.Get([]byte(alias))
		if value == nil {
			return errors.New("alias not found: " + alias)
		}

		buffer := bytes.NewBuffer(value)
		return gob.NewDecoder(buffer).Decode(&desc)
	}); err != nil {
		return "", false
	}

	if s.expiringTime <= 0 || desc.ExpiresAt.After(time.Now()) {
		return desc.Target, true
	}

	if err := s.urls.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("urls"))
		if bucket == nil {
			return errors.New("no bucket `urls`")
		}
		return bucket.Delete([]byte(alias))
	}); err != nil {
		log.Println(err)
	}

	return desc.Target, false
}

func (s *Store) Contains(alias string) bool {
	_, ok := s.Load(alias)
	return ok
}

type MemoryStore struct {
	data         map[string]TargetDesc
	expiringTime time.Duration
	aliasLength  int
	mutex        sync.Mutex
}

func NewMemoryStore(ttl time.Duration, length int) *MemoryStore {
	return &MemoryStore{
		data:         make(map[string]TargetDesc),
		expiringTime: ttl,
		aliasLength:  length,
	}
}

func (m *MemoryStore) Save(target string, exp time.Duration) string {
	desc := TargetDesc{
		Target:    target,
		ExpiresAt: time.Now().Add(exp),
	}

	m.mutex.Lock()
	defer m.mutex.Unlock()

	var alias string
	for {
		alias = makeAlias(m.aliasLength)
		if _, ok := m.data[alias]; !ok {
			m.data[alias] = desc
			return alias
		}
	}
}

func (m *MemoryStore) Load(alias string) (string, bool) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	desc, ok := m.data[alias]

	if !ok {
		return "", false
	} else if ok && m.expiringTime > 0 && desc.ExpiresAt.Before(time.Now()) {
		delete(m.data, alias)
		return "", false
	} else {
		return desc.Target, true
	}
}

func (m *MemoryStore) Contains(alias string) bool {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	_, ok := m.data[alias]
	return ok
}
