package main

import (
	"context"
	"fmt"
	"io"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/llm/eval"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/platform/clock"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// runEval brief -> beklenen kural tablosunu client ile uygulamanin segment
// ureticisinden gecirir (D75). Mock'ta karsilastirma birebirdir, gercek modelde
// gevsektir (eval.Run). Bir satir kalirsa 1 doner. API key ve brief loglanmaz.
func runEval(ctx context.Context, w io.Writer, client llm.Client) int {
	cases, err := eval.Cases()
	if err != nil {
		fmt.Fprintln(w, "scc eval:", err)
		return 1
	}
	strict := client.Mode() == llm.ModeMock
	fmt.Fprintf(w, "eval: %d satir, mod %s, model %s\n", len(cases), client.Mode(), client.Model())
	gen := service.NewSegmentGenerator(client, clock.System{})
	pass, fail, skip := 0, 0, 0
	for _, r := range eval.Run(ctx, gen, cases, strict) {
		switch {
		case r.Skipped:
			skip++
			fmt.Fprintf(w, "SKIP %s (%s)\n", r.Name, r.Detail)
		case r.Pass:
			pass++
			fmt.Fprintf(w, "PASS %s (%d deneme)\n", r.Name, r.Attempts)
		default:
			fail++
			fmt.Fprintf(w, "FAIL %s (%d deneme): %s\n", r.Name, r.Attempts, r.Detail)
		}
	}
	fmt.Fprintf(w, "toplam: %d gecti, %d kaldi, %d atlandi\n", pass, fail, skip)
	if fail > 0 {
		return 1
	}
	return 0
}
