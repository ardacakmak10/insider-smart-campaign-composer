package service

import (
	"errors"
	"fmt"
)

// Kampanya islemlerinin hatalari. Handler bunlari HTTP'ye esler (bolum 7, 8).
var (
	ErrForbidden       = errors.New("bu islem icin yetkiniz yok")
	ErrNotFound        = errors.New("kayit bulunamadi")
	ErrVersionConflict = errors.New("kampanya baska bir yerde degisti")
	ErrInvalidState    = errors.New("kampanyanin durumu bu isleme uygun degil")
)

// Onaya gondermeyi engelleyen nedenlerin kodlari (SubmitBlockedError.Reasons).
const (
	BlockMissing  = "missing"
	BlockNotEmpty = "not_empty"
	BlockInvalid  = "invalid"
	BlockStale    = "stale"
	BlockEmpty    = "empty"
)

// SubmitBlockedError onaya gondermeyi engelleyen tum nedenlerdir: alan ->
// kod (segment: missing, unmapped: not_empty, content: missing | invalid |
// stale, audience.<kanal>: empty).
type SubmitBlockedError struct {
	Reasons map[string]string
}

func (e *SubmitBlockedError) Error() string {
	return fmt.Sprintf("onaya gonderilemez: %v", e.Reasons)
}

// RenderLimitError onay anindaki gercek render'in bir limiti astigini soyler
// (D20). Length ve Limit rune'dur.
type RenderLimitError struct {
	Field  string
	Length int
	Limit  int
}

func (e *RenderLimitError) Error() string {
	return fmt.Sprintf("%s render sonrasi %d karakter, sinir %d", e.Field, e.Length, e.Limit)
}

// AudienceEmptyError onay aninda secili bir kanalda izinli alici kalmadigini soyler.
type AudienceEmptyError struct{ Channel string }

func (e *AudienceEmptyError) Error() string {
	return fmt.Sprintf("%s kanalinda izinli alici yok", e.Channel)
}
