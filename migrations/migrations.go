// Package migrations, veritabani semasini GORM Migrator adimlariyla kurar
// (plan 20, D81). Her adim kendi zamanindaki tablolari kendi struct'lariyla
// tanimlar; sonraki adimlar bu struct'lari degistirmez, yeni bir adim ekler.
// Calistirici internal/platform/db'dedir (MigrateUp, MigrateTo, MigrationStatus).
package migrations

import "gorm.io/gorm"

// Step tek bir surumdur. Up ve Down kendi transaction'inda calisir.
type Step struct {
	Version uint
	Name    string
	Up      func(tx *gorm.DB) error
	Down    func(tx *gorm.DB) error
}

// All adimlari surum sirasiyla doner.
func All() []Step {
	return []Step{
		{1, "identity", up0001, down0001},
		{2, "customers", up0002, down0002},
		{3, "campaigns", up0003, down0003},
		{4, "deliveries", up0004, down0004},
		{5, "pause", up0005, down0005},
		{6, "campaign_contents", up0006, down0006},
		{7, "ab_variants", up0007, down0007},
		{8, "segment_edit_events", up0008, down0008},
		{9, "unknown_delivery", up0009, down0009},
		{10, "drop_roles", up0010, down0010},
	}
}

// swapCheck bir CHECK kisitini, model'deki ayni adli yeni tanimla degistirir.
func swapCheck(tx *gorm.DB, model any, name string) error {
	m := tx.Migrator()
	if err := m.DropConstraint(model, name); err != nil {
		return err
	}
	return m.CreateConstraint(model, name)
}
