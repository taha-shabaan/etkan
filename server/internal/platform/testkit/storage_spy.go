package testkit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/etkan/server/internal/shared/contracts/storage"
)

// ErrObjectNotFound is returned by StorageSpy when an object key does not exist.
var ErrObjectNotFound = errors.New("storage object not found")

type storedObject struct {
	purpose     storage.Purpose
	contentType string
	data        []byte
}

// StorageSpy implements storage.Client in memory for integration tests.
type StorageSpy struct {
	mu      sync.Mutex
	objects map[string]storedObject
}

// NewStorageSpy returns an empty StorageSpy.
func NewStorageSpy() *StorageSpy {
	return &StorageSpy{objects: make(map[string]storedObject)}
}

func keyFor(p storage.KeyParams) string {
	return fmt.Sprintf("%s/%s/%s/%s", p.TenantID.String(), p.EntityType, p.EntityID.String(), p.Filename)
}

func mapKey(purpose storage.Purpose, key string) string {
	return string(purpose) + ":" + key
}

func (s *StorageSpy) Upload(_ context.Context, input storage.UploadInput) (storage.UploadResult, error) {
	data, err := io.ReadAll(input.Body)
	if err != nil {
		return storage.UploadResult{}, err
	}
	k := keyFor(input.Key)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.objects[mapKey(input.Purpose, k)] = storedObject{
		purpose:     input.Purpose,
		contentType: input.ContentType,
		data:        data,
	}
	return storage.UploadResult{Key: k, URL: "memory://" + string(input.Purpose) + "/" + k}, nil
}

func (s *StorageSpy) PresignUpload(_ context.Context, input storage.PresignUploadInput) (storage.PresignUploadResult, error) {
	k := keyFor(input.Key)
	return storage.PresignUploadResult{
		URL:       "memory://presign-put/" + string(input.Purpose) + "/" + k,
		Key:       k,
		ExpiresAt: time.Now().UTC().Add(15 * time.Minute),
	}, nil
}

func (s *StorageSpy) PresignDownload(_ context.Context, input storage.PresignDownloadInput) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[mapKey(input.Purpose, input.Key)]; !ok {
		return "", ErrObjectNotFound
	}
	return "memory://presign-get/" + string(input.Purpose) + "/" + input.Key, nil
}

func (s *StorageSpy) PublicURL(purpose storage.Purpose, key string) string {
	return "memory://public/" + string(purpose) + "/" + key
}

func (s *StorageSpy) Delete(_ context.Context, purpose storage.Purpose, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, mapKey(purpose, key))
	return nil
}

func (s *StorageSpy) DeleteByPrefix(_ context.Context, purpose storage.Purpose, prefix string) error {
	fullPrefix := mapKey(purpose, prefix)
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.objects {
		if strings.HasPrefix(k, fullPrefix) {
			delete(s.objects, k)
		}
	}
	return nil
}

// Get returns raw uploaded bytes for assertions.
func (s *StorageSpy) Get(purpose storage.Purpose, key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	obj, ok := s.objects[mapKey(purpose, key)]
	if !ok {
		return nil, false
	}
	out := make([]byte, len(obj.data))
	copy(out, obj.data)
	return out, true
}
