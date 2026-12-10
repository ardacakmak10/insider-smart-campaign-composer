package db

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/migrations"
)

// schemaMigration surum tablosudur. Bicimi golang-migrate'inkiyle aynidir
// (tek satir: version, dirty); plan 20'den once kurulmus veritabanlari oldugu
// gibi devam eder.
type schemaMigration struct {
	Version int64 `gorm:"type:bigint;primaryKey;autoIncrement:false"`
	Dirty   bool  `gorm:"type:boolean;not null"`
}

func (schemaMigration) TableName() string { return "schema_migrations" }

// migrateLock, ayni anda iki migrate surecinin calismasini engelleyen advisory
// lock anahtaridir.
const migrateLock = 7271001

// MigrateUp bekleyen tum adimlari uygular. Hepsi zaten uygulanmissa hata vermez.
func MigrateUp(ctx context.Context, g *gorm.DB) error {
	return MigrateTo(ctx, g, uint(len(migrations.All())))
}

// MigrateTo semayi target surumune getirir: geride ise Up, ileride ise Down
// adimlarini sirayla calistirir. Her adim kendi transaction'indadir; adim
// baslamadan surum dirty=true yazilir, bitince dirty=false. Bir adim hata
// verirse surum dirty kalir ve sonraki calistirmalar elle duzeltilene kadar durur.
func MigrateTo(ctx context.Context, g *gorm.DB, target uint) error {
	steps := migrations.All()
	if target > uint(len(steps)) {
		return fmt.Errorf("migrate: %d diye bir surum yok (en yeni %d)", target, len(steps))
	}
	return g.WithContext(ctx).Connection(func(c *gorm.DB) error {
		// Connection'in verdigi *gorm.DB zincirlenince ayni Statement'i paylasir;
		// Session her cagriyi bagimsiz yapar (yoksa bir sorgunun modeli digerine sizar).
		conn := c.Session(&gorm.Session{})
		if err := conn.Exec(`SELECT pg_advisory_lock(?)`, migrateLock).Error; err != nil {
			return fmt.Errorf("migrate: kilit alinamadi: %w", err)
		}
		defer conn.Exec(`SELECT pg_advisory_unlock(?)`, migrateLock)

		if !conn.Migrator().HasTable(&schemaMigration{}) {
			if err := conn.Migrator().CreateTable(&schemaMigration{}); err != nil {
				return fmt.Errorf("migrate: surum tablosu kurulamadi: %w", err)
			}
		}
		cur, dirty, err := readVersion(conn)
		if err != nil {
			return err
		}
		if dirty {
			return fmt.Errorf("migrate: %04d yarim kalmis (dirty); elle duzeltilmeli", cur)
		}
		if cur > uint(len(steps)) {
			return fmt.Errorf("migrate: veritabani (%d) bu binary'den (%d) yeni", cur, len(steps))
		}
		for ; cur < target; cur++ {
			s := steps[cur]
			if err := apply(conn, s, s.Up, s.Version); err != nil {
				return err
			}
		}
		for ; cur > target; cur-- {
			s := steps[cur-1]
			if err := apply(conn, s, s.Down, s.Version-1); err != nil {
				return err
			}
		}
		return nil
	})
}

func apply(conn *gorm.DB, s migrations.Step, fn func(*gorm.DB) error, after uint) error {
	if err := setVersion(conn, s.Version, true); err != nil {
		return err
	}
	if err := conn.Transaction(fn); err != nil {
		return fmt.Errorf("migrate: %04d_%s uygulanamadi: %w", s.Version, s.Name, err)
	}
	return setVersion(conn, after, false)
}

func setVersion(conn *gorm.DB, v uint, dirty bool) error {
	err := conn.Transaction(func(tx *gorm.DB) error {
		if err := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&schemaMigration{}).Error; err != nil {
			return err
		}
		if v == 0 && !dirty {
			return nil
		}
		return tx.Create(&schemaMigration{Version: int64(v), Dirty: dirty}).Error
	})
	if err != nil {
		return fmt.Errorf("migrate: surum yazilamadi: %w", err)
	}
	return nil
}

func readVersion(conn *gorm.DB) (uint, bool, error) {
	var rows []schemaMigration
	if err := conn.Limit(1).Find(&rows).Error; err != nil {
		return 0, false, fmt.Errorf("migrate: durum okunamadi: %w", err)
	}
	if len(rows) == 0 {
		return 0, false, nil
	}
	return uint(rows[0].Version), rows[0].Dirty, nil
}

// MigrationStatus, DB'de uygulanmis surumu (current), binary'deki en yeni
// surumu (latest) ve yarim kalmis bir adim olup olmadigini (dirty) doner.
// Hic migration uygulanmamis bir DB icin current = 0 doner. current > latest
// olabilir (DB daha yeni bir surumle migrate edilmis); hazir sayilmak icin kosul
// tam olarak current == latest && !dirty'dir.
func MigrationStatus(ctx context.Context, g *gorm.DB) (current uint, latest uint, dirty bool, err error) {
	latest = uint(len(migrations.All()))
	conn := g.WithContext(ctx)
	if !conn.Migrator().HasTable(&schemaMigration{}) {
		if err := ctx.Err(); err != nil {
			return 0, latest, false, fmt.Errorf("migrate: durum okunamadi: %w", err)
		}
		return 0, latest, false, nil
	}
	current, dirty, err = readVersion(conn)
	return current, latest, dirty, err
}
