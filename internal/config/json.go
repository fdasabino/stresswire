package config

import (
	"encoding/json/v2"
	"time"
)

var jsonOptions = json.JoinOptions(
	json.RejectUnknownMembers(true),
	json.WithMarshalers(json.MarshalFunc(func(d time.Duration) ([]byte, error) {
		return json.Marshal(d.String())
	})),
	json.WithUnmarshalers(json.UnmarshalFunc(func(data []byte, d *time.Duration) error {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		value, err := time.ParseDuration(text)
		if err != nil {
			return err
		}
		*d = value
		return nil
	})),
)

// JSONOptions uses Go duration strings in managed configuration and events.
func JSONOptions() json.Options {
	return jsonOptions
}
