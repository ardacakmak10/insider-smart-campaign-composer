package repository_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
)

func TestWithdrawConsent_OnlyPendingRecipients(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	_, c := sending(t, gdb, 4)
	ds := repository.NewDeliveryStore(gdb)
	rows, _, err := ds.Claim(ctx, domain.ChannelSMS, t0, lease, 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	ok, err := ds.MarkSent(ctx, rows[0].ID, rows[0].ClaimID, "m1", t0)
	require.NoError(t, err)
	require.True(t, ok)
	var sentCustomer int64
	require.NoError(t, gdb.WithContext(ctx).Raw(`SELECT customer_id FROM deliveries WHERE id = $1`, rows[0].ID).Row().Scan(&sentCustomer))

	at := t0.Add(time.Minute)
	n, err := repository.NewDemoStore(gdb).WithdrawConsent(ctx, c.ID, 2, at)
	require.NoError(t, err)
	assert.Equal(t, 2, n)

	var consent bool
	require.NoError(t, gdb.WithContext(ctx).Raw(`SELECT sms_consent FROM customers WHERE id = $1`, sentCustomer).Row().Scan(&consent))
	assert.True(t, consent, "the customer of a sent row is not touched")

	var withdrawn int
	require.NoError(t, gdb.WithContext(ctx).Raw(`SELECT count(*) FROM customers c JOIN deliveries d ON d.customer_id = c.id
		WHERE d.campaign_id = $1 AND d.status = 'pending' AND NOT c.sms_consent AND c.consent_updated_at = $2`, c.ID, at).Row().Scan(&withdrawn))
	assert.Equal(t, 2, withdrawn, "the lowest customer ids of the pending rows")

	n, err = repository.NewDemoStore(gdb).WithdrawConsent(ctx, c.ID, 100, at)
	require.NoError(t, err)
	assert.Equal(t, 1, n, "only the one pending recipient with consent left")
}

func TestWithdrawConsent_ThenClaimSkips(t *testing.T) {
	ctx := context.Background()
	gdb := migratedDB(t)
	_, c := sending(t, gdb, 3)
	n, err := repository.NewDemoStore(gdb).WithdrawConsent(ctx, c.ID, 2, t0)
	require.NoError(t, err)
	require.Equal(t, 2, n)

	rows, skipped, err := repository.NewDeliveryStore(gdb).Claim(ctx, domain.ChannelSMS, t0, lease, 10)
	require.NoError(t, err)
	assert.Len(t, rows, 1)
	assert.Equal(t, 2, skipped)
	assert.Equal(t, map[string]int{domain.DeliveryInFlight: 1, domain.DeliverySkippedNoConsent: 2}, statusCounts(t, gdb, c.ID))
}
