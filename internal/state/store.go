package state

import (
	"encoding/json"
	"os"
	"sync"
	"time"
)

type Store struct {
	Path string
	mu   sync.Mutex
	Data map[string]int64  `json:"data"`
	Meta map[string]string `json:"meta"`
}

func Load(path string) (*Store, error) {
	s := &Store{Path: path, Data: map[string]int64{}, Meta: map[string]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		var legacy map[string]int64
		if err2 := json.Unmarshal(b, &legacy); err2 == nil {
			s.Data = legacy
		} else {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.Path, b, 0o644)
}

func (s *Store) Seen(fingerprint string, now time.Time, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ts, ok := s.Data[fingerprint]; ok {
		if ttl <= 0 || now.Sub(time.Unix(ts, 0)) <= ttl {
			return true
		}
	}
	s.Data[fingerprint] = now.Unix()
	return false
}

func (s *Store) Prune(now time.Time, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, ts := range s.Data {
		if now.Sub(time.Unix(ts, 0)) > ttl {
			delete(s.Data, k)
		}
	}
}

func (s *Store) Get(key string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	val, ok := s.Data[key]
	return val, ok
}

func (s *Store) Set(key string, val int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Data[key] = val
}

func (s *Store) GetMeta(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	val, ok := s.Meta[key]
	return val, ok
}

func (s *Store) SetMeta(key, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Meta[key] = val
}
