-- Duraklatma (D65): gonderiliyor kampanya paused olur, satirlara dokunulmaz.
ALTER TABLE campaigns DROP CONSTRAINT campaigns_status_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_status_check CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'scheduled', 'sending', 'stopped', 'completed', 'paused'));

ALTER TABLE campaign_events DROP CONSTRAINT campaign_events_type_check;
ALTER TABLE campaign_events ADD CONSTRAINT campaign_events_type_check CHECK (type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed', 'paused', 'resumed'));
