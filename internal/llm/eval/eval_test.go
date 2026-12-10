package eval_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/eval"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/fake"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/segment"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

func generator() *service.SegmentGenerator {
	return service.NewSegmentGenerator(fake.Demo(0), clock.System{})
}

// D75: mock, eval tablosunun her satirini urunun kendi segment yolundan gecirip gecer.
func TestRun_MockPassesAllRows(t *testing.T) {
	cases, err := eval.Cases()
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cases), 20)
	ran := 0
	for _, r := range eval.Run(context.Background(), generator(), cases, true) {
		if r.Skipped {
			continue
		}
		ran++
		assert.True(t, r.Pass, "%s: %s", r.Name, r.Detail)
	}
	assert.Equal(t, len(cases)-len(fake.DemoBriefs()), ran, "only the demo briefs are skipped")
}

func cond(raw string) segment.Condition {
	var c segment.Condition
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		panic(err)
	}
	return c
}

// Gercek modelin kosullari baska sirayla vermesi kalmaz; katida kalir.
func TestRun_NonStrictIgnoresOrder(t *testing.T) {
	c := eval.Case{
		Name:  "order",
		Brief: "Son 30 g\u00fcnde sepete \u00fcr\u00fcn ekleyip sat\u0131n almayan \u0130stanbul'daki kullan\u0131c\u0131lara %30 indirim",
		Conditions: []segment.Condition{
			cond(`{"kind":"event","event":"purchase","mode":"did_not","within_days":30}`),
			cond(`{"kind":"attribute","field":"city","op":"eq","value":"\u0130stanbul"}`),
			cond(`{"kind":"event","event":"cart_add","mode":"did","within_days":30,"min_count":1}`),
		},
		Unmapped: []string{},
	}
	assert.True(t, eval.Run(context.Background(), generator(), []eval.Case{c}, false)[0].Pass)
	strict := eval.Run(context.Background(), generator(), []eval.Case{c}, true)[0]
	assert.False(t, strict.Pass)
	assert.NotEmpty(t, strict.Detail)
}

func TestRun_ReportsFailure(t *testing.T) {
	c := eval.Case{Name: "wrong", Brief: "VIP m\u00fc\u015fterilere %20 indirim g\u00f6nder.", Conditions: []segment.Condition{
		cond(`{"kind":"attribute","field":"age","op":"gte","value":18}`),
	}}
	r := eval.Run(context.Background(), generator(), []eval.Case{c}, true)[0]
	assert.False(t, r.Pass)
	assert.NotEmpty(t, r.Detail)
}
