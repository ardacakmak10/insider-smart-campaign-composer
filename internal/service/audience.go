package service

import (
	"context"
	"slices"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// AudienceService dogrulanmis bir segmentin secili kanallardaki kitlesini
// hesaplar (D32, D37). as_of saatten gelir; yas loc'taki tarihe goredir.
type AudienceService struct {
	store repository.AudienceStore
	clk   clock.Clock
	loc   *time.Location
}

func NewAudienceService(store repository.AudienceStore, clk clock.Clock, loc *time.Location) *AudienceService {
	return &AudienceService{store: store, clk: clk, loc: loc}
}

// Count channels bos olamaz ve yalnizca bilinen kanallari icerebilir.
func (s *AudienceService) Count(ctx context.Context, v segment.Valid, channels []string) (domain.Audience, error) {
	if len(channels) == 0 {
		return domain.Audience{}, &ValidationError{Fields: map[string]string{"channels": "en az bir kanal secilmeli"}}
	}
	for _, ch := range channels {
		if !slices.Contains(domain.Channels(), ch) {
			return domain.Audience{}, &ValidationError{Fields: map[string]string{"channels": "gecersiz"}}
		}
	}

	asOf := s.clk.Now()
	counts, err := s.store.Count(ctx, segment.Compile(v, asOf, s.loc))
	if err != nil {
		return domain.Audience{}, err
	}
	aud := domain.Audience{AsOf: asOf, Channels: map[string]domain.ChannelCount{}}
	for _, ch := range channels {
		aud.Channels[ch] = counts[ch]
	}
	return aud, nil
}
