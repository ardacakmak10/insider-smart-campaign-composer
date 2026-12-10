package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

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

func (a campaignAPI) routes(r chi.Router) {
	r.Get("/", a.list)
	r.Post("/", a.create)
	r.Route("/{id}", func(r chi.Router) {
		r.Get("/", a.get)
		r.Patch("/", a.edit)
		r.Get("/events", a.events)
		r.Post("/segment", a.versioned(a.svc.GenerateSegment))
		r.Post("/segment/suggestions/{index}/accept", a.acceptSuggestion)
		r.Put("/segment", a.editSegment)
		r.Post("/unmapped/{index}/dismiss", a.dismissUnmapped)
		r.Post("/content", a.content)
		r.Post("/content/confirm", a.versioned(a.svc.ConfirmContent))
		r.Post("/submit", a.versioned(a.svc.Submit))
		r.Post("/approve", a.approve)
		r.Post("/reject", a.reject)
		r.Post("/start", a.start)
		r.Post("/stop", a.stop)
		r.Post("/pause", a.pause)
		r.Post("/resume", a.resume)
		r.Get("/stats", a.stats)
		r.Get("/stats/stream", a.statsStream)
	})
}

// pathID {name} parametresini pozitif bir sayi olarak okur; okuyamazsa 404 yazar.
func pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
		return 0, false
	}
	return id, true
}

type versionBody struct {
	Version *int `json:"version"`
}

// readVersion zorunlu version alanini okur.
func readVersion(w http.ResponseWriter, r *http.Request, dst *versionBody) bool {
	if !decodeJSON(w, r, dst) {
		return false
	}
	if dst.Version == nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
		return false
	}
	return true
}

// respond kampanyanin guncel detayini (placeholder_max dahil) yazar.
func (a campaignAPI) respond(w http.ResponseWriter, r *http.Request, status int, id int64) {
	v, err := a.svc.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	WriteJSON(w, status, map[string]any{"campaign": v})
}

func (a campaignAPI) list(w http.ResponseWriter, r *http.Request) {
	cs, err := a.svc.List(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"campaigns": cs})
}

func (a campaignAPI) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Channels []string `json:"channels"`
		Brief    string   `json:"brief"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.Create(r.Context(), u, service.CreateInput{Channels: in.Channels, Brief: in.Brief})
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusCreated, c.ID)
}

func (a campaignAPI) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	a.respond(w, r, http.StatusOK, id)
}

func (a campaignAPI) events(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	evs, err := a.svc.Events(r.Context(), id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"events": evs})
}

func (a campaignAPI) edit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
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
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Version == nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
		return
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
	u, _ := UserFrom(r.Context())
	c, err := a.svc.Edit(r.Context(), u, id, ei)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

// versioned {"version":n} govdeli bir kampanya islemini uca cevirir.
func (a campaignAPI) versioned(op func(context.Context, domain.User, int64, int) (domain.Campaign, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(w, r, "id")
		if !ok {
			return
		}
		var in versionBody
		if !readVersion(w, r, &in) {
			return
		}
		u, _ := UserFrom(r.Context())
		c, err := op(r.Context(), u, id, *in.Version)
		if err != nil {
			writeServiceError(w, a.log, err)
			return
		}
		a.respond(w, r, http.StatusOK, c.ID)
	}
}

func (a campaignAPI) acceptSuggestion(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
		return
	}
	var in versionBody
	if !readVersion(w, r, &in) {
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.AcceptSuggestion(r.Context(), u, id, index, *in.Version)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

// editSegment kurali elle yazar (D72). Dogrulama service'te (segment.Parse).
func (a campaignAPI) editSegment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Version *int            `json:"version"`
		Segment json.RawMessage `json:"segment"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	fields := map[string]string{}
	if in.Version == nil {
		fields["version"] = "zorunlu"
	}
	if len(in.Segment) == 0 || string(in.Segment) == "null" {
		fields["segment"] = "zorunlu"
	}
	if len(fields) > 0 {
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", fields)
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.EditSegment(r.Context(), u, id, *in.Version, in.Segment)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

// dismissUnmapped anlasilmayan bir ifadeyi kapatir (D72).
func (a campaignAPI) dismissUnmapped(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	index, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		WriteError(w, http.StatusNotFound, "not_found", "Boyle bir kayit yok", nil)
		return
	}
	var in versionBody
	if !readVersion(w, r, &in) {
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.DismissUnmapped(r.Context(), u, id, index, *in.Version)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

func (a campaignAPI) approve(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in versionBody
	if !readVersion(w, r, &in) {
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.Approve(r.Context(), u, id, *in.Version)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

func (a campaignAPI) reject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Version *int   `json:"version"`
		Reason  string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Version == nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var",
			map[string]string{"version": "zorunlu"})
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := a.svc.Reject(r.Context(), u, id, *in.Version, in.Reason)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

// content: POST /campaigns/{id}/content. On kosul hatalari JSON hata olarak
// doner; akis acildiktan sonra her sey SSE olayidir (bolum 9.2).
func (a campaignAPI) content(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var in versionBody
	if !readVersion(w, r, &in) {
		return
	}
	u, _ := UserFrom(r.Context())
	job, err := a.svc.PrepareContent(r.Context(), u, id, *in.Version)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}

	sse := newSSE(w)
	stop := sse.heartbeat(r.Context(), a.heartbeat)
	defer stop()
	err = job.Run(r.Context(), func(ev service.ContentEvent) {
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
func (a campaignAPI) start(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	var body map[string]json.RawMessage
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil || (len(bytes.TrimSpace(b)) > 0 && json.Unmarshal(b, &body) != nil) {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Istek govdesi gecerli JSON degil", nil)
		return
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
		WriteError(w, http.StatusUnprocessableEntity, "validation_error", "Eksik veya hatali alanlar var", bad)
		return
	}
	u, _ := UserFrom(r.Context())
	var c domain.Campaign
	if !scheduled {
		c, err = a.svc.Start(r.Context(), u, id)
	} else {
		var s string
		var at time.Time
		if json.Unmarshal(raw, &s) != nil {
			err = &service.ValidationError{Fields: map[string]string{"scheduled_at": "metin olmali"}}
		} else if at, err = time.Parse(time.RFC3339, s); err != nil {
			err = &service.ValidationError{Fields: map[string]string{"scheduled_at": "RFC 3339 olmali"}}
		} else {
			c, err = a.svc.Schedule(r.Context(), u, id, at)
		}
	}
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}

func (a campaignAPI) stop(w http.ResponseWriter, r *http.Request) {
	a.sendTransition(w, r, a.svc.Stop)
}

func (a campaignAPI) pause(w http.ResponseWriter, r *http.Request) {
	a.sendTransition(w, r, a.svc.Pause)
}

func (a campaignAPI) resume(w http.ResponseWriter, r *http.Request) {
	a.sendTransition(w, r, a.svc.Resume)
}

func (a campaignAPI) sendTransition(w http.ResponseWriter, r *http.Request,
	apply func(context.Context, domain.User, int64) (domain.Campaign, error)) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	if !emptyBody(w, r) {
		return
	}
	u, _ := UserFrom(r.Context())
	c, err := apply(r.Context(), u, id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	a.respond(w, r, http.StatusOK, c.ID)
}
