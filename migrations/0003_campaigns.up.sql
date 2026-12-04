-- Kampanyalar, audit log ve LLM kayitlari (tasarim dokumani bolum 6.3, 6.5, 7;
-- DECISIONS D2, D19, D32, D36, D37). Tablo plan 06-08'in kolonlariyla birlikte bir kez
-- tanimlanir. Kural: SQL icinde now() yok (D27).

CREATE TABLE campaigns (
    id                 bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name               text NOT NULL DEFAULT '',
    created_by         bigint NOT NULL REFERENCES users (id),
    created_at         timestamptz NOT NULL,
    updated_at         timestamptz NOT NULL,
    -- Her duzenlemede artar; duzenleme istekleri bunu tasir (iyimser kilit, bolum 7).
    version            integer NOT NULL DEFAULT 1,
    channels           text[] NOT NULL CHECK (
                           array_ndims(channels) = 1
                           AND cardinality(channels) >= 1
                           AND channels <@ ARRAY['sms', 'email']::text[]
                       ),
    brief              text NOT NULL DEFAULT '',
    -- Dogrulanmis segment DSL'i; LLM ciktisi asla SQL olarak calismaz.
    segment            jsonb,
    unmapped           jsonb NOT NULL DEFAULT '[]',
    segment_description text NOT NULL DEFAULT '',
    -- {"as_of": ..., "channels": {"sms": {"eligible": n, "excluded_no_consent": m}}} (D37)
    audience           jsonb,
    -- Secili olmayan kanalin alanlari NULL (D32).
    sms_body           text,
    email_subject      text,
    email_body         text,
    content_errors     jsonb,
    content_stale      boolean NOT NULL DEFAULT false,
    status             text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'scheduled', 'sending', 'stopped', 'completed')),
    submitted_at       timestamptz,
    scheduled_at       timestamptz,
    approved_by        bigint REFERENCES users (id),
    approved_at        timestamptz,
    approved_snapshot  jsonb,
    rejected_by        bigint REFERENCES users (id),
    rejection_reason   text,
    started_at         timestamptz,
    stopped_by         bigint REFERENCES users (id),
    stopped_at         timestamptz,
    completed_at       timestamptz
);

-- Liste ekrani durum filtresiyle, en son guncellenen once.
CREATE INDEX campaigns_status_updated_idx ON campaigns (status, updated_at DESC);

-- Audit log (D2): yalnizca eklenir.
CREATE TABLE campaign_events (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id bigint NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    actor_id    bigint REFERENCES users (id),
    type        text NOT NULL CHECK (type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed')),
    payload     jsonb NOT NULL DEFAULT '{}',
    created_at  timestamptz NOT NULL
);

CREATE INDEX campaign_events_campaign_idx ON campaign_events (campaign_id, id);

-- Her LLM denemesinin kaydi (D19). Yalnizca eklenir; brief duzenlenince kampanyadan
-- silinen cikti burada kalir (D36). API key hicbir kolona yazilmaz.
CREATE TABLE llm_generations (
    id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id       bigint NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    kind              text NOT NULL CHECK (kind IN ('segment', 'content')),
    attempt           integer NOT NULL CHECK (attempt >= 1),
    llm_mode          text NOT NULL CHECK (llm_mode IN ('mock', 'anthropic')),
    model_requested   text NOT NULL,
    model_actual      text NOT NULL,
    prompt_version    text NOT NULL,
    input             jsonb NOT NULL,
    raw_output        text NOT NULL,
    stop_reason       text NOT NULL,
    validation_status text NOT NULL CHECK (validation_status IN ('valid', 'invalid', 'refused', 'error')),
    validation_errors jsonb,
    input_tokens      integer NOT NULL,
    output_tokens     integer NOT NULL,
    latency_ms        integer NOT NULL,
    created_at        timestamptz NOT NULL
);

CREATE INDEX llm_generations_campaign_idx ON llm_generations (campaign_id, id);
