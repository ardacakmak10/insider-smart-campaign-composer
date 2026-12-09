package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db/dbtest"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/seed"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

func TestAudienceService_OnlySelectedChannels(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	clk := clock.NewFake(now)
	_, err := seed.Seeder{Store: repository.NewSeedStore(pool), Clock: clk, DemoPassword: "test-pass", Customers: 300}.
		Run(context.Background(), false)
	require.NoError(t, err)

	loc, err := time.LoadLocation("Europe/Istanbul")
	require.NoError(t, err)
	svc := service.NewAudienceService(repository.NewAudienceStore(pool), clk, loc)
	v, errs := segment.Parse([]byte(`{"conditions":[{"kind":"attribute","field":"age","op":"gte","value":18}]}`))
	require.Empty(t, errs)

	aud, err := svc.Count(context.Background(), v, []string{"sms"})
	require.NoError(t, err)
	assert.Equal(t, now, aud.AsOf)
	require.Len(t, aud.Channels, 1)
	sms := aud.Channels["sms"]
	assert.Positive(t, sms.Eligible)
	assert.Positive(t, sms.ExcludedNoConsent)
	assert.Equal(t, 300, sms.Eligible+sms.ExcludedNoConsent, "seed'deki herkes 18 yasindan buyuk")

	assert.Equal(t, []string{"tr", "en"}, aud.Languages, "seed has tr and en speakers")
	assert.Equal(t, sms.Eligible, sms.ByLanguage["tr"]+sms.ByLanguage["en"])

	aud, err = svc.Count(context.Background(), v, []string{"email", "sms"})
	require.NoError(t, err)
	assert.Len(t, aud.Channels, 2)

	en, errs := segment.Parse([]byte(`{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"en"}]}`))
	require.Empty(t, errs)
	aud, err = svc.Count(context.Background(), en, []string{"sms"})
	require.NoError(t, err)
	assert.Equal(t, []string{"en"}, aud.Languages)

	none, errs := segment.Parse([]byte(`{"conditions":[{"kind":"attribute","field":"age","op":"gte","value":99}]}`))
	require.Empty(t, errs)
	aud, err = svc.Count(context.Background(), none, []string{"sms"})
	require.NoError(t, err)
	assert.Equal(t, []string{"tr"}, aud.Languages, "empty audience needs tr")

	for _, chans := range [][]string{{"fax"}, {"sms", "fax"}, {}, nil} {
		_, err = svc.Count(context.Background(), v, chans)
		var ve *service.ValidationError
		require.True(t, errors.As(err, &ve), "%v -> %v", chans, err)
		assert.Contains(t, ve.Fields, "channels")
		assert.True(t, errors.Is(err, service.ErrValidation))
	}
}

func TestAudienceService_RejectsZeroSegment(t *testing.T) {
	url, pool := dbtest.New(t)
	require.NoError(t, db.MigrateUp(url, migrations.FS))
	svc := service.NewAudienceService(repository.NewAudienceStore(pool), clock.NewFake(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)), nil)

	_, err := svc.Count(context.Background(), segment.Valid{}, []string{"sms"})
	var ve *service.ValidationError
	require.True(t, errors.As(err, &ve), "%v", err)
	assert.Contains(t, ve.Fields, "segment")
}

func TestAudienceService_PlaceholderLengths_ZeroSegment(t *testing.T) {
	svc := service.NewAudienceService(nil, clock.NewFake(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)), time.UTC)
	_, err := svc.PlaceholderLengths(context.Background(), segment.Valid{})
	var ve *service.ValidationError
	require.ErrorAs(t, err, &ve)
	assert.Contains(t, ve.Fields, "segment")
}
