-- Yalnizca (tr, A) satiri geri tasinir; baska dilin metni kaybolur.
ALTER TABLE campaigns ADD COLUMN sms_body text, ADD COLUMN email_subject text, ADD COLUMN email_body text;

UPDATE campaigns c SET sms_body = cc.sms_body, email_subject = cc.email_subject, email_body = cc.email_body
FROM campaign_contents cc
WHERE cc.campaign_id = c.id AND cc.language = 'tr' AND cc.variant = 'A';

UPDATE campaigns SET content_errors = (
    SELECT jsonb_agg(CASE WHEN coalesce(e->>'field', '') LIKE 'tr.%'
                          THEN jsonb_set(e, '{field}', to_jsonb(substr(e->>'field', 4))) ELSE e END ORDER BY i)
    FROM jsonb_array_elements(content_errors) WITH ORDINALITY AS x(e, i))
WHERE jsonb_typeof(content_errors) = 'array' AND jsonb_array_length(content_errors) > 0;

UPDATE campaigns SET approved_snapshot = (approved_snapshot - 'contents') || coalesce((
    SELECT jsonb_build_object('sms_body', x->'sms_body', 'email_subject', x->'email_subject', 'email_body', x->'email_body')
    FROM jsonb_array_elements(approved_snapshot->'contents') AS x
    WHERE x->>'language' = 'tr' AND x->>'variant' = 'A'), '{}')
WHERE approved_snapshot IS NOT NULL;

DROP TABLE campaign_contents;
