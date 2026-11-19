package websocket

import (
	"bytes"
	"encoding/json"
	"errors"
	"html"
	"io"
)

// escapeChatPayload HTML-escapes every string value in a chat payload so the
// opponent doesnt get postetnialy dangerous scripts
func escapeChatPayload(payload json.RawMessage) (json.RawMessage, error) {
	if len(payload) == 0 {
		return payload, nil
	}

	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.UseNumber() // keep numbers exactly as the client sent them

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	// Reject trailing data after the first JSON value.
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after chat payload")
	}

	return json.Marshal(escapeStrings(value))
}

// escapeStrings walks a decoded JSON value and escapes all strings in it.
func escapeStrings(value any) any {
	switch v := value.(type) {
	case string:
		return html.EscapeString(v)
	case []any:
		for i, item := range v {
			v[i] = escapeStrings(item)
		}
		return v
	case map[string]any:
		escaped := make(map[string]any, len(v))
		for key, item := range v {
			escaped[html.EscapeString(key)] = escapeStrings(item)
		}
		return escaped
	default:
		return v
	}
}
