package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
)

func TestMaskPhone(t *testing.T) {
	assert.Equal(t, "+90 5** *** ** 12", domain.MaskPhone("+905321234512"))
	assert.Equal(t, "***", domain.MaskPhone("12"), "beklenmeyen kisa girdi ham donmemeli")
	assert.Equal(t, "***", domain.MaskPhone("905321234512"), "+ ile baslamayan girdi ham donmemeli")
	assert.Equal(t, "", domain.MaskPhone(""))
}

func TestMaskEmail(t *testing.T) {
	assert.Equal(t, "a***@d***.com", domain.MaskEmail("ayse@demo.com"))
	assert.Equal(t, "m***@e***.com.tr", domain.MaskEmail("mehmet@example.com.tr"))
	assert.Equal(t, "***", domain.MaskEmail("not-an-email"))
	assert.Equal(t, "***", domain.MaskEmail("@demo.com"))
	assert.Equal(t, "", domain.MaskEmail(""))
}
