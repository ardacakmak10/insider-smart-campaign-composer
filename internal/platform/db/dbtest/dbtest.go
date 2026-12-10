// Package dbtest, entegrasyon testlerine her test icin ayri, bos bir Postgres
// veritabani verir. Testler birbirinin verisini gormez.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// New, TEST_DATABASE_URL'deki sunucuda t_<rastgele> adli yeni bir veritabani
// yaratir ve test bitince siler. TEST_DATABASE_URL yoksa testi atlar
// (make test bu degiskeni her zaman verir).
func New(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL yok; entegrasyon testi atlandi (make test ile calistirin)")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("dbtest: test sunucusuna baglanilamadi: %v", err)
	}
	defer admin.Close(ctx)

	name := "t_" + randomHex(8)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("dbtest: veritabani yaratilamadi: %v", err)
	}

	// Temizlik, veritabani yaratilir yaratilmaz kaydedilir: asagidaki adimlardan
	// biri basarisiz olsa da veritabani geride kalmaz.
	var pool *pgxpool.Pool
	t.Cleanup(func() {
		if pool != nil {
			pool.Close()
		}
		conn, err := pgx.Connect(context.Background(), adminURL)
		if err != nil {
			t.Logf("dbtest: temizlik icin baglanilamadi: %v", err)
			return
		}
		defer conn.Close(context.Background())
		if _, err := conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Logf("dbtest: veritabani silinemedi: %v", err)
		}
	})

	dbURL := withDatabase(t, adminURL, name)
	pool, err = pgxpool.New(ctx, dbURL)
	if err != nil {
		t.Fatalf("dbtest: havuz kurulamadi: %v", err)
	}
	return dbURL, pool
}

func withDatabase(t *testing.T, raw, name string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("dbtest: TEST_DATABASE_URL gecersiz: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AddUsers, seed'deki tek demo hesabina ek olarak sahiplik testleri icin can@demo,
// mehmet@demo ve zeynep@demo hesaplarini verilen sifreyle ekler. Rol yoktur (D79):
// bu hesaplar baskasinin kampanyasini goruntuler ama duzenleyemez ve karar veremez.
func AddUsers(t *testing.T, pool *pgxpool.Pool, password string) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("dbtest: sifre hash'lenemedi: %v", err)
	}
	users := []string{"can@demo", "mehmet@demo", "zeynep@demo"}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, email := range users {
		if _, err := pool.Exec(context.Background(),
			`INSERT INTO users (email, name, password_hash, created_at) VALUES ($1, $2, $3, $4)`,
			email, email, hash, at); err != nil {
			t.Fatalf("dbtest: kullanici eklenemedi: %v", err)
		}
	}
}

// NewGORM, url'deki test veritabanina GORM baglantisi acar ve test bitince kapatir.
// Plan 20 gecisi suresince New ile birlikte kullanilir; Task 6'da New'e katilir.
func NewGORM(t *testing.T, url string) *gorm.DB {
	t.Helper()
	g, err := db.Open(context.Background(), url, clock.System{})
	if err != nil {
		t.Fatalf("dbtest: GORM baglantisi kurulamadi: %v", err)
	}
	sqlDB, err := g.DB()
	if err != nil {
		t.Fatalf("dbtest: GORM baglantisi kurulamadi: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	return g
}

// Migrate, url'deki test veritabanina tum migration adimlarini uygular.
func Migrate(t *testing.T, url string) {
	t.Helper()
	if err := db.MigrateUp(context.Background(), NewGORM(t, url)); err != nil {
		t.Fatalf("dbtest: migration uygulanamadi: %v", err)
	}
}
