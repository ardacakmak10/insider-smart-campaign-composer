package migrations

import "gorm.io/gorm"

// Sonucu bilinmeyen gonderim (D73): saglayici cevap vermeden baglanti koparsa
// gonderim 'unknown' olur, yeniden denenmez.

type delivery0009 struct {
	Status string `gorm:"check:deliveries_status_check,status IN ('pending', 'in_flight', 'sent', 'failed', 'skipped_no_consent', 'cancelled', 'unknown')"`
}

func (delivery0009) TableName() string { return "deliveries" }

func up0009(tx *gorm.DB) error {
	return swapCheck(tx, &delivery0009{}, "deliveries_status_check")
}

func down0009(tx *gorm.DB) error {
	if err := tx.Table("deliveries").Where("status = ?", "unknown").Update("status", "failed").Error; err != nil {
		return err
	}
	return swapCheck(tx, &delivery0004{}, "deliveries_status_check")
}
