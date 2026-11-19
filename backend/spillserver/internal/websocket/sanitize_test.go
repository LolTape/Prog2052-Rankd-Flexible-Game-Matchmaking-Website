package websocket

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// decodeJSON decodes JSON into a generic value so tests can compare payloads
// without depending on key order or on how characters are JSON-encoded.
func decodeJSON(t *testing.T, data []byte) any {
	t.Helper()

	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatalf("could not decode %s: %v", data, err)
	}
	return value
}

// TestEscapeChatPayloadEscapesStrings covers the payload shapes a client can send.
func TestEscapeChatPayloadEscapesStrings(t *testing.T) {
	tests := []struct {
		name    string
		payload string
		want    string
	}{
		{
			name:    "script tag in object",
			payload: `{"text":"<script>alert('x')</script>"}`,
			want:    `{"text":"&lt;script&gt;alert(&#39;x&#39;)&lt;/script&gt;"}`,
		},
		{
			name:    "event handler attribute",
			payload: `{"text":"<img src=x onerror=\"alert(1)\">"}`,
			want:    `{"text":"&lt;img src=x onerror=&#34;alert(1)&#34;&gt;"}`,
		},
		{
			name:    "plain string payload",
			payload: `"<b>hi</b>"`,
			want:    `"&lt;b&gt;hi&lt;/b&gt;"`,
		},
		{
			name:    "ampersand and quotes",
			payload: `"Tom & 'Jerry' say \"hi\""`,
			want:    `"Tom &amp; &#39;Jerry&#39; say &#34;hi&#34;"`,
		},
		{
			name:    "unicode-escaped angle brackets",
			payload: `"<script>"`,
			want:    `"&lt;script&gt;"`,
		},
		{
			name:    "strings inside arrays",
			payload: `["<i>a</i>","b",["<u>c</u>"]]`,
			want:    `["&lt;i&gt;a&lt;/i&gt;","b",["&lt;u&gt;c&lt;/u&gt;"]]`,
		},
		{
			name:    "deeply nested objects",
			payload: `{"a":{"b":{"c":["<svg onload=alert(1)>"]}}}`,
			want:    `{"a":{"b":{"c":["&lt;svg onload=alert(1)&gt;"]}}}`,
		},
		{
			name:    "object keys are escaped",
			payload: `{"<script>":"value"}`,
			want:    `{"&lt;script&gt;":"value"}`,
		},
		{
			name:    "already escaped text is escaped again",
			payload: `"&lt;b&gt;"`,
			want:    `"&amp;lt;b&amp;gt;"`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := escapeChatPayload(json.RawMessage(test.payload))
			if err != nil {
				t.Fatalf("escapeChatPayload returned error: %v", err)
			}
			if !reflect.DeepEqual(decodeJSON(t, got), decodeJSON(t, []byte(test.want))) {
				t.Errorf("payload = %s, want %s", got, test.want)
			}
		})
	}
}

// TestEscapeChatPayloadKeepsSafeContent ensures normal chat text and
// non-string values pass through unchanged.
func TestEscapeChatPayloadKeepsSafeContent(t *testing.T) {
	payloads := []string{
		`"hello there"`,
		`"hei på deg, æøå 😀"`,
		`""`,
		`{"text":"good game","sentAt":1700000000,"ratio":0.25,"big":12345678901234567890}`,
		`{"seen":true,"muted":false,"replyTo":null}`,
		`[1,2,3]`,
		`{}`,
		`[]`,
		`42`,
		`null`,
	}

	for _, payload := range payloads {
		t.Run(payload, func(t *testing.T) {
			got, err := escapeChatPayload(json.RawMessage(payload))
			if err != nil {
				t.Fatalf("escapeChatPayload returned error: %v", err)
			}
			if !reflect.DeepEqual(decodeJSON(t, got), decodeJSON(t, []byte(payload))) {
				t.Errorf("payload = %s, want it unchanged: %s", got, payload)
			}
		})
	}
}

// TestEscapeChatPayloadOutputHasNoRawMarkup checks the encoded bytes
// themselves never contain characters a browser could read as markup.
func TestEscapeChatPayloadOutputHasNoRawMarkup(t *testing.T) {
	got, err := escapeChatPayload(json.RawMessage(
		`{"text":"<script>alert('x')</script>","list":["<a href=\"javascript:alert(1)\">x</a>"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(string(got), "<>'") {
		t.Errorf("escaped payload still contains raw markup characters: %s", got)
	}
}

// TestEscapeChatPayloadEmpty ensures a chat message without a payload is not an error.
func TestEscapeChatPayloadEmpty(t *testing.T) {
	for _, payload := range []json.RawMessage{nil, {}} {
		got, err := escapeChatPayload(payload)
		if err != nil {
			t.Errorf("escapeChatPayload(%q) returned error: %v", payload, err)
		}
		if len(got) != 0 {
			t.Errorf("escapeChatPayload(%q) = %s, want empty", payload, got)
		}
	}
}

// TestEscapeChatPayloadRejectsInvalidJSON ensures broken payloads are refused
// instead of being relayed unescaped.
func TestEscapeChatPayloadRejectsInvalidJSON(t *testing.T) {
	payloads := []string{
		`<script>alert(1)</script>`,
		`{"text":`,
		`{"text":"unterminated}`,
		`"first" "second"`,
		`{"a":1}{"b":"<script>"}`,
		`{"a":1}]`,
	}

	for _, payload := range payloads {
		t.Run(payload, func(t *testing.T) {
			got, err := escapeChatPayload(json.RawMessage(payload))
			if err == nil {
				t.Errorf("escapeChatPayload accepted invalid payload, returned %s", got)
			}
		})
	}
}

// TestEscapeStrings checks the recursive walk directly on decoded values.
func TestEscapeStrings(t *testing.T) {
	input := map[string]any{
		"text":  "<b>",
		"count": json.Number("3"),
		"flag":  true,
		"none":  nil,
		"items": []any{"a&b", map[string]any{"inner": "'q'"}},
	}
	want := map[string]any{
		"text":  "&lt;b&gt;",
		"count": json.Number("3"),
		"flag":  true,
		"none":  nil,
		"items": []any{"a&amp;b", map[string]any{"inner": "&#39;q&#39;"}},
	}

	if got := escapeStrings(input); !reflect.DeepEqual(got, want) {
		t.Errorf("escapeStrings = %#v, want %#v", got, want)
	}
}
