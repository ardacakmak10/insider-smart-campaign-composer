package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/domain"
	"github.com/ardacakmak10/insider-smart-campaign-composer/internal/service"
)

// campaignAPI kampanya uclaridir (bolum 8). Yetki ve is kurallari service'te.
type campaignAPI struct {
	svc      *service.CampaignService
	statsSvc *service.StatsService
	// statsEvery canli ozetin araligi; 0 ise 1 sn.
	statsEvery time.Duration
	// shutdown kapaninca canli ozet akisi biter; nil ise hic kapanmaz.
	shutdown  <-chan struct{}
	log       *slog.Logger
	heartbeat time.Duration
}

func (a campaignAPI) routes(r fiber.Router) {
	r.Get("/", a.list)
	r.Post("/", a.create)
	r.Get("/:id", a.get)
	r.Patch("/:id", a.edit)
	r.Get("/:id/events", a.events)
	r.Post("/:id/segment", a.versioned(a.svc.GenerateSegment))
	r.Post("/:id/segment/suggestions/:index/accept", a.acceptSuggestion)
	r.Put("/:id/segment", a.editSegment)
	r.Post("/:id/unmapped/:index/dismiss", a.dismissUnmapped)
	r.Post("/:id/content", a.content)
	r.Post("/:id/content/confirm", a.versioned(a.svc.ConfirmContent))
	r.Post("/:id/submit", a.versioned(a.svc.Submit))
	r.Post("/:id/approve", a.approve)
	r.Post("/:id/reject", a.reject)
	r.Post("/:id/start", a.start)
	r.Post("/:id/stop", a.stop)
	r.Post("/:id/pause", a.pause)
	r.Post("/:id/resume", a.resume)
	r.Get("/:id/stats", a.stats)
	r.Get("/:id/stats/stream", a.statsStream)
}

// pathID :name parametresini pozitif bir sayi olarak okur; okuyamazsa 404 yazar.
func pathID(c fiber.Ctx, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Params(name), 10, 64)
	if err != nil || id <= 0 {
		_ = WriteError(c, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
		return 0, false
	}
	return id, true
}

// pathIndex :index parametresini sayi olarak okur; okuyamazsa 404 yazar.
func pathIndex(c fiber.Ctx) (int, bool) {
	index, err := strconv.Atoi(c.Params("index"))
	if err != nil {
		_ = WriteError(c, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
		return 0, false
	}
	return index, true
}

type versionBody struct {
	Version *int `json:"version"`
}

// readVersion zorunlu version alanini okur.
func readVersion(c fiber.Ctx, dst *versionBody) bool {
	if !decodeJSON(c, dst) {
		return false
	}
	if dst.Version == nil {
		_ = WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
		return false
	}
	return true
}

// respond kampanyanin guncel detayini (placeholder_max dahil) yazar.
func (a campaignAPI) respond(c fiber.Ctx, status int, id int64) error {
	v, err := a.svc.Get(c.Context(), id)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return WriteJSON(c, status, map[string]any{"campaign": v})
}

func (a campaignAPI) list(c fiber.Ctx) error {
	cs, err := a.svc.List(c.Context(), c.Query("status"))
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return WriteJSON(c, http.StatusOK, map[string]any{"campaigns": cs})
}

func (a campaignAPI) create(c fiber.Ctx) error {
	var in struct {
		Channels []string `json:"channels"`
		Brief    string   `json:"brief"`
	}
	if !decodeJSON(c, &in) {
		return nil
	}
	u := userFrom(c)
	cp, err := a.svc.Create(c.Context(), u, service.CreateInput{Channels: in.Channels, Brief: in.Brief})
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusCreated, cp.ID)
}

func (a campaignAPI) get(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	return a.respond(c, http.StatusOK, id)
}

func (a campaignAPI) events(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	evs, err := a.svc.Events(c.Context(), id)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return WriteJSON(c, http.StatusOK, map[string]any{"events": evs})
}

func (a campaignAPI) edit(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var in struct {
		Version  *int      `json:"version"`
		Name     *string   `json:"name"`
		Brief    *string   `json:"brief"`
		Channels *[]string `json:"channels"`
		ABTest   *bool     `json:"ab_test"`
		Contents []struct {
			Language     string  `json:"language"`
			Variant      string  `json:"variant"`
			SMSBody      *string `json:"sms_body"`
			EmailSubject *string `json:"email_subject"`
			EmailBody    *string `json:"email_body"`
		} `json:"contents"`
	}
	if !decodeJSON(c, &in) {
		return nil
	}
	if in.Version == nil {
		return WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
	}
	ei := service.EditInput{Version: *in.Version, Name: in.Name, Brief: in.Brief, ABTest: in.ABTest}
	for _, ce := range in.Contents {
		ei.Contents = append(ei.Contents, service.ContentEdit(ce))
	}
	if in.Channels != nil {
		ei.Channels = *in.Channels
		if ei.Channels == nil {
			ei.Channels = []string{}
		}
	}
	u := userFrom(c)
	cp, err := a.svc.Edit(c.Context(), u, id, ei)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

// versioned {"version":n} govdeli bir kampanya islemini uca cevirir.
func (a campaignAPI) versioned(op func(context.Context, domain.User, int64, int) (domain.Campaign, error)) fiber.Handler {
	return func(c fiber.Ctx) error {
		id, ok := pathID(c, "id")
		if !ok {
			return nil
		}
		var in versionBody
		if !readVersion(c, &in) {
			return nil
		}
		u := userFrom(c)
		cp, err := op(c.Context(), u, id, *in.Version)
		if err != nil {
			return writeServiceError(c, a.log, err)
		}
		return a.respond(c, http.StatusOK, cp.ID)
	}
}

func (a campaignAPI) acceptSuggestion(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	index, ok := pathIndex(c)
	if !ok {
		return nil
	}
	var in versionBody
	if !readVersion(c, &in) {
		return nil
	}
	u := userFrom(c)
	cp, err := a.svc.AcceptSuggestion(c.Context(), u, id, index, *in.Version)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

// editSegment kurali elle yazar (D72). Dogrulama service'te (segment.Parse).
func (a campaignAPI) editSegment(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var in struct {
		Version *int            `json:"version"`
		Segment json.RawMessage `json:"segment"`
	}
	if !decodeJSON(c, &in) {
		return nil
	}
	fields := map[string]string{}
	if in.Version == nil {
		fields["version"] = "zorunlu"
	}
	if len(in.Segment) == 0 || string(in.Segment) == "null" {
		fields["segment"] = "zorunlu"
	}
	if len(fields) > 0 {
		return WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", fields)
	}
	u := userFrom(c)
	cp, err := a.svc.EditSegment(c.Context(), u, id, *in.Version, in.Segment)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

// dismissUnmapped anlasilmayan bir ifadeyi kapatir (D72).
func (a campaignAPI) dismissUnmapped(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	index, ok := pathIndex(c)
	if !ok {
		return nil
	}
	var in versionBody
	if !readVersion(c, &in) {
		return nil
	}
	u := userFrom(c)
	cp, err := a.svc.DismissUnmapped(c.Context(), u, id, index, *in.Version)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

func (a campaignAPI) approve(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var in versionBody
	if !readVersion(c, &in) {
		return nil
	}
	u := userFrom(c)
	cp, err := a.svc.Approve(c.Context(), u, id, *in.Version)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

func (a campaignAPI) reject(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var in struct {
		Version *int   `json:"version"`
		Reason  string `json:"reason"`
	}
	if !decodeJSON(c, &in) {
		return nil
	}
	if in.Version == nil {
		return WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
	}
	u := userFrom(c)
	cp, err := a.svc.Reject(c.Context(), u, id, *in.Version, in.Reason)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

// content: POST /campaigns/:id/content. On kosul hatalari JSON hata olarak
// doner; akis acildiktan sonra her sey SSE olayidir (bolum 9.2).
func (a campaignAPI) content(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var in versionBody
	if !readVersion(c, &in) {
		return nil
	}
	u := userFrom(c)
	job, err := a.svc.PrepareContent(c.Context(), u, id, *in.Version)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}

	// Akis handler dondukten sonra yazilir; is kendi context'iyle calisir ve
	// istemci gidince (yazma hatasi) iptal edilir.
	return streamSSE(c, a.log, a.heartbeat, func(ctx context.Context, sse *sseWriter) {
		err := job.Run(ctx, func(ev service.ContentEvent) {
			// Yazma hatasi istemcinin gittigi anlamina gelir; is context iptaliyle durur.
			_ = sse.send(ev.Type, ssePayload(ev))
		})
		switch {
		case err == nil:
		case errors.Is(err, context.Canceled):
			a.log.Info("icerik akisi istemci tarafindan kesildi", "campaign_id", id)
		case isLLMError(err) || errors.Is(err, service.ErrVersionConflict):
			a.log.Warn("icerik uretilemedi", "campaign_id", id, "error", err)
		default:
			a.log.Error("icerik akisi hatasi", "campaign_id", id, "error", err)
		}
	})
}

// ssePayload olay turune gore SSE verisini kurar.
func ssePayload(ev service.ContentEvent) any {
	switch ev.Type {
	case service.EventField:
		return map[string]string{"field": ev.Field, "text": ev.Text}
	case service.EventRetrying:
		return map[string]string{"reason": ev.Code}
	case service.EventDone:
		out := map[string]any{"valid": ev.Valid, "version": ev.Version}
		if len(ev.Errors) > 0 {
			out["errors"] = ev.Errors
		}
		return out
	default:
		return map[string]string{"code": ev.Code}
	}
}

func isLLMError(err error) bool {
	for _, e := range []error{service.ErrLLMRefused, service.ErrLLMTruncated, service.ErrLLMUnavailable,
		service.ErrLLMTimeout, service.ErrMockUnsupportedBrief} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// start ve stop surume bagli degildir (D55).
// start gonderimi hemen baslatir; govdede scheduled_at varsa zamanlar (D44).
// Govde bos ya da {} olabilir; scheduled_at disindaki her alan 422'dir.
func (a campaignAPI) start(c fiber.Ctx) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	var body map[string]json.RawMessage
	b := c.Body()
	if len(bytes.TrimSpace(b)) > 0 && json.Unmarshal(b, &body) != nil {
		return WriteError(c, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
	}
	raw, scheduled := body["scheduled_at"]
	// null, alanin hic gelmemesiyle aynidir: hemen baslatir.
	scheduled = scheduled && string(bytes.TrimSpace(raw)) != "null"
	delete(body, "scheduled_at")
	if len(body) > 0 {
		bad := map[string]string{}
		for k := range body {
			bad[k] = "desteklenmiyor"
		}
		return WriteError(c, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", bad)
	}
	u := userFrom(c)
	var cp domain.Campaign
	var err error
	if !scheduled {
		cp, err = a.svc.Start(c.Context(), u, id)
	} else {
		var s string
		var at time.Time
		if json.Unmarshal(raw, &s) != nil {
			err = &service.ValidationError{Fields: map[string]string{"scheduled_at": "metin olmali"}}
		} else if at, err = time.Parse(time.RFC3339, s); err != nil {
			err = &service.ValidationError{Fields: map[string]string{"scheduled_at": "RFC 3339 olmali"}}
		} else {
			cp, err = a.svc.Schedule(c.Context(), u, id, at)
		}
	}
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}

func (a campaignAPI) stop(c fiber.Ctx) error {
	return a.sendTransition(c, a.svc.Stop)
}

func (a campaignAPI) pause(c fiber.Ctx) error {
	return a.sendTransition(c, a.svc.Pause)
}

func (a campaignAPI) resume(c fiber.Ctx) error {
	return a.sendTransition(c, a.svc.Resume)
}

func (a campaignAPI) sendTransition(c fiber.Ctx,
	apply func(context.Context, domain.User, int64) (domain.Campaign, error)) error {
	id, ok := pathID(c, "id")
	if !ok {
		return nil
	}
	if !emptyBody(c) {
		return nil
	}
	u := userFrom(c)
	cp, err := apply(c.Context(), u, id)
	if err != nil {
		return writeServiceError(c, a.log, err)
	}
	return a.respond(c, http.StatusOK, cp.ID)
}
