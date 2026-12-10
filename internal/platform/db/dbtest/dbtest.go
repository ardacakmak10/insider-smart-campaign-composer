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

	"gorm.io/gorm"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/db"
)

// New, TEST_DATABASE_URL'deki sunucuda t_<rastgele> adli yeni bir veritabani
// yaratir, ona bir GORM baglantisi acar ve test bitince ikisini de kapatip
// siler. TEST_DATABASE_URL yoksa testi atlar (make test bu degiskeni her zaman verir).
func New(t *testing.T) (string, *gorm.DB) {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Skip("TEST_DATABASE_URL yok; entegrasyon testi atlandi (make test ile calistirin)")
	}
	admin := open(t, adminURL)
	name := "t_" + randomHex(8)
	if err := admin.Exec("CREATE DATABASE " + name).Error; err != nil {
		t.Fatalf("dbtest: veritabani yaratilamadi: %v", err)
	}
	closeDB(admin)

	// Temizlik, veritabani yaratilir yaratilmaz kaydedilir: asagidaki adimlardan
	// biri basarisiz olsa da veritabani geride kalmaz. Cleanup'lar ters sirada
	// calisir: once teste verilen baglanti kapanir, sonra veritabani silinir.
	t.Cleanup(func() {
		g, err := db.Open(context.Background(), adminURL, clock.System{})
		if err != nil {
			t.Logf("dbtest: temizlik icin baglanilamadi: %v", err)
			return
		}
		defer closeDB(g)
		if err := g.Exec("DROP DATABASE IF EXISTS " + name + " WITH (FORCE)").Error; err != nil {
			t.Logf("dbtest: veritabani silinemedi: %v", err)
		}
	})

	dbURL := withDatabase(t, adminURL, name)
	return dbURL, NewGORM(t, dbURL)
}

func open(t *testing.T, url string) *gorm.DB {
	t.Helper()
	g, err := db.Open(context.Background(), url, clock.System{})
	if err != nil {
		t.Fatalf("dbtest: test sunucusuna baglanilamadi: %v", err)
	}
	return g
}

func closeDB(g *gorm.DB) {
	if sqlDB, err := g.DB(); err == nil {
		_ = sqlDB.Close()
	}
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
func AddUsers(t *testing.T, g *gorm.DB, password string) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("dbtest: sifre hash'lenemedi: %v", err)
	}
	type user struct {
		ID           int64
		Email        string
		Name         string
		PasswordHash string
		CreatedAt    time.Time `gorm:"autoCreateTime:false"`
	}
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, email := range []string{"can@demo", "mehmet@demo", "zeynep@demo"} {
		u := user{Email: email, Name: email, PasswordHash: hash, CreatedAt: at}
		if err := g.Table("users").Create(&u).Error; err != nil {
			t.Fatalf("dbtest: kullanici eklenemedi: %v", err)
		}
	}
}

// NewGORM, url'deki test veritabanina GORM baglantisi acar ve test bitince kapatir.
func NewGORM(t *testing.T, url string) *gorm.DB {
	t.Helper()
	g := open(t, url)
	t.Cleanup(func() { closeDB(g) })
	return g
}

// Migrate, url'deki test veritabanina tum migration adimlarini uygular.
func Migrate(t *testing.T, url string) {
	t.Helper()
	if err := db.MigrateUp(context.Background(), NewGORM(t, url)); err != nil {
		t.Fatalf("dbtest: migration uygulanamadi: %v", err)
	}
}
