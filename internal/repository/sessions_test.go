package repository_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

func hash(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

func TestSessionStore_UserByTokenHonorsExpiry(t *testing.T) {
	pool := migratedDB(t)
	uid := insertUser(t, pool, "ayse@demo", domain.RoleEditor)
	s := repository.NewSessionStore(pool)
	ctx := context.Background()
	require.NoError(t, s.Create(ctx, uid, hash(1), t0.Add(time.Hour), t0))

	u, err := s.UserByToken(ctx, hash(1), t0)
	require.NoError(t, err)
	assert.Equal(t, uid, u.ID)
	assert.Equal(t, []string{"editor"}, u.Roles)

	_, err = s.UserByToken(ctx, hash(1), t0.Add(2*time.Hour))
	assert.ErrorIs(t, err, repository.ErrNotFound, "suresi dolmus oturum bulunmamali")

	_, err = s.UserByToken(ctx, hash(9), t0)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestSessionStore_DeleteRemovesOnlyThatSession(t *testing.T) {
	pool := migratedDB(t)
	uid := insertUser(t, pool, "ayse@demo", domain.RoleEditor)
	s := repository.NewSessionStore(pool)
	ctx := context.Background()
	require.NoError(t, s.Create(ctx, uid, hash(1), t0.Add(time.Hour), t0))
	require.NoError(t, s.Create(ctx, uid, hash(2), t0.Add(time.Hour), t0))

	require.NoError(t, s.Delete(ctx, hash(1)))

	_, err := s.UserByToken(ctx, hash(1), t0)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = s.UserByToken(ctx, hash(2), t0)
	assert.NoError(t, err, "ayni kullanicinin diger oturumu etkilenmemeli")
}

func TestSessionStore_DeleteExpiredKeepsLiveSession(t *testing.T) {
	pool := migratedDB(t)
	uid := insertUser(t, pool, "ayse@demo", domain.RoleEditor)
	s := repository.NewSessionStore(pool)
	ctx := context.Background()
	require.NoError(t, s.Create(ctx, uid, hash(1), t0.Add(time.Hour), t0))

	require.NoError(t, s.DeleteExpired(ctx, hash(1), t0), "henuz dolmamis oturum silinmemeli")
	_, err := s.UserByToken(ctx, hash(1), t0)
	require.NoError(t, err)

	require.NoError(t, s.DeleteExpired(ctx, hash(1), t0.Add(2*time.Hour)))
	var n int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM sessions`).Scan(&n))
	assert.Zero(t, n)
}
