-- Kimlik tablolari (tasarim dokumani bolum 6.1, DECISIONS D2, D3, D33).
-- Kural: SQL icinde now() yok; zaman uygulamadan parametre olarak gelir (D27).

CREATE TABLE users (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    -- Uygulama e-postayi kucuk harfe cevirerek yazar; boylece UNIQUE kisiti
    -- "Ayse@demo" ile "ayse@demo"yu ayni hesap sayar.
    email         text NOT NULL UNIQUE CHECK (email <> '' AND email = lower(email)),
    name          text NOT NULL,
    password_hash text NOT NULL CHECK (password_hash <> ''),
    -- Bir kullanicinin birden fazla rolu olabilir (takim lideri: editor + approver).
    -- Tek boyutlu olmali: '{{editor}}' gibi bir dizi Go'da []string'e okunamaz.
    -- Ayni rolun iki kez yazilmasini uygulama engeller (CHECK icinde alt sorgu olmaz).
    roles         text[] NOT NULL CHECK (
                      array_ndims(roles) = 1
                      AND cardinality(roles) >= 1
                      AND roles <@ ARRAY['editor', 'approver']::text[]
                  ),
    created_at    timestamptz NOT NULL
);

CREATE TABLE sessions (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- Cookie'deki ham token'in SHA-256 ozeti (32 byte). Ham token DB'de tutulmaz (D3).
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL
);

-- Her istekte oturum token_hash ile aranir; bunu UNIQUE kisitinin index'i karsilar.
-- user_id index'i: kullanici silinince CASCADE ve "kullanicinin tum oturumlarini kapat"
-- sorgusu tum tabloyu taramasin diye.
CREATE INDEX sessions_user_id_idx ON sessions (user_id);
