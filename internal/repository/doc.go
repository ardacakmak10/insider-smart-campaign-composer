// Package repository, veritabani erisimini tasir: GORM modelleri (models.go),
// GORM sorgu kurucusu ve kuyruk, kilit, istatistik ve segment sorgulari icin
// GORM Raw/Exec. SQL yalnizca bu pakette yazilir. Zaman her zaman parametre
// olarak gelir; SQL icinde veritabaninin saat fonksiyonu cagrilmaz (D27, TestRepositorySQL_DoesNotUseNow).
//
// GORM Raw/Exec'te iki tuzak: SQL metninde '@' gecerse adlandirilmis parametre
// (@ad) ayristirilir ve $n argumanlari duser; @ad'dan hemen sonra '::tip'
// yazilirsa yer tutucu degistirilmez (CAST(@ad AS tip) kullanilir).
package repository

import "errors"

// ErrNotFound, aranan satir yoksa doner.
var ErrNotFound = errors.New("kayit bulunamadi")
