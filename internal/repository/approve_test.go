package repository_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/repository"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
)

// addCustomer inserts a Turkish-language customer with the given name, city and consents.
func addCustomer(t *testing.T, pool *pgxpool.Pool, first, city string, sms, email bool) int64 {
	t.Helper()
	id := nextCustomerID
	nextCustomerID++
	_, err := pool.Exec(context.Background(),
		`INSERT INTO customers (id, first_name, last_name, email, phone, city, birth_date, language,
		                        created_at, sms_consent, email_consent, consent_updated_at)
		 VALUES ($1, $2, 'Musteri', $3, $4, $5, '1990-01-01', 'tr', $6, $7, $8, $6)`,
		id, first, fmt.Sprintf("c%d@example.com", id), fmt.Sprintf("+90533%07d", id), city, t0, sms, email)
	require.NoError(t, err)
	return id
}

// trQuery is the segment of pending(): every Turkish-language customer.
func trQuery(t *testing.T, at time.Time) segment.Query {
	t.Helper()
	return segment.Compile(mustParse(t, `{"conditions":[{"kind":"attribute","field":"language","op":"eq","value":"tr"}]}`), at, time.UTC)
}

func plainRender(r repository.Recipient) (repository.NewDelivery, error) {
	d := repository.NewDelivery{CustomerID: r.CustomerID, Channel: r.Channel, To: r.To, Body: "Merhaba " + r.FirstName}
	if r.Channel == domain.ChannelEmail {
		d.Subject = sp("Konu " + r.City)
	}
	return d, nil
}

func approveInput(t *testing.T, c domain.Campaign, actor int64, at time.Time) repository.ApproveInput {
	t.Helper()
	return repository.ApproveInput{ID: c.ID, Actor: actor, Version: c.Version, At: at,
		Channels: c.Channels, Audience: trQuery(t, at), Render: plainRender,
		Languages: []string{domain.LanguageTR}, Variants: []string{domain.VariantA}}
}

type deliveryRow struct {
	CustomerID int64
	Channel    string
	To         string
	Subject    *string
	Body       string
	Status     string
}

func deliveries(t *testing.T, pool *pgxpool.Pool, campaignID int64) []deliveryRow {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT customer_id, channel, recipient, rendered_subject, rendered_body, status
		   FROM deliveries WHERE campaign_id = $1 ORDER BY customer_id, channel`, campaignID)
	require.NoError(t, err)
	defer rows.Close()
	var out []deliveryRow
	for rows.Next() {
		var d deliveryRow
		require.NoError(t, rows.Scan(&d.CustomerID, &d.Channel, &d.To, &d.Subject, &d.Body, &d.Status))
		out = append(out, d)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestApprove_CreatesDeliveriesForSelectedChannelsWithConsent(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	both := addCustomer(t, pool, "Ali", "Ankara", true, true)
	addCustomer(t, pool, "Veli", "Izmir", false, true) // no sms consent
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	at := t0.Add(2 * time.Hour)
	got, err := store.Approve(ctx, approveInput(t, c, approver, at))
	require.NoError(t, err)
	assert.Equal(t, domain.StatusApproved, got.Status)

	rows := deliveries(t, pool, c.ID)
	require.Len(t, rows, 1, "only the sms channel and only with consent")
	assert.Equal(t, both, rows[0].CustomerID)
	assert.Equal(t, domain.ChannelSMS, rows[0].Channel)
	assert.Equal(t, fmt.Sprintf("+90533%07d", both), rows[0].To)
	assert.Nil(t, rows[0].Subject)
	assert.Equal(t, "Merhaba Ali", rows[0].Body)
	assert.Equal(t, domain.DeliveryPending, rows[0].Status)

	counts, err := repository.NewAudienceStore(pool).Count(ctx, trQuery(t, at))
	require.NoError(t, err)
	assert.Equal(t, counts[domain.ChannelSMS].Eligible, len(rows))

	var next time.Time
	require.NoError(t, pool.QueryRow(ctx, `SELECT next_attempt_at FROM deliveries WHERE campaign_id = $1`, c.ID).Scan(&next))
	assert.True(t, next.Equal(at))

	evs, _ := store.Events(ctx, c.ID)
	last := evs[len(evs)-1]
	assert.Equal(t, domain.EventApproved, last.Type)
	assert.JSONEq(t, `{"deliveries":{"sms":1}}`, string(last.Payload))
}

func TestApprove_BothChannelsRenderSubjectForEmail(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	id := addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms", "email")
	c = pending(t, store, c)

	_, err := store.Approve(ctx, approveInput(t, c, approver, t0))
	require.NoError(t, err)
	rows := deliveries(t, pool, c.ID)
	require.Len(t, rows, 2)
	assert.Equal(t, domain.ChannelEmail, rows[0].Channel)
	assert.Equal(t, fmt.Sprintf("c%d@example.com", id), rows[0].To)
	require.NotNil(t, rows[0].Subject)
	assert.Equal(t, "Konu Ankara", *rows[0].Subject)
	evs, _ := store.Events(ctx, c.ID)
	assert.JSONEq(t, `{"deliveries":{"sms":1,"email":1}}`, string(evs[len(evs)-1].Payload))
}

func TestApprove_RenderErrorRollsBack(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	addCustomer(t, pool, "Veli", "Izmir", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)
	before, _ := store.Events(ctx, c.ID)

	boom := errors.New("too long")
	in := approveInput(t, c, approver, t0)
	calls := 0
	in.Render = func(r repository.Recipient) (repository.NewDelivery, error) {
		calls++
		if calls == 2 {
			return repository.NewDelivery{}, boom
		}
		return plainRender(r)
	}
	_, err := store.Approve(ctx, in)
	assert.ErrorIs(t, err, boom)

	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	assert.Equal(t, c.Version, got.Version)
	assert.Empty(t, deliveries(t, pool, c.ID))
	after, _ := store.Events(ctx, c.ID)
	assert.Len(t, after, len(before))
}

func TestApprove_EmptyChannelRollsBack(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, false) // nobody has email consent
	store, c := newCampaign(t, pool, owner, "sms", "email")
	c = pending(t, store, c)

	_, err := store.Approve(ctx, approveInput(t, c, approver, t0))
	assert.ErrorIs(t, err, repository.ErrEmptyAudience)
	var empty *repository.EmptyAudienceError
	require.ErrorAs(t, err, &empty)
	assert.Equal(t, domain.ChannelEmail, empty.Channel)

	got, _ := store.Get(ctx, c.ID)
	assert.Equal(t, domain.StatusPendingApproval, got.Status)
	assert.Empty(t, deliveries(t, pool, c.ID))
}

func TestApprove_ConflictWritesNoDeliveries(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	in := approveInput(t, c, approver, t0)
	in.Version--
	_, err := store.Approve(ctx, in)
	assert.ErrorIs(t, err, repository.ErrConflict)
	assert.Empty(t, deliveries(t, pool, c.ID))
}

func TestApprove_ConcurrentOneWinsOneSetOfRows(t *testing.T) {
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	a1 := insertUser(t, pool, "mehmet@demo", "approver")
	a2 := insertUser(t, pool, "zeynep@demo", "editor", "approver")
	for i := range 20 {
		addCustomer(t, pool, fmt.Sprintf("Musteri%d", i), "Ankara", true, true)
	}
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, a := range []int64{a1, a2} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = store.Approve(context.Background(), approveInput(t, c, a, t0))
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else {
			assert.ErrorIs(t, err, repository.ErrConflict)
		}
	}
	assert.Equal(t, 1, ok)
	assert.Len(t, deliveries(t, pool, c.ID), 20)
}

func TestApprove_SnapshotStillWritten(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c = pending(t, store, c)

	got, err := store.Approve(ctx, approveInput(t, c, approver, t0.Add(2*time.Hour)))
	require.NoError(t, err)
	assert.Equal(t, approver, *got.ApprovedBy)
	assert.True(t, got.ApprovedAt.Equal(t0.Add(2*time.Hour)))
	assert.Equal(t, c.Version+1, got.Version)
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT approved_snapshot FROM campaigns WHERE id = $1`, c.ID).Scan(&raw))
	var snap map[string]any
	require.NoError(t, json.Unmarshal(raw, &snap))
	assert.Equal(t, []any{map[string]any{"language": "tr", "variant": "A", "sms_body": "Merhaba", "email_subject": nil, "email_body": nil}}, snap["contents"])
	assert.NotContains(t, snap, "sms_body")
}

// Snapshot yalnizca gonderimde kullanilan dil x varyant satirlarini ve ab_test'i alir (D67).
func TestApprove_SnapshotOnlyUsedRows(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	addCustomer(t, pool, "Ali", "Ankara", true, true)
	store, c := newCampaign(t, pool, owner, "sms")
	c.EnsureContentAt("tr", domain.VariantB).SMSBody = sp("B metni")
	c.EnsureContent("en").SMSBody = sp("Hi")
	c = pending(t, store, c)
	require.Len(t, c.Contents, 3)

	_, err := store.Approve(ctx, approveInput(t, c, approver, t0.Add(2*time.Hour)))
	require.NoError(t, err)
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT approved_snapshot FROM campaigns WHERE id = $1`, c.ID).Scan(&raw))
	var snap map[string]any
	require.NoError(t, json.Unmarshal(raw, &snap))
	assert.Equal(t, []any{map[string]any{"language": "tr", "variant": "A", "sms_body": "Merhaba", "email_subject": nil, "email_body": nil}}, snap["contents"])
	assert.Equal(t, false, snap["ab_test"])
}

// Render'in sectigi varyant satira yazilir; A/B acikken olay varyant sayimini tasir (D67).
func TestApprove_WritesDeliveryVariant(t *testing.T) {
	ctx := context.Background()
	pool := migratedDB(t)
	owner := insertUser(t, pool, "ayse@demo", "editor")
	approver := insertUser(t, pool, "mehmet@demo", "approver")
	a := addCustomer(t, pool, "Ali", "Ankara", true, false)
	addCustomer(t, pool, "Veli", "Ankara", true, false)
	store, c := newCampaign(t, pool, owner, "sms")
	c.ABTest = true
	c.EnsureContentAt("tr", domain.VariantB).SMSBody = sp("B metni")
	c = pending(t, store, c)
	assert.True(t, c.ABTest)

	in := approveInput(t, c, approver, t0.Add(2*time.Hour))
	in.Variants = []string{domain.VariantA, domain.VariantB}
	in.Render = func(r repository.Recipient) (repository.NewDelivery, error) {
		d, err := plainRender(r)
		if r.CustomerID == a {
			d.Variant = domain.VariantB
		}
		return d, err
	}
	_, err := store.Approve(ctx, in)
	require.NoError(t, err)

	var variant string
	require.NoError(t, pool.QueryRow(ctx, `SELECT variant FROM deliveries WHERE campaign_id = $1 AND customer_id = $2`, c.ID, a).Scan(&variant))
	assert.Equal(t, "B", variant)
	var payload string
	require.NoError(t, pool.QueryRow(ctx, `SELECT payload::text FROM campaign_events WHERE campaign_id = $1 AND type = 'approved'`, c.ID).Scan(&payload))
	assert.JSONEq(t, `{"deliveries":{"sms":2},"variants":{"A":1,"B":1}}`, payload)
	var raw []byte
	require.NoError(t, pool.QueryRow(ctx, `SELECT approved_snapshot FROM campaigns WHERE id = $1`, c.ID).Scan(&raw))
	var snap map[string]any
	require.NoError(t, json.Unmarshal(raw, &snap))
	assert.Len(t, snap["contents"], 2)
	assert.Equal(t, true, snap["ab_test"])
}
