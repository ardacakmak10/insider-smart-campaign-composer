package domain

// User, giris yapmis kullanicidir. Sifre hash'i bu tipte tasinmaz. Rol yoktur
// (D79): yetki kampanyanin sahipligidir.
type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
}
