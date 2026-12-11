package management

import (
	"net/http"
)

func (a *API) getConfig(w http.ResponseWriter, _ *http.Request) {
	state := a.control.View()
	w.Header().Set("ETag", etag(state.Revision.ID))
	data(w, http.StatusOK, state.Document)
}

func (a *API) exportConfig(w http.ResponseWriter, _ *http.Request) {
	state := a.control.View()
	w.Header().Set("ETag", etag(state.Revision.ID))
	w.Header().Set("Content-Type", "application/yaml")
	w.Header().Set("Content-Disposition", `attachment; filename="stresswire.yaml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(state.YAML)
}

func (a *API) validate(w http.ResponseWriter, r *http.Request) {
	doc, ok := readYAML(w, r)
	if !ok {
		return
	}
	if err := a.control.ValidateImport(doc); err != nil {
		a.handleError(w, err)
		return
	}
	data(w, http.StatusOK, map[string]bool{"valid": true})
}

func (a *API) importConfig(w http.ResponseWriter, r *http.Request) {
	revision, ok := expectedRevision(w, r)
	if !ok {
		return
	}
	doc, ok := readYAML(w, r)
	if !ok {
		return
	}
	state, err := a.control.Import(r.Context(), revision, doc)
	if err != nil {
		a.handleError(w, err)
		return
	}
	committed(w, state.Revision.ID)
}

func committed(w http.ResponseWriter, rev uint64) {
	w.Header().Set("ETag", etag(rev))
	data(w, http.StatusOK, map[string]uint64{"revision": rev})
}
