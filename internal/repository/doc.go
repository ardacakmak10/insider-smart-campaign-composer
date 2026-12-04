// Package repository, veritabani erisimini tasir. SQL yalnizca bu pakette
// yazilir. Zaman her zaman parametre olarak gelir; SQL icinde veritabaninin
// saat fonksiyonu cagrilmaz (D27, TestRepositorySQL_DoesNotUseNow).
package repository

import "errors"

// ErrNotFound, aranan satir yoksa doner.
var ErrNotFound = errors.New("kayit bulunamadi")
