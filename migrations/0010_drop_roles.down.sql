-- Geri alirken herkes editor+approver olur; tek hesapli demoda esdegerdir.
ALTER TABLE users ADD COLUMN roles text[] NOT NULL DEFAULT ARRAY['editor', 'approver']::text[] CHECK (
    array_ndims(roles) = 1
    AND cardinality(roles) >= 1
    AND roles <@ ARRAY['editor', 'approver']::text[]
);
ALTER TABLE users ALTER COLUMN roles DROP DEFAULT;
