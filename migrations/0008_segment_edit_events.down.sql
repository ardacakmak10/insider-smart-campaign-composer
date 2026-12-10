-- Geri alirken yeni olaylar duzenleme olayi sayilir; eski semada ayri turleri yoktur.
UPDATE campaign_events SET type = 'edited' WHERE type IN ('segment_edited', 'unmapped_dismissed');

ALTER TABLE campaign_events DROP CONSTRAINT campaign_events_type_check;
ALTER TABLE campaign_events ADD CONSTRAINT campaign_events_type_check CHECK (type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed', 'paused', 'resumed'));
