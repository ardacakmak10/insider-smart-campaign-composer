package repository_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

func TestUserStore_ByEmail(t *testing.T) {
	pool := migratedDB(t)
	id := insertUser(t, pool, "zeynep@demo")
	users := repository.NewUserStore(pool)

	u, hash, err := users.ByEmail(context.Background(), "zeynep@demo")
	require.NoError(t, err)
	assert.Equal(t, id, u.ID)
	assert.Equal(t, "zeynep@demo", u.Email)
	assert.Equal(t, "hash-zeynep@demo", hash)

	_, _, err = users.ByEmail(context.Background(), "yok@demo")
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestUserStore_ByID(t *testing.T) {
	pool := migratedDB(t)
	id := insertUser(t, pool, "ayse@demo")
	users := repository.NewUserStore(pool)

	u, err := users.ByID(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, "ayse@demo", u.Email)

	_, err = users.ByID(context.Background(), id+1000)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}
