package migrations

import "gorm.io/gorm"

// A/B varyantlari (D67): kampanyada ab_test bayragi, gonderimde varyant.
// Mevcut kampanyalar A/B kapali, mevcut gonderimler A varyantli olur.

type campaign0007 struct {
	AbTest bool `gorm:"type:boolean;not null;default:false"`
}

func (campaign0007) TableName() string { return "campaigns" }

type delivery0007 struct {
	Variant string `gorm:"type:text;not null;default:'A';check:deliveries_variant_check,variant IN ('A', 'B')"`
}

func (delivery0007) TableName() string { return "deliveries" }

func up0007(tx *gorm.DB) error {
	m := tx.Migrator()
	if err := m.AddColumn(&campaign0007{}, "ab_test"); err != nil {
		return err
	}
	if err := m.AddColumn(&delivery0007{}, "variant"); err != nil {
		return err
	}
	return m.CreateConstraint(&delivery0007{}, "deliveries_variant_check")
}

func down0007(tx *gorm.DB) error {
	if err := tx.Where("variant = ?", "B").Delete(&campaignContent0006{}).Error; err != nil {
		return err
	}
	m := tx.Migrator()
	if err := m.DropColumn(&delivery0007{}, "variant"); err != nil {
		return err
	}
	return m.DropColumn(&campaign0007{}, "ab_test")
}
