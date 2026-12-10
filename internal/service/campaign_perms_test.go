package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// D79: rol yok. Herkes olusturur; duzenleme, karar, baslatma ve durdurma
// kampanyanin sahibinindir ("kampanyayi yazan onaylar ve baslatir", D64).
func TestPermissions_OwnerDecides(t *testing.T) {
	const owner, other = 1, 2
	c := domain.Campaign{CreatedBy: owner}

	type row struct{ create, edit, decide, start, stop bool }
	cases := map[string]struct {
		user domain.User
		want row
	}{
		"owner":     {domain.User{ID: owner}, row{true, true, true, true, true}},
		"not owner": {domain.User{ID: other}, row{true, false, false, false, false}},
	}
	for name, tc := range cases {
		got := row{canCreate(tc.user), canEdit(tc.user, c), canDecide(tc.user, c), canStart(tc.user, c), canStop(tc.user, c)}
		assert.Equal(t, tc.want, got, name)
	}
}
