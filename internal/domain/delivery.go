package domain

// Gonderim satirinin durumlari (tasarim dokumani bolum 6.4). Retry, gelecekteki
// next_attempt_at ile bekleyen bir pending satirdir.
const (
	DeliveryPending          = "pending"
	DeliveryInFlight         = "in_flight"
	DeliverySent             = "sent"
	DeliveryFailed           = "failed"
	DeliverySkippedNoConsent = "skipped_no_consent"
	DeliveryCancelled        = "cancelled"
	// DeliveryUnknown teslimi belirsizdir: son denemede de zaman asimi (D76).
	DeliveryUnknown = "unknown"
)

// DeliveryStatuses bilinen durumlardir; migration'daki CHECK listesiyle ayni sirada.
func DeliveryStatuses() []string {
	return []string{DeliveryPending, DeliveryInFlight, DeliverySent, DeliveryFailed,
		DeliverySkippedNoConsent, DeliveryCancelled, DeliveryUnknown}
}
