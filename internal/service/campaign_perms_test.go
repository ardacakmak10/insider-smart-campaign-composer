package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// D79: rol yok; duzenleme, karar, baslatma ve durdurma kampanyanin sahibinindir
// ("kampanyayi yazan onaylar ve baslatir", D64). Olusturma ve goruntuleme herkese aciktir.
func TestIsOwner(t *testing.T) {
	c := domain.Campaign{CreatedBy: 1}
	assert.True(t, isOwner(domain.User{ID: 1}, c))
	assert.False(t, isOwner(domain.User{ID: 2}, c))
}
