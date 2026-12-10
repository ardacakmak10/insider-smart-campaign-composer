package campaigns_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed/campaigns"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

type env struct {
	gdb     *gorm.DB
	seeder  seed.Seeder
	svc     *service.CampaignService
	users   repository.UserStore
	store   repository.CampaignStore
	clk     *clock.Fake
	context context.Context
}

func newEnv(t *testing.T) *env {
	t.Helper()
	url, gdb := dbtest.New(t)
	dbtest.Migrate(t, url)
	clk := clock.NewFake(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	client := fake.Demo(0)
	store := repository.NewCampaignStore(gdb)
	svc := service.NewCampaignService(store,
		service.NewAudienceService(repository.NewAudienceStore(gdb), clk, time.UTC),
		service.NewSegmentGenerator(client, clk), service.NewContentGenerator(client, clk), clk,
		slog.New(slog.NewJSONHandler(io.Discard, nil)))
	return &env{
		gdb:     gdb,
		seeder:  seed.Seeder{Store: repository.NewSeedStore(gdb), Clock: clk, DemoPassword: "demo1234", Customers: seed.DefaultCustomers},
		svc:     svc,
		users:   repository.NewUserStore(gdb),
		store:   store,
		clk:     clk,
		context: context.Background(),
	}
}

func (e *env) seedUsers(t *testing.T, reset bool) {
	t.Helper()
	_, err := e.seeder.Run(e.context, reset)
	require.NoError(t, err)
}

func (e *env) demo(t *testing.T) int {
	t.Helper()
	n, err := campaigns.Seed(e.context, e.svc, e.users, e.store)
	require.NoError(t, err)
	return n
}

func (e *env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	require.NoError(t, e.gdb.WithContext(e.context).Raw("SELECT count(*) FROM "+table).Row().Scan(&n))
	return n
}

func TestSeed_TwoPendingWithAttempts(t *testing.T) {
	e := newEnv(t)
	e.seedUsers(t, false)
	assert.Equal(t, 2, e.demo(t))

	list, err := e.store.List(e.context, "")
	require.NoError(t, err)
	require.Len(t, list, 2)
	owners := map[string]bool{}
	for _, c := range list {
		assert.Equal(t, domain.StatusPendingApproval, c.Status)
		assert.JSONEq(t, `[]`, string(c.Unmapped))
		assert.True(t, c.HasContent())
		assert.False(t, c.ContentStale)
		u, _, err := e.users.ByEmail(e.context, "ayse@demo")
		require.NoError(t, err)
		owners[map[bool]string{true: "ayse", false: "other"}[c.CreatedBy == u.ID]] = true
		n, err := e.store.CountGenerations(e.context, c.ID)
		require.NoError(t, err)
		assert.Positive(t, n)
	}
	assert.Equal(t, map[string]bool{"ayse": true}, owners, "both demo campaigns belong to the one account")
}

func TestSeed_SkipsWhenAnyCampaignExists(t *testing.T) {
	e := newEnv(t)
	e.seedUsers(t, false)
	require.Equal(t, 2, e.demo(t))
	assert.Equal(t, 0, e.demo(t))
	assert.Equal(t, 2, e.count(t, "campaigns"))
}

// The users and the customers are already there (an older database): the
// seed skips them and still adds the campaigns.
func TestSeed_UsersExistButNoCampaigns_AddsCampaigns(t *testing.T) {
	e := newEnv(t)
	e.seedUsers(t, false)
	sum, err := e.seeder.Run(e.context, false)
	require.NoError(t, err)
	require.True(t, sum.Skipped)
	assert.Equal(t, 2, e.demo(t))
}

func TestSeed_ResetClearsCampaigns(t *testing.T) {
	e := newEnv(t)
	e.seedUsers(t, false)
	e.demo(t)
	err := e.gdb.WithContext(e.context).Exec(`UPDATE channel_status SET rescheduled_count = 5, paused_until = '2026-12-01T09:00:00Z'`).Error
	require.NoError(t, err)
	e.seedUsers(t, true)
	var dirty int
	require.NoError(t, e.gdb.WithContext(e.context).Raw(
		`SELECT count(*) FROM channel_status WHERE rescheduled_count <> 0 OR paused_until IS NOT NULL`).Row().Scan(&dirty))
	assert.Equal(t, 0, dirty, "reset kanal sayaclarini sifirlar")
	for _, table := range []string{"campaigns", "campaign_events", "llm_generations", "deliveries"} {
		assert.Equal(t, 0, e.count(t, table), table)
	}
	assert.Equal(t, 2, e.demo(t))
}
