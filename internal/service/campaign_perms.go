package service

import "github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"

// isOwner tek yetki kuralidir (D79; rol yok): duzenleme, uretim, onaya gonderme,
// onay, ret, baslatma, zamanlama, duraklatma, devam ve iptal yalnizca kampanyayi
// yazana aciktir ("kampanyayi yazan onaylar ve baslatir", D64). Olusturma ve
// goruntuleme giris yapmis herkese aciktir; onlar icin kontrol yoktur.
func isOwner(u domain.User, c domain.Campaign) bool { return c.CreatedBy == u.ID }
