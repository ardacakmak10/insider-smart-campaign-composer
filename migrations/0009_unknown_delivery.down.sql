-- Geri alirken teslimi belirsiz satirlar basarisiz sayilir; eski semada ayri durumu yoktur.
UPDATE deliveries SET status = 'failed' WHERE status = 'unknown';

ALTER TABLE deliveries DROP CONSTRAINT deliveries_status_check;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_status_check CHECK (status IN ('pending', 'in_flight', 'sent', 'failed', 'skipped_no_consent', 'cancelled'));
