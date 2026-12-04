// Package campaigns iki demo kampanyayi (bolum 16.1) gercek akisla kurar.
// seed paketinden ayridir: service seed'i import ettigi icin seed service'i
// import edemez.
package campaigns

import (
	"context"
	"fmt"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

type demo struct {
	owner    string
	brief    string
	channels []string
	// accept: brief'in anlasilmayan ifadelerinin onerileri kabul edilir.
	accept bool
}

var demos = []demo{
	{owner: "ayse@demo", brief: "normal", channels: []string{"sms", "email"}},
	{owner: "zeynep@demo", brief: "vip", channels: []string{"sms"}, accept: true},
}

// Seed kampanya tablosu bossa iki demo kampanyayi kurar: segment ve icerik
// uretilir, onaya gonderilir. Tabloda tek kampanya bile varsa dokunmaz ve 0
// doner. svc mock LLM ile kurulmalidir (fake.Demo): seed API'ye para harcamaz.
func Seed(ctx context.Context, svc *service.CampaignService, users repository.UserStore,
	store repository.CampaignStore) (int, error) {
	n, err := store.Count(ctx)
	if err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, d := range demos {
		if err := create(ctx, svc, users, d); err != nil {
			return 0, fmt.Errorf("demo kampanya %s: %w", d.brief, err)
		}
	}
	return len(demos), nil
}

func create(ctx context.Context, svc *service.CampaignService, users repository.UserStore, d demo) error {
	u, _, err := users.ByEmail(ctx, d.owner)
	if err != nil {
		return err
	}
	brief, err := briefText(d.brief)
	if err != nil {
		return err
	}
	c, err := svc.Create(ctx, u, service.CreateInput{Channels: d.channels, Brief: brief})
	if err != nil {
		return err
	}
	if c, err = svc.GenerateSegment(ctx, u, c.ID, c.Version); err != nil {
		return err
	}
	if d.accept {
		// Her kabul listeyi kisaltir; hep ilk oneri kabul edilir.
		for c.Unmapped != nil && string(c.Unmapped) != "[]" {
			if c, err = svc.AcceptSuggestion(ctx, u, c.ID, 0, c.Version); err != nil {
				return err
			}
		}
	}
	job, err := svc.PrepareContent(ctx, u, c.ID, c.Version)
	if err != nil {
		return err
	}
	if err := job.Run(ctx, func(service.ContentEvent) {}); err != nil {
		return err
	}
	view, err := svc.Get(ctx, c.ID)
	if err != nil {
		return err
	}
	c = view.Campaign
	if c, err = svc.Submit(ctx, u, c.ID, c.Version); err != nil {
		return err
	}
	if c.Status != domain.StatusPendingApproval {
		return fmt.Errorf("beklenmeyen durum %s", c.Status)
	}
	return nil
}

func briefText(id string) (string, error) {
	for _, b := range fake.DemoBriefs() {
		if b.ID == id {
			return b.Brief, nil
		}
	}
	return "", fmt.Errorf("ornek brief yok: %s", id)
}
