package faults

import (
	"context"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Type string

const (
	HTTPError           Type = "http_error"
	Latency             Type = "latency"
	RateLimit           Type = "rate_limit"
	ResponseReplacement Type = "response_replacement"
	MalformedJSON       Type = "malformed_json"
)

// Definition is the configuration shared by the decoder and fault compiler.
type Definition struct {
	Type        Type           `yaml:"type" json:"type"`
	Probability *float64       `yaml:"probability,omitempty" json:"probability,omitempty"`
	Status      *int           `yaml:"status,omitempty" json:"status,omitempty"`
	Duration    *time.Duration `yaml:"duration,omitempty" json:"duration,omitempty"`
	RetryAfter  *int           `yaml:"retry_after,omitempty" json:"retry_after,omitempty"`
	Body        *string        `yaml:"body,omitempty" json:"body,omitempty"`
	ContentType *string        `yaml:"content_type,omitempty" json:"content_type,omitempty"`
}

type Fault struct {
	Type        Type
	Probability float64
	Status      int
	duration    time.Duration
	retryAfter  string
	body        string
	contentType string
}

func Compile(d Definition) (Fault, error) {
	f := Fault{Type: d.Type, Probability: 1, contentType: "text/plain; charset=utf-8"}
	if d.Probability != nil {
		f.Probability = *d.Probability
		if math.IsNaN(f.Probability) || f.Probability < 0 || f.Probability > 1 {
			return Fault{}, fmt.Errorf("probability must be a finite number between 0 and 1")
		}
	}
	if (d.Status != nil && d.Type != HTTPError && d.Type != ResponseReplacement) ||
		(d.Duration != nil && d.Type != Latency) || (d.RetryAfter != nil && d.Type != RateLimit) ||
		((d.Body != nil || d.ContentType != nil) && d.Type != ResponseReplacement) {
		return Fault{}, fmt.Errorf("contains fields that do not apply to the selected fault type")
	}
	switch d.Type {
	case HTTPError:
		if d.Status == nil || *d.Status < 400 || *d.Status > 599 {
			return Fault{}, fmt.Errorf("status must be between 400 and 599")
		}
		f.Status = *d.Status
		f.body = http.StatusText(f.Status)
		if f.body == "" {
			f.body = "Injected HTTP error"
		}
		f.body += "\n"
	case Latency:
		if d.Duration == nil || *d.Duration <= 0 || *d.Duration > 5*time.Minute {
			return Fault{}, fmt.Errorf("duration must be positive and at most 5m")
		}
		f.duration = *d.Duration
	case RateLimit:
		seconds := 1
		if d.RetryAfter != nil {
			seconds = *d.RetryAfter
		}
		if seconds < 0 || seconds > 86400 {
			return Fault{}, fmt.Errorf("retry_after must be between 0 and 86400 seconds")
		}
		f.Status = http.StatusTooManyRequests
		f.retryAfter = strconv.Itoa(seconds)
		f.body = "Too Many Requests\n"
	case ResponseReplacement:
		if d.Status == nil || *d.Status < 200 || *d.Status > 599 {
			return Fault{}, fmt.Errorf("status must be between 200 and 599")
		}
		f.Status = *d.Status
		if d.Body != nil {
			f.body = *d.Body
		}
		if len(f.body) > 64<<10 {
			return Fault{}, fmt.Errorf("body must be at most 64 KiB")
		}
		if f.body != "" && (f.Status == 204 || f.Status == 205 || f.Status == 304) {
			return Fault{}, fmt.Errorf("body must be empty for status %d", f.Status)
		}
		if d.ContentType != nil {
			if len(*d.ContentType) > 256 || strings.IndexFunc(*d.ContentType, func(c rune) bool { return c < ' ' || c == 127 }) >= 0 {
				return Fault{}, fmt.Errorf("content_type must be a valid media type of at most 256 bytes")
			}
			mediaType, _, err := mime.ParseMediaType(*d.ContentType)
			if err != nil || !strings.Contains(mediaType, "/") {
				return Fault{}, fmt.Errorf("content_type must be a valid media type")
			}
			f.contentType = *d.ContentType
		}
	case MalformedJSON:
		f.Status = http.StatusOK
		f.contentType = "application/json"
		f.body = `{"incomplete":`
	default:
		return Fault{}, fmt.Errorf("type must be http_error, latency, rate_limit, response_replacement, or malformed_json")
	}
	return f, nil
}

func (f Fault) Wait(ctx context.Context) error {
	timer := time.NewTimer(f.duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ctx.Err()
	}
}

func (f Fault) WriteResponse(w http.ResponseWriter, method string) error {
	w.Header().Set("Content-Type", f.contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if f.retryAfter != "" {
		w.Header().Set("Retry-After", f.retryAfter)
	}
	if f.Status != 204 && f.Status != 304 {
		w.Header().Set("Content-Length", strconv.Itoa(len(f.body)))
	}
	w.WriteHeader(f.Status)
	if method == http.MethodHead || f.body == "" {
		return nil
	}
	_, err := io.WriteString(w, f.body)
	return err
}
