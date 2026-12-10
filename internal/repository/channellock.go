package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ChannelLock kanal basina tek dispatcher kuralidir (D9): session-level
// advisory lock, uygulama havuzundan ayri, tek baglantili bir GORM
// baglantisinda tutulur. Baglanti koparsa lock duser ve baska bir worker alabilir.
type ChannelLock struct {
	db      *gorm.DB
	conn    *sql.Conn
	pid     uint32
	channel string
}

// TryChannelLock lock'u almayi bir kez dener. Alamazsa baglantiyi kapatir ve
// ok false doner.
func TryChannelLock(ctx context.Context, databaseURL, channel string) (*ChannelLock, bool, error) {
	db, err := gorm.Open(postgres.Open(databaseURL), &gorm.Config{Logger: logger.Discard, SkipDefaultTransaction: true})
	if err != nil {
		return nil, false, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, false, err
	}
	sqlDB.SetMaxOpenConns(1)
	// Session-level lock bir baglantiya baglidir: lock, PID ve kontrol ayni
	// *sql.Conn uzerinden yapilir; havuz baglantiyi degistiremez.
	conn, err := sqlDB.Conn(ctx)
	if err != nil {
		_ = sqlDB.Close()
		return nil, false, err
	}
	l := &ChannelLock{db: db, conn: conn, channel: channel}
	var ok bool
	if err := l.session(ctx).Raw(`SELECT pg_try_advisory_lock(hashtext('dispatch:' || ?))`, channel).Row().Scan(&ok); err != nil {
		l.close()
		return nil, false, err
	}
	if !ok {
		l.close()
		return nil, false, nil
	}
	var pid int64
	if err := l.session(ctx).Raw(`SELECT pg_backend_pid()`).Row().Scan(&pid); err != nil {
		l.close()
		return nil, false, err
	}
	l.pid = uint32(pid)
	return l, true, nil
}

// session lock baglantisina bagli bir GORM oturumudur (gorm.DB.Connection'in
// yaptigi gibi: Statement.ConnPool sabit *sql.Conn olur).
func (l *ChannelLock) session(ctx context.Context) *gorm.DB {
	tx := l.db.WithContext(ctx).Session(&gorm.Session{NewDB: true})
	tx.Statement.ConnPool = l.conn
	return tx
}

// PID lock'u tutan sunucu surecinin id'sidir; ClaimHeld bununla claim'in
// lock sahibince yapildigini dogrular.
func (l *ChannelLock) PID() uint32 { return l.pid }

// aliveTimeout lock baglantisinin canlilik sorgusunun en uzun suresidir.
const aliveTimeout = 2 * time.Second

// Alive baglantinin hala acik oldugunu dogrular. Hata, lock'un kaybedildigi
// sayilir: dispatcher claim etmeyi birakir.
func (l *ChannelLock) Alive(ctx context.Context) error {
	if l.conn == nil {
		return errors.New("lock baglantisi kapali")
	}
	// Kopuk ama kapanmamis bir baglanti Tick'i kilitlemesin.
	ctx, cancel := context.WithTimeout(ctx, aliveTimeout)
	defer cancel()
	return l.conn.PingContext(ctx)
}

// Release lock'u birakir ve baglantiyi kapatir. Baglanti zaten kopmussa lock
// sunucuda dusmustur; hata yok sayilir.
func (l *ChannelLock) Release(ctx context.Context) error {
	if l.conn != nil {
		_ = l.session(ctx).Exec(`SELECT pg_advisory_unlock(hashtext('dispatch:' || ?))`, l.channel).Error
	}
	return l.close()
}

func (l *ChannelLock) close() error {
	var err error
	if l.conn != nil {
		err = l.conn.Close()
		l.conn = nil
	}
	if sqlDB, dbErr := l.db.DB(); dbErr == nil {
		err = errors.Join(err, sqlDB.Close())
	}
	return err
}
