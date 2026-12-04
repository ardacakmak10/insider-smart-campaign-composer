package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

// TestPermissions_MatrixD21 is the D21 table, column by column.
func TestPermissions_MatrixD21(t *testing.T) {
	const owner, other = 1, 2
	editor := []string{domain.RoleEditor}
	approver := []string{domain.RoleApprover}
	lead := []string{domain.RoleEditor, domain.RoleApprover}
	c := domain.Campaign{CreatedBy: owner}

	type row struct{ create, edit, decide, start, stop bool }
	cases := map[string]struct {
		user domain.User
		want row
	}{
		"editor, owner":        {domain.User{ID: owner, Roles: editor}, row{true, true, false, false, true}},
		"editor, not owner":    {domain.User{ID: other, Roles: editor}, row{true, false, false, false, false}},
		"approver only":        {domain.User{ID: other, Roles: approver}, row{false, false, true, true, true}},
		"team lead, owner":     {domain.User{ID: owner, Roles: lead}, row{true, true, false, false, true}},
		"team lead, not owner": {domain.User{ID: other, Roles: lead}, row{true, false, true, true, true}},
	}
	for name, tc := range cases {
		got := row{canCreate(tc.user), canEdit(tc.user, c), canDecide(tc.user, c), canStart(tc.user, c), canStop(tc.user, c)}
		assert.Equal(t, tc.want, got, name)
	}
}
