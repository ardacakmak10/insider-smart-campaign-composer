// Package auth, sifre ve oturum token'i icin kucuk yardimcilari tasir.
// Is mantigi (giris, cikis, sinirlama) service katmanindadir.
package auth

import "golang.org/x/crypto/bcrypt"

// HashPassword, sifreyi bcrypt ile hash'ler. Tuz ve maliyet hash'in icindedir.
func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckPassword, sifre hash'le eslesiyorsa true doner. Bozuk hash false'tur.
func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// dummyHash, "kullanici yok" durumunda da bir bcrypt karsilastirmasi yapmak icin
// kullanilir. Boylece olmayan e-posta ile yanlis sifre ayni surede cevaplanir.
var dummyHash = func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("scc-dummy-password"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return h
}()

// DummyCheck, sonucu kullanilmayan bir bcrypt karsilastirmasi yapar.
func DummyCheck(plain string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(plain))
}
