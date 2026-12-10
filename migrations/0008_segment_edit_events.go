package migrations

import "gorm.io/gorm"

// Kural duzenleme ve anlasilmayan ifadeyi kapatma olaylari (D72).

type campaignEvent0008 struct {
	Type string `gorm:"check:campaign_events_type_check,type IN ('created', 'segment_generated', 'suggestion_accepted', 'content_generated', 'content_confirmed', 'edited', 'submitted', 'approved', 'rejected', 'scheduled', 'started', 'stopped', 'completed', 'paused', 'resumed', 'segment_edited', 'unmapped_dismissed')"`
}

func (campaignEvent0008) TableName() string { return "campaign_events" }

func up0008(tx *gorm.DB) error {
	return swapCheck(tx, &campaignEvent0008{}, "campaign_events_type_check")
}

func down0008(tx *gorm.DB) error {
	err := tx.Table("campaign_events").Where("type IN ?", []string{"segment_edited", "unmapped_dismissed"}).
		Update("type", "edited").Error
	if err != nil {
		return err
	}
	return swapCheck(tx, &campaignEvent0005{}, "campaign_events_type_check")
}
