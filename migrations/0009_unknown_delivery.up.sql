-- Teslimi belirsiz (D76): son denemede de zaman asimi olan satir. Istek saglayiciya
-- ulasmis olabilir; tekrar denenmez, bitmis sayilir.
ALTER TABLE deliveries DROP CONSTRAINT deliveries_status_check;
ALTER TABLE deliveries ADD CONSTRAINT deliveries_status_check CHECK (status IN ('pending', 'in_flight', 'sent', 'failed', 'skipped_no_consent', 'cancelled', 'unknown'));
