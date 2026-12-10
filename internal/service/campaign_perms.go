package service

import "github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"

// Yetki yalnizca sahipliktir (D79; rol yok). Goruntuleme herkese aciktir; bu
// yuzden fonksiyonu yok. "Kampanyayi yazan onaylar ve baslatir" (D64).

// canCreate: giris yapmis herkes kampanya olusturur.
func canCreate(domain.User) bool { return true }

// canEdit: duzenleme, uretim ve onaya gonderme yalnizca sahibinindir.
func canEdit(u domain.User, c domain.Campaign) bool { return c.CreatedBy == u.ID }

// canDecide: onay ve ret sahibinindir.
func canDecide(u domain.User, c domain.Campaign) bool { return c.CreatedBy == u.ID }

// canStart: gonderimi baslatma ve zamanlama sahibinindir.
func canStart(u domain.User, c domain.Campaign) bool { return c.CreatedBy == u.ID }

// canStop: duraklatma, devam ettirme ve iptal sahibinindir.
func canStop(u domain.User, c domain.Campaign) bool { return c.CreatedBy == u.ID }
