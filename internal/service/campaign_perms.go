package service

import "github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"

// Yetki iki ayri sorudur: rol ve sahiplik (D21, D33). Goruntuleme herkese
// aciktir; bu yuzden fonksiyonu yok.

func canCreate(u domain.User) bool { return u.HasRole(domain.RoleEditor) }

// canEdit: duzenleme, uretim ve onaya gonderme yalnizca sahibinindir.
func canEdit(u domain.User, c domain.Campaign) bool {
	return u.HasRole(domain.RoleEditor) && c.CreatedBy == u.ID
}

// canDecide: onay, ret ve gonderimi baslatma approver rolunundur. Sahibi de
// karar verebilir: dort goz kurali D64 ile kalkti.
func canDecide(u domain.User, _ domain.Campaign) bool {
	return u.HasRole(domain.RoleApprover)
}

// canStart: gonderimi baslatma onay ile ayni hucrelerdir (D21).
func canStart(u domain.User, c domain.Campaign) bool { return canDecide(u, c) }

// canStop: gonderimi durdurma sahibin ya da herhangi bir approver'indir (D22).
func canStop(u domain.User, c domain.Campaign) bool {
	return c.CreatedBy == u.ID || u.HasRole(domain.RoleApprover)
}
