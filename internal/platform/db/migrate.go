package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // "pgx5://" surucusu
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MigrateUp, src icindeki bekleyen tum migration'lari uygular. Hepsi zaten
// uygulanmissa hata vermez.
func MigrateUp(databaseURL string, src fs.FS) error {
	source, err := iofs.New(src, ".")
	if err != nil {
		return fmt.Errorf("migrate: kaynak okunamadi: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", source, pgx5URL(databaseURL))
	if err != nil {
		return fmt.Errorf("migrate: baslatilamadi: %w", err)
	}
	defer m.Close()

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("migrate: uygulanamadi: %w", err)
	}
	return nil
}

// MigrationStatus, DB'de uygulanmis surumu (current), src'deki en yeni surumu
// (latest) ve yarim kalmis bir migration olup olmadigini (dirty) doner.
// Hic migration uygulanmamis bir DB icin current = 0 doner.
// current > latest olabilir: DB, bu binary'den daha yeni bir surumle migrate
// edilmistir (eski imaja geri donulmus). Bu da uyumsuzluktur; DB'nin hazir
// sayilmasi icin kosul tam olarak current == latest && !dirty olmalidir.
func MigrationStatus(ctx context.Context, pool *pgxpool.Pool, src fs.FS) (current uint, latest uint, dirty bool, err error) {
	latest, err = latestVersion(src)
	if err != nil {
		return 0, 0, false, err
	}

	var v int64
	err = pool.QueryRow(ctx, `SELECT version, dirty FROM schema_migrations LIMIT 1`).Scan(&v, &dirty)
	switch {
	case errors.Is(err, pgx.ErrNoRows), isUndefinedTable(err):
		return 0, latest, false, nil
	case err != nil:
		return 0, latest, false, fmt.Errorf("migrate: durum okunamadi: %w", err)
	}
	return uint(v), latest, dirty, nil
}

func latestVersion(src fs.FS) (uint, error) {
	source, err := iofs.New(src, ".")
	if err != nil {
		return 0, fmt.Errorf("migrate: kaynak okunamadi: %w", err)
	}
	defer source.Close()

	v, err := source.First()
	if err != nil {
		return 0, fmt.Errorf("migrate: migration dosyasi yok: %w", err)
	}
	for {
		next, err := source.Next(v)
		if errors.Is(err, os.ErrNotExist) {
			return v, nil
		}
		if err != nil {
			return 0, fmt.Errorf("migrate: surumler okunamadi: %w", err)
		}
		v = next
	}
}

// pgx5URL, "postgres://" adresini golang-migrate'in pgx/v5 surucusunun
// bekledigi "pgx5://" semasina cevirir.
func pgx5URL(url string) string {
	for _, prefix := range []string{"postgres://", "postgresql://"} {
		if rest, ok := strings.CutPrefix(url, prefix); ok {
			return "pgx5://" + rest
		}
	}
	return url
}

func isUndefinedTable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42P01"
}
