-- B metinleri kaybolur.
DELETE FROM campaign_contents WHERE variant = 'B';
ALTER TABLE deliveries DROP COLUMN variant;
ALTER TABLE campaigns DROP COLUMN ab_test;
