-- Geri alirken duraklatilmis kampanya iptal edilmis sayilir: eski semada devam yoktur.
UPDATE deliveries SET status = 'cancelled'
WHERE status = 'pending' AND campaign_id IN (SELECT id FROM campaigns WHERE status = 'paused');
UPDATE campaigns SET status = 'stopped' WHERE status = 'paused';
UPDATE campaign_events SET type = 'stopped' WHERE type = 'paused';
UPDATE campaign_events SET type = 'started' WHERE type = 'resumed';

ALTER TABLE campaigns DROP CONSTRAINT campaigns_status_check;
ALTER TABLE campaigns ADD CONSTRAINT campaigns_status_check CHECK (status IN ('draft', 'pending_approval', 'approved', 'rejected', 'scheduled', 'sending', 'stopped', 'completed'));

ALTER TABLE campaign_events DROP CONSTRAINT campaign_events_type_check;
ALTER TABLE campaign_events ADD CONSTRAINT campaign_events_type_check CHECK (type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed'));
