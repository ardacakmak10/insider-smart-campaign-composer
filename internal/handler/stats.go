package handler

import "net/http"

// stats kampanyanin dashboard ozetini yazar (bolum 8).
func (a campaignAPI) stats(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, "id")
	if !ok {
		return
	}
	st, err := a.statsSvc.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, a.log, err)
		return
	}
	WriteJSON(w, http.StatusOK, st)
}
