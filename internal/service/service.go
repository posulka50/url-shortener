package service

import (
	"context"
	"errors"
	"log"
	"math/rand"
	"time"

	"shortener/internal/model"
	"shortener/internal/repository"
)

var (
	ErrNotFound  = errors.New("link not found")
	ErrExpired   = errors.New("link expired")
	ErrCodeTaken = errors.New("short code already taken")
)

const (
	charset  = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	codeLen  = 7
	maxRetry = 5
)

type Service struct {
	pg         *repository.LinkRepo
	cache      *repository.CacheRepo
	baseURL    string
	defaultTTL time.Duration
}

func New(pg *repository.LinkRepo, cache *repository.CacheRepo, baseURL string, defaultTTLHours int) *Service {
	return &Service{
		pg:         pg,
		cache:      cache,
		baseURL:    baseURL,
		defaultTTL: time.Duration(defaultTTLHours) * time.Hour,
	}
}

func (s *Service) CreateLink(ctx context.Context, req *model.CreateLinkRequest) (*model.Link, error) {
	code := req.CustomCode
	if code != "" {
		existing, err := s.pg.GetByCode(ctx, code)
		if err != nil {
			return nil, err
		}
		if existing != nil {
			return nil, ErrCodeTaken
		}
	} else {
		var err error
		code, err = s.uniqueCode(ctx)
		if err != nil {
			return nil, err
		}
	}

	link := &model.Link{
		ShortCode:   code,
		OriginalURL: req.OriginalURL,
		ExpiresAt:   req.ExpiresAt,
		CreatedAt:   time.Now(),
	}

	if err := s.pg.Create(ctx, link); err != nil {
		return nil, err
	}

	link.ShortURL = s.baseURL + "/" + code

	if ttl := s.cacheTTL(link); ttl > 0 {
		if err := s.cache.Set(ctx, code, req.OriginalURL, ttl); err != nil {
			log.Printf("[service] WARN cache set %s: %v", code, err)
		}
	}

	return link, nil
}

func (s *Service) ResolveLink(ctx context.Context, code string) (string, error) {
	if url, ok := s.cache.Get(ctx, code); ok {
		return url, nil
	}

	link, err := s.pg.GetByCode(ctx, code)
	if err != nil {
		return "", err
	}
	if link == nil {
		return "", ErrNotFound
	}

	if link.ExpiresAt != nil && link.ExpiresAt.Before(time.Now()) {
		_ = s.pg.Delete(ctx, code)
		_ = s.cache.Delete(ctx, code)
		return "", ErrExpired
	}

	if ttl := s.cacheTTL(link); ttl > 0 {
		if err := s.cache.Set(ctx, code, link.OriginalURL, ttl); err != nil {
			log.Printf("[service] WARN cache set %s: %v", code, err)
		}
	}

	return link.OriginalURL, nil
}

func (s *Service) RecordClick(code, ip, userAgent string) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := s.pg.RecordClick(ctx, &model.Click{
			ShortCode: code,
			IP:        ip,
			UserAgent: userAgent,
		}); err != nil {
			log.Printf("[service] WARN record click %s: %v", code, err)
		}
	}()
}

func (s *Service) GetStats(ctx context.Context, code string) (*model.LinkStats, error) {
	stats, err := s.pg.GetStats(ctx, code)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		return nil, ErrNotFound
	}
	stats.ShortURL = s.baseURL + "/" + code
	return stats, nil
}

func (s *Service) DeleteLink(ctx context.Context, code string) error {
	link, err := s.pg.GetByCode(ctx, code)
	if err != nil {
		return err
	}
	if link == nil {
		return ErrNotFound
	}
	if err := s.pg.Delete(ctx, code); err != nil {
		return err
	}
	_ = s.cache.Delete(ctx, code)
	return nil
}

func (s *Service) StartExpiryWorker(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Minute)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				n, err := s.pg.DeleteExpired(ctx)
				if err != nil {
					log.Printf("[service] expiry worker: %v", err)
				} else if n > 0 {
					log.Printf("[service] cleaned up %d expired links", n)
				}
			case <-ctx.Done():
				return
			}
		}
	}()
}

func (s *Service) uniqueCode(ctx context.Context) (string, error) {
	for i := 0; i < maxRetry; i++ {
		code := generateCode(codeLen)
		existing, err := s.pg.GetByCode(ctx, code)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return code, nil
		}
	}
	return "", errors.New("failed to generate unique short code")
}

func (s *Service) cacheTTL(link *model.Link) time.Duration {
	if link.ExpiresAt != nil {
		if ttl := time.Until(*link.ExpiresAt); ttl > 0 {
			return ttl
		}
		return 0
	}
	return s.defaultTTL
}

func generateCode(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}
