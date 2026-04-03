package utils

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// MaxBodySize is the maximum allowed request body size (1MB)
const MaxBodySize = 1 << 20

// DecodeJSON decodes a JSON request body into the given destination
func DecodeJSON(r *http.Request, dst interface{}) error {
	// Limit the request body size
	r.Body = http.MaxBytesReader(nil, r.Body, MaxBodySize)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}

	// Check for extra data after the JSON object
	if decoder.More() {
		return fmt.Errorf("body must contain only a single JSON object")
	}

	return nil
}

// DecodeJSONStrict decodes JSON with strict validation
func DecodeJSONStrict(body io.Reader, dst interface{}) error {
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

// EncodeJSON encodes the given data as JSON
func EncodeJSON(data interface{}) ([]byte, error) {
	return json.Marshal(data)
}

// EncodeJSONPretty encodes the given data as pretty-printed JSON
func EncodeJSONPretty(data interface{}) ([]byte, error) {
	return json.MarshalIndent(data, "", "  ")
}
