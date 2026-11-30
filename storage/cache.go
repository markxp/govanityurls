package storage

import (
	"context"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
)

var _ Storage = (*inMemoryCache)(nil)

type inMemoryCache struct {
	cache *expirable.LRU[string, *RepoConfig]
	next  Storage
}

// NewInMemoryCache wraps next with an LRU read-through cache bounded by size
// entries and entry lifetime ttl. Both hits and missing lookups (nil configs) are
// cached; Set writes through to next before updating the cache, Delete evicts the
// entry after removing it from next, and Close purges cached entries before closing next.
func NewInMemoryCache(size int, ttl time.Duration, next Storage) Storage {
	cache := expirable.NewLRU[string, *RepoConfig](size, nil, ttl)
	return &inMemoryCache{
		cache: cache,
		next:  next,
	}
}

func (s *inMemoryCache) Get(ctx context.Context, path string) (*RepoConfig, error) {
	ctx, span := tracer.Start(ctx, "inMemoryCache.Get")
	defer span.End()

	if val, ok := s.cache.Get(path); ok {
		return val, nil
	}

	config, err := s.next.Get(ctx, path)
	if err != nil {
		return nil, err
	}

	// Cache the result, even if it is nil (negative caching).
	s.cache.Add(path, config)
	return config, nil
}

func (s *inMemoryCache) Set(ctx context.Context, path string, config *RepoConfig) error {
	ctx, span := tracer.Start(ctx, "inMemoryCache.Set")
	defer span.End()

	if err := s.next.Set(ctx, path, config); err != nil {
		return err
	}
	s.cache.Add(path, config)
	return nil
}

func (s *inMemoryCache) ListAll(ctx context.Context) ([]string, error) {
	ctx, span := tracer.Start(ctx, "inMemoryCache.ListAll")
	defer span.End()

	return s.next.ListAll(ctx)
}

func (s *inMemoryCache) Delete(ctx context.Context, path string) error {
	ctx, span := tracer.Start(ctx, "inMemoryCache.Delete")
	defer span.End()

	if err := s.next.Delete(ctx, path); err != nil {
		return err
	}
	s.cache.Remove(path)
	return nil
}

// Clear purges all entries from the in-memory cache.
func (s *inMemoryCache) Clear(ctx context.Context) {
	_, span := tracer.Start(ctx, "inMemoryCache.Clear")
	defer span.End()
	s.cache.Purge()
}

func (s *inMemoryCache) Close(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "inMemoryCache.Close")
	defer span.End()
	s.Clear(ctx)
	if s.next != nil {
		return s.next.Close(ctx)
	}
	return nil
}
