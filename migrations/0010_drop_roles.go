package migrations

import "gorm.io/gorm"

// Roller kalkar (D79): kampanyayi yazan onaylar ve baslatir. Geri alinca herkes
// editor+approver olur (tek hesapli demoda esdeger).

type user0010 struct {
	Roles []string `gorm:"type:text[];not null;default:ARRAY['editor', 'approver']::text[];check:users_roles_check,array_ndims(roles) = 1 AND cardinality(roles) >= 1 AND roles <@ ARRAY['editor', 'approver']::text[]"`
}

func (user0010) TableName() string { return "users" }

func up0010(tx *gorm.DB) error {
	return tx.Migrator().DropColumn(&user0010{}, "roles")
}

func down0010(tx *gorm.DB) error {
	m := tx.Migrator()
	if err := m.AddColumn(&user0010{}, "roles"); err != nil {
		return err
	}
	if err := m.CreateConstraint(&user0010{}, "users_roles_check"); err != nil {
		return err
	}
	// Varsayilan yalnizca mevcut satirlari doldurmak icindi; 0001'deki gibi kaldirilir.
	return tx.Exec(`ALTER TABLE users ALTER COLUMN roles DROP DEFAULT`).Error
}
