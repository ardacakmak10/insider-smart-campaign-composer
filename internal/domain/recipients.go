package domain

import "strings"

// Gecersiz alici kurali seed ile mock provider arasinda ortaktir (DECISIONS D42):
// seed bu onek ve alan adiyla gecersiz alicilar uretir, mock provider bunlara
// kalici 400 doner. Iki taraf ayri tanimlasa birbirinden kopabilirdi.
const (
	InvalidPhonePrefix = "+90500"
	InvalidEmailDomain = "invalid.example"
)

// IsInvalidRecipient, alicinin mock provider tarafindan kalici olarak
// reddedilecegini soyler. channel: "sms" ya da "email".
func IsInvalidRecipient(channel, to string) bool {
	switch channel {
	case "sms":
		return strings.HasPrefix(to, InvalidPhonePrefix)
	case "email":
		return strings.HasSuffix(strings.ToLower(to), "@"+InvalidEmailDomain)
	default:
		return false
	}
}
