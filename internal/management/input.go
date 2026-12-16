package management

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"

	"github.com/fdasabino/stresswire/internal/config"
	"github.com/fdasabino/stresswire/internal/storage"
	"github.com/fdasabino/stresswire/internal/telemetry"
)

func readBody(w http.ResponseWriter, r *http.Request, mediaType string, limit int64) ([]byte, bool) {
	values := r.Header.Values("Content-Type")
	if len(values) != 1 || len(r.Header.Values("Content-Encoding")) != 0 {
		fail(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "expected an uncompressed "+mediaType+" body")
		return nil, false
	}
	actual, params, err := mime.ParseMediaType(values[0])
	if err != nil || actual != mediaType || (len(params) != 0 && (len(params) != 1 || params["charset"] != "utf-8")) {
		fail(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "expected an uncompressed "+mediaType+" body")
		return nil, false
	}
	if r.ContentLength > limit {
		fail(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds the allowed size")
		return nil, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	var sizeErr *http.MaxBytesError
	if errors.As(err, &sizeErr) {
		fail(w, http.StatusRequestEntityTooLarge, "body_too_large", "request body exceeds the allowed size")
		return nil, false
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "invalid_body", "could not read request body")
		return nil, false
	}
	return body, true
}

func decodeObject(body []byte, target any) bool {
	body = bytes.TrimLeft(body, " \t\r\n")
	if len(body) == 0 || body[0] != '{' {
		return false
	}
	// The catalog has no explicit null values. Check nesting here before
	// semantic decoding to bound the shape of untrusted input.
	decoder := jsontext.NewDecoder(bytes.NewReader(body))
	for {
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || token.Kind() == 'n' || decoder.StackDepth() > 32 {
			return false
		}
	}
	return json.Unmarshal(body, target, config.JSONOptions()) == nil
}

func readObject[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var result T
	body, ok := readBody(w, r, "application/json", config.MaxDocumentSize)
	if !ok {
		return result, false
	}
	if !decodeObject(body, &result) {
		fail(w, http.StatusBadRequest, "invalid_json", "expected one JSON object with valid, unique and documented fields")
		return result, false
	}
	return result, true
}

func readYAML(w http.ResponseWriter, r *http.Request) (config.Document, bool) {
	body, ok := readBody(w, r, "application/yaml", config.MaxDocumentSize)
	if !ok {
		return config.Document{}, false
	}
	doc, err := config.ParseDocument(bytes.NewReader(body))
	if err != nil {
		// Parser errors can include the submitted contents.
		fail(w, http.StatusBadRequest, "invalid_yaml", "expected one valid YAML configuration mapping with documented fields")
		return config.Document{}, false
	}
	return doc, true
}

func pagination(w http.ResponseWriter, r *http.Request, key string, maxCursor uint64) (uint64, int, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	return paginateQuery(w, query, err, key, maxCursor)
}

func paginateQuery(w http.ResponseWriter, query url.Values, err error, key string, maxCursor uint64) (uint64, int, bool) {
	cursor, cursorOK := queryInteger(query, key, 0, 0, maxCursor)
	limit, limitOK := queryInteger(query, "limit", 50, 1, telemetry.MaxEventPage)
	for name := range query {
		if name != key && name != "limit" {
			err = errors.New("unknown query parameter")
		}
	}
	if err != nil || !cursorOK || !limitOK {
		fail(w, http.StatusBadRequest, "invalid_query", "invalid pagination parameters")
		return 0, 0, false
	}
	return cursor, int(limit), true
}

func queryInteger(query url.Values, key string, fallback, lower, upper uint64) (uint64, bool) {
	values := query[key]
	if len(values) == 0 {
		return fallback, true
	}
	if len(values) != 1 {
		return 0, false
	}
	value, err := strconv.ParseUint(values[0], 10, 64)
	return value, err == nil && value >= lower && value <= upper
}

func (a *API) events(w http.ResponseWriter, r *http.Request) {
	after, limit, ok := pagination(w, r, "after", ^uint64(0))
	if ok {
		data(w, http.StatusOK, a.recent.Read(after, limit))
	}
}

func (a *API) revisions(w http.ResponseWriter, r *http.Request) {
	before, limit, ok := pagination(w, r, "before", storage.MaxRevision)
	if !ok {
		return
	}
	items, err := a.control.History(r.Context(), before, limit+1)
	if err != nil {
		a.handleError(w, err)
		return
	}
	var next uint64
	if len(items) > limit {
		items = items[:limit]
		next = items[limit-1].ID
	}
	data(w, http.StatusOK, struct {
		Items []storage.Revision `json:"items"`
		Next  uint64             `json:"next_before,omitzero"`
	}{items, next})
}
