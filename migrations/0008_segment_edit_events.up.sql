-- Kural duzenleme ve anlasilmayan ifadeyi kapatma olaylari (D72).
ALTER TABLE campaign_events DROP CONSTRAINT campaign_events_type_check;
ALTER TABLE campaign_events ADD CONSTRAINT campaign_events_type_check CHECK (type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed', 'paused', 'resumed', 'segment_edited', 'unmapped_dismissed'));
