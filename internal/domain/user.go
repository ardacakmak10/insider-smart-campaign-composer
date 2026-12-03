package domain

// Roller (D33). Bir kullanicinin birden fazla rolu olabilir.
const (
	RoleEditor   = "editor"
	RoleApprover = "approver"
)

// User, giris yapmis kullanicidir. Sifre hash'i bu tipte tasinmaz.
type User struct {
	ID    int64    `json:"id"`
	Email string   `json:"email"`
	Name  string   `json:"name"`
	Roles []string `json:"roles"`
}

// HasRole, kullanicinin verilen role sahip olup olmadigini soyler.
func (u User) HasRole(role string) bool {
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}
