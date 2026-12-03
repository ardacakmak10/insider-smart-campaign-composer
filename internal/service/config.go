// Package service, is mantigini tasir. Handler'lar yalnizca bu paketi cagirir;
// SQL yalnizca repository katmaninda olur.
package service

import "github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/config"

// PublicConfig, giris yapmamis istemcinin de gorebilecegi ayarlardir.
// Demo hesaplari plan 02'de, ornek brief'ler plan 04'te eklenir.
type PublicConfig struct {
	LLMMode string `json:"llm_mode"`
}

type ConfigService struct {
	cfg config.Config
}

func NewConfigService(c config.Config) *ConfigService {
	return &ConfigService{cfg: c}
}

func (s *ConfigService) Public() PublicConfig {
	return PublicConfig{LLMMode: string(s.cfg.LLM.Mode)}
}
