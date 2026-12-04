package delivery

import "time"

// Backoff full jitter'dir: rnd() * min(max, base * 2^(attempt-1)). attempt 1'den
// baslar; daha kucuk degerler 1 sayilir. rnd [0,1) doner; testler sabit verir.
func Backoff(attempt int, base, max time.Duration, rnd func() float64) time.Duration {
	ceiling := base
	for i := 1; i < attempt && ceiling < max; i++ {
		ceiling *= 2
	}
	if ceiling > max || ceiling <= 0 {
		ceiling = max
	}
	return time.Duration(rnd() * float64(ceiling))
}
