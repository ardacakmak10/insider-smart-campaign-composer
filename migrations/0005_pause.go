package migrations

import "gorm.io/gorm"

// Gonderimi duraklatma (D38): kampanyaya 'paused' durumu, olay gunlugune
// 'paused' ve 'resumed' olaylari eklenir.

type campaign0005 struct {
	Status string `gorm:"check:campaigns_status_check,status IN ('draft', 'pending_approval', 'approved', 'rejected', 'scheduled', 'sending', 'stopped', 'completed', 'paused')"`
}

func (campaign0005) TableName() string { return "campaigns" }

type campaignEvent0005 struct {
	Type string `gorm:"check:campaign_events_type_check,type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed', 'paused', 'resumed')"`
}

func (campaignEvent0005) TableName() string { return "campaign_events" }

func up0005(tx *gorm.DB) error {
	if err := swapCheck(tx, &campaign0005{}, "campaigns_status_check"); err != nil {
		return err
	}
	return swapCheck(tx, &campaignEvent0005{}, "campaign_events_type_check")
}

// down0005: duraklatilmis kampanyalar durdurulmus sayilir, bekleyen gonderimleri
// iptal edilir; olaylar en yakin eski tipe cevrilir.
func down0005(tx *gorm.DB) error {
	paused := tx.Table("campaigns").Select("id").Where("status = ?", "paused")
	err := run(
		tx.Table("deliveries").Where("status = ? AND campaign_id IN (?)", "pending", paused).Update("status", "cancelled"),
		tx.Table("campaigns").Where("status = ?", "paused").Update("status", "stopped"),
		tx.Table("campaign_events").Where("type = ?", "paused").Update("type", "stopped"),
		tx.Table("campaign_events").Where("type = ?", "resumed").Update("type", "started"),
	)
	if err != nil {
		return err
	}
	if err := swapCheck(tx, &campaign0003{}, "campaigns_status_check"); err != nil {
		return err
	}
	return swapCheck(tx, &campaignEvent0003{}, "campaign_events_type_check")
}
