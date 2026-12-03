package main

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// runHealthcheck, url'e GET atar ve 200 disindaki her cevabi hata sayar.
// Distroless imajda curl/wget olmadigi icin container healthcheck'i bunu kullanir.
func runHealthcheck(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("beklenen 200, gelen %d", resp.StatusCode)
	}
	return nil
}
