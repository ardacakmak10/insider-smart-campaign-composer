// Package service, is mantigini tasir. Handler'lar yalnizca bu paketi cagirir;
// SQL yalnizca repository katmaninda olur.
package service

import (
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
)

// PublicConfig, giris yapmamis istemcinin de gorebilecegi ayarlardir.
// Demo hesaplari giris ekraninda listelenir (sifre yok). Ornek brief'ler iki
// modda da listelenir; gercek API modunda yalnizca hazir metindir (D35).
type PublicConfig struct {
	LLMMode      string         `json:"llm_mode"`
	DemoAccounts []seed.Account `json:"demo_accounts"`
	// DemoPasswordIsDefault: demo hesaplari varsayilan sifreyi mi kullaniyor.
	// Giris ekrani sifreyi yalnizca o zaman gosterir; sifrenin kendisi buradan gecmez.
	DemoPasswordIsDefault bool             `json:"demo_password_is_default"`
	DemoBriefs            []fake.DemoBrief `json:"demo_briefs"`
}

type ConfigService struct {
	cfg config.Config
}

func NewConfigService(c config.Config) *ConfigService {
	return &ConfigService{cfg: c}
}

func (s *ConfigService) Public() PublicConfig {
	return PublicConfig{
		LLMMode:               string(s.cfg.LLM.Mode),
		DemoAccounts:          seed.DemoAccounts(),
		DemoPasswordIsDefault: s.cfg.Seed.DemoPassword == config.DefaultDemoPassword,
		DemoBriefs:            fake.DemoBriefs(),
	}
}
