package migrations

import (
	"time"

	"gorm.io/gorm"
)

// Kimlik tablolari (tasarim dokumani bolum 6.1; D2, D3, D33). Zaman uygulamadan
// gelir; varsayilan deger olarak saat kullanilmaz (D27).

type user0001 struct {
	ID           int64     `gorm:"type:bigint GENERATED ALWAYS AS IDENTITY;primaryKey;autoIncrement:false"`
	Email        string    `gorm:"type:text UNIQUE;not null;check:users_email_check,email <> '' AND email = lower(email)"`
	Name         string    `gorm:"type:text;not null"`
	PasswordHash string    `gorm:"type:text;not null;check:users_password_hash_check,password_hash <> ''"`
	Roles        []string  `gorm:"type:text[];not null;check:users_roles_check,array_ndims(roles) = 1 AND cardinality(roles) >= 1 AND roles <@ ARRAY['editor', 'approver']::text[]"`
	CreatedAt    time.Time `gorm:"type:timestamptz;not null"`
}

func (user0001) TableName() string { return "users" }

type session0001 struct {
	ID        int64     `gorm:"type:bigint GENERATED ALWAYS AS IDENTITY;primaryKey;autoIncrement:false"`
	UserID    int64     `gorm:"type:bigint REFERENCES users (id) ON DELETE CASCADE;not null;index:sessions_user_id_idx"`
	TokenHash []byte    `gorm:"type:bytea UNIQUE;not null;check:sessions_token_hash_check,octet_length(token_hash) = 32"`
	ExpiresAt time.Time `gorm:"type:timestamptz;not null"`
	CreatedAt time.Time `gorm:"type:timestamptz;not null"`
}

func (session0001) TableName() string { return "sessions" }

func up0001(tx *gorm.DB) error {
	return tx.Migrator().CreateTable(&user0001{}, &session0001{})
}

func down0001(tx *gorm.DB) error {
	return tx.Migrator().DropTable(&session0001{}, &user0001{})
}
