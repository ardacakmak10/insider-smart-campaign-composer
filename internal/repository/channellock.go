package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ChannelLock kanal basina tek dispatcher kuralidir (D9): session-level
// advisory lock, pool'dan ayri ozel bir baglantida tutulur. Baglanti koparsa
// lock duser ve baska bir worker alabilir.
type ChannelLock struct {
	conn    *pgx.Conn
	channel string
}

// TryChannelLock lock'u almayi bir kez dener. Alamazsa baglantiyi kapatir ve
// ok false doner.
func TryChannelLock(ctx context.Context, databaseURL, channel string) (*ChannelLock, bool, error) {
	conn, err := pgx.Connect(ctx, databaseURL)
	if err != nil {
		return nil, false, err
	}
	var ok bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext('dispatch:' || $1))`, channel).Scan(&ok); err != nil {
		_ = conn.Close(ctx)
		return nil, false, err
	}
	if !ok {
		_ = conn.Close(ctx)
		return nil, false, nil
	}
	return &ChannelLock{conn: conn, channel: channel}, true, nil
}

// PID lock'u tutan sunucu surecinin id'sidir; ClaimHeld bununla claim'in
// lock sahibince yapildigini dogrular.
func (l *ChannelLock) PID() uint32 { return l.conn.PgConn().PID() }

// aliveTimeout lock baglantisinin canlilik sorgusunun en uzun suresidir.
const aliveTimeout = 2 * time.Second

// Alive baglantinin hala acik oldugunu dogrular. Hata, lock'un kaybedildigi
// sayilir: dispatcher claim etmeyi birakir.
func (l *ChannelLock) Alive(ctx context.Context) error {
	if l.conn.IsClosed() {
		return errors.New("lock baglantisi kapali")
	}
	// Kopuk ama kapanmamis bir baglanti Tick'i kilitlemesin.
	ctx, cancel := context.WithTimeout(ctx, aliveTimeout)
	defer cancel()
	_, err := l.conn.Exec(ctx, `SELECT 1`)
	return err
}

// Release lock'u birakir ve baglantiyi kapatir. Baglanti zaten kopmussa lock
// sunucuda dusmustur; hata yok sayilir.
func (l *ChannelLock) Release(ctx context.Context) error {
	if !l.conn.IsClosed() {
		_, _ = l.conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtext('dispatch:' || $1))`, l.channel)
	}
	return l.conn.Close(ctx)
}
