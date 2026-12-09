-- A/B varyantlari (DECISIONS D67). Bayrak ayri sutundur: A/B acik ama B henuz bos
-- durumu ancak boyle ifade edilir. Gonderim satiri hangi varyantin gittigini tasir.
ALTER TABLE campaigns ADD COLUMN ab_test boolean NOT NULL DEFAULT false;
ALTER TABLE deliveries ADD COLUMN variant text NOT NULL DEFAULT 'A' CHECK (variant IN ('A', 'B'));
