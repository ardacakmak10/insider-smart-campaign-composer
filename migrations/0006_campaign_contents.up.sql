-- Dile (ve sonra A/B varyantina) gore icerik (D66): kampanya basina (dil, varyant)
-- satiri. Mevcut icerik (tr, A) olarak kopyalanir, eski sutunlar dusurulur.
CREATE TABLE campaign_contents (
    campaign_id   bigint NOT NULL REFERENCES campaigns (id) ON DELETE CASCADE,
    language      text NOT NULL CHECK (language IN ('tr', 'en')),
    variant       text NOT NULL CHECK (variant IN ('A', 'B')),
    -- Secili olmayan kanalin alanlari NULL (D32).
    sms_body      text,
    email_subject text,
    email_body    text,
    PRIMARY KEY (campaign_id, language, variant)
);

INSERT INTO campaign_contents (campaign_id, language, variant, sms_body, email_subject, email_body)
SELECT id, 'tr', 'A', sms_body, email_subject, email_body FROM campaigns
WHERE sms_body IS NOT NULL OR email_subject IS NOT NULL OR email_body IS NOT NULL;

-- Hata alan yolu dili tasir: sms_body -> tr.sms_body. Alansiz hata (invalid_json) oldugu gibi kalir.
UPDATE campaigns SET content_errors = (
    SELECT jsonb_agg(CASE WHEN coalesce(e->>'field', '') = '' THEN e
                          ELSE jsonb_set(e, '{field}', to_jsonb('tr.' || (e->>'field'))) END ORDER BY i)
    FROM jsonb_array_elements(content_errors) WITH ORDINALITY AS x(e, i))
WHERE jsonb_typeof(content_errors) = 'array' AND jsonb_array_length(content_errors) > 0;

UPDATE campaigns SET approved_snapshot = (approved_snapshot - 'sms_body' - 'email_subject' - 'email_body')
    || jsonb_build_object('contents', jsonb_build_array(jsonb_build_object(
        'language', 'tr', 'variant', 'A',
        'sms_body', approved_snapshot->'sms_body',
        'email_subject', approved_snapshot->'email_subject',
        'email_body', approved_snapshot->'email_body')))
WHERE approved_snapshot IS NOT NULL;

ALTER TABLE campaigns DROP COLUMN sms_body, DROP COLUMN email_subject, DROP COLUMN email_body;
