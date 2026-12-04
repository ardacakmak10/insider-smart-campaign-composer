-- Gonderim kuyrugu ve kanal durumu (tasarim dokumani bolum 6.4, 6.6, 10; DECISIONS D6-D11,
-- D38). Kural: SQL icinde now() yok (D27); zaman uygulamadan parametre olarak gelir.

-- Her satir bir alicinin bir kanaldaki mesajidir. id ayni zamanda provider'a giden
-- idempotency key'idir (D8). Satirlar onay aninda render edilmis olarak yazilir (D20).
CREATE TABLE deliveries (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    campaign_id          bigint NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    customer_id          bigint NOT NULL REFERENCES customers (id) ON DELETE CASCADE,
    channel              text NOT NULL CHECK (channel IN ('sms', 'email')),
    recipient            text NOT NULL,
    -- SMS'te NULL.
    rendered_subject     text,
    rendered_body        text NOT NULL,
    -- Retry, gelecekteki next_attempt_at ile bekleyen bir pending satirdir.
    status               text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_flight', 'sent', 'failed', 'skipped_no_consent', 'cancelled')),
    attempts             integer NOT NULL DEFAULT 0,
    -- Yalnizca 429 yuzunden gecen toplam bekleme (D10).
    rate_limited_wait_ms bigint NOT NULL DEFAULT 0,
    next_attempt_at      timestamptz NOT NULL,
    locked_until         timestamptz,
    -- Lease sahibi; sonuc yalnizca bu claim_id ile yazilir (D7).
    claim_id             uuid,
    last_error_code      text,
    last_error           text,
    provider_message_id  text,
    sent_at              timestamptz,
    created_at           timestamptz NOT NULL,
    updated_at           timestamptz NOT NULL,
    UNIQUE (campaign_id, customer_id, channel)
);

CREATE INDEX deliveries_pending_idx ON deliveries (channel, next_attempt_at) WHERE status = 'pending';
CREATE INDEX deliveries_in_flight_idx ON deliveries (channel, locked_until) WHERE status = 'in_flight';
CREATE INDEX deliveries_campaign_status_idx ON deliveries (campaign_id, status);
CREATE INDEX deliveries_sent_idx ON deliveries (campaign_id, channel, sent_at) WHERE status = 'sent';

-- Kanal basina 429 bilgisi (D38). Yazan tek yer kanalin dispatcher'idir (advisory lock sahibi).
CREATE TABLE channel_status (
    channel             text PRIMARY KEY CHECK (channel IN ('sms', 'email')),
    paused_until        timestamptz,
    last_429_at         timestamptz,
    last_retry_after_ms bigint,
    rescheduled_count   bigint NOT NULL DEFAULT 0,
    updated_at          timestamptz
);

INSERT INTO channel_status (channel) VALUES ('sms'), ('email');
