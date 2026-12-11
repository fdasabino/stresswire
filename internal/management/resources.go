package management

import (
	"fmt"
	"net/http"
	"slices"

	"github.com/stresswire/stresswire/internal/config"
	"github.com/stresswire/stresswire/internal/control"
)

func listResources[T any](w http.ResponseWriter, r *http.Request, rev uint64, collection []T) {
	offset, limit, ok := pagination(w, r, "offset", 128)
	if !ok {
		return
	}
	start := min(int(offset), len(collection))
	end := min(start+limit, len(collection))
	items := collection[start:end]
	if items == nil {
		items = []T{}
	}
	var next int
	if end < len(collection) {
		next = end
	}
	w.Header().Set("ETag", etag(rev))
	data(w, http.StatusOK, struct {
		Items []T `json:"items"`
		Next  int `json:"next_offset,omitzero"`
	}{items, next})
}

func indexService(list []config.ServiceDefinition, id string) int {
	return slices.IndexFunc(list, func(element config.ServiceDefinition) bool { return element.Name == id })
}

func indexScenario(list []config.ScenarioDefinition, id string) int {
	return slices.IndexFunc(list, func(element config.ScenarioDefinition) bool { return element.Name == id })
}

func (a *API) listServices(w http.ResponseWriter, r *http.Request) {
	view := a.control.View()
	listResources(w, r, view.Revision.ID, view.Document.Services)
}

func (a *API) listScenarios(w http.ResponseWriter, r *http.Request) {
	view := a.control.View()
	listResources(w, r, view.Revision.ID, view.Document.Scenarios)
}

func (a *API) getService(w http.ResponseWriter, r *http.Request) {
	view := a.control.View()
	i := indexService(view.Document.Services, r.PathValue("id"))
	if i < 0 {
		a.handleError(w, control.ErrNotFound)
		return
	}
	w.Header().Set("ETag", etag(view.Revision.ID))
	data(w, http.StatusOK, view.Document.Services[i])
}

func (a *API) getScenario(w http.ResponseWriter, r *http.Request) {
	view := a.control.View()
	i := indexScenario(view.Document.Scenarios, r.PathValue("id"))
	if i < 0 {
		a.handleError(w, control.ErrNotFound)
		return
	}
	w.Header().Set("ETag", etag(view.Revision.ID))
	data(w, http.StatusOK, view.Document.Scenarios[i])
}

func (a *API) createService(w http.ResponseWriter, r *http.Request) {
	a.writeService(w, r, true)
}

func (a *API) replaceService(w http.ResponseWriter, r *http.Request) {
	a.writeService(w, r, false)
}

func (a *API) writeService(w http.ResponseWriter, r *http.Request, create bool) {
	rev, ok := expectedRevision(w, r)
	if !ok {
		return
	}
	service, ok := readObject[config.ServiceDefinition](w, r)
	if !ok {
		return
	}
	id, action, status := r.PathValue("id"), "service_updated", http.StatusOK
	if create {
		id, action, status = service.Name, "service_created", http.StatusCreated
	}
	state, err := a.control.Mutate(r.Context(), rev, action, id, func(doc *config.Document) error {
		i := indexService(doc.Services, id)
		if create {
			if i >= 0 {
				return fmt.Errorf("%w: service already exists", control.ErrConflict)
			}
			doc.Services = append(doc.Services, service)
			return nil
		}
		if i < 0 {
			return control.ErrNotFound
		}
		if service.Name != id {
			return fmt.Errorf("%w: service name must match the path identifier", control.ErrInvalid)
		}
		doc.Services[i] = service
		return nil
	})
	if err != nil {
		a.handleError(w, err)
		return
	}
	resource(w, status, state.Revision.ID, "/services/"+id, service)
}

func (a *API) createScenario(w http.ResponseWriter, r *http.Request) {
	a.writeScenario(w, r, true)
}

func (a *API) replaceScenario(w http.ResponseWriter, r *http.Request) {
	a.writeScenario(w, r, false)
}

func (a *API) writeScenario(w http.ResponseWriter, r *http.Request, create bool) {
	rev, ok := expectedRevision(w, r)
	if !ok {
		return
	}
	scenario, ok := readObject[config.ScenarioDefinition](w, r)
	if !ok {
		return
	}
	id, action, status := r.PathValue("id"), "scenario_updated", http.StatusOK
	if create {
		id, action, status = scenario.Name, "scenario_created", http.StatusCreated
	}
	state, err := a.control.Mutate(r.Context(), rev, action, id, func(doc *config.Document) error {
		i := indexScenario(doc.Scenarios, id)
		if create {
			if i >= 0 {
				return fmt.Errorf("%w: scenario already exists", control.ErrConflict)
			}
			doc.Scenarios = append(doc.Scenarios, scenario)
			return nil
		}
		if i < 0 {
			return control.ErrNotFound
		}
		if scenario.Name != id {
			return fmt.Errorf("%w: scenario name must match the path identifier", control.ErrInvalid)
		}
		doc.Scenarios[i] = scenario
		return nil
	})
	if err != nil {
		a.handleError(w, err)
		return
	}
	resource(w, status, state.Revision.ID, "/scenarios/"+id, scenario)
}

func resource(w http.ResponseWriter, status int, revision uint64, path string, value any) {
	w.Header().Set("ETag", etag(revision))
	if status == http.StatusCreated {
		w.Header().Set("Location", prefix+path)
	}
	data(w, status, value)
}

func (a *API) deleteService(w http.ResponseWriter, r *http.Request) {
	a.editResource(w, r, "service_deleted", func(doc *config.Document, id string) error {
		i := indexService(doc.Services, id)
		if i < 0 {
			return control.ErrNotFound
		}
		for _, scenario := range doc.Scenarios {
			if scenario.Service == id {
				return fmt.Errorf("%w: service is referenced by a scenario", control.ErrConflict)
			}
		}
		doc.Services = slices.Delete(doc.Services, i, i+1)
		return nil
	})
}

func (a *API) deleteScenario(w http.ResponseWriter, r *http.Request) {
	a.editResource(w, r, "scenario_deleted", func(doc *config.Document, id string) error {
		i := indexScenario(doc.Scenarios, id)
		if i < 0 {
			return control.ErrNotFound
		}
		doc.Scenarios = slices.Delete(doc.Scenarios, i, i+1)
		return nil
	})
}

func (a *API) setScenarioEnabled(enabled bool) http.HandlerFunc {
	action := "scenario_deactivated"
	if enabled {
		action = "scenario_activated"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		a.editResource(w, r, action, func(doc *config.Document, id string) error {
			i := indexScenario(doc.Scenarios, id)
			if i < 0 {
				return control.ErrNotFound
			}
			doc.Scenarios[i].Enabled = enabled
			return nil
		})
	}
}

func (a *API) editResource(w http.ResponseWriter, r *http.Request, action string, edit func(*config.Document, string) error) {
	rev, ok := expectedRevision(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	view, err := a.control.Mutate(r.Context(), rev, action, id, func(doc *config.Document) error {
		return edit(doc, id)
	})
	if err != nil {
		a.handleError(w, err)
		return
	}
	committed(w, view.Revision.ID)
}
