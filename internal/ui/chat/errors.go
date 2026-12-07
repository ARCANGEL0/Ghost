package chat

import (
	"encoding/json"
	"strconv"
	"strings"
)

// apiError captures the fields providers commonly put in a JSON error body.
type apiError struct {
	Message string          `json:"message"`
	Title   string          `json:"title"`
	Type    string          `json:"type"`
	Detail  string          `json:"detail"`
	Error   string          `json:"error"`
	Code    json.RawMessage `json:"code"`
	Status  json.RawMessage `json:"status"`
}

// prettyErrorDetail turns a provider error body into readable text. Providers
// often return a JSON blob such as
//
//	{"message":"Service temporarily overloaded","type":"Overloaded","code":503}
//
// which is hard to scan in the chat view. When the body contains JSON we keep
// the useful message and append the status/code/type as a short suffix.
// Headings already shown elsewhere are dropped to avoid repeating the title.
// Anything that does not parse is returned unchanged.
func prettyErrorDetail(raw string, headings ...string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		return raw
	}

	var parsed apiError
	if err := json.Unmarshal([]byte(raw[start:end+1]), &parsed); err != nil {
		return raw
	}

	message := firstNonEmpty(parsed.Message, parsed.Detail, parsed.Error, parsed.Title)
	if message == "" {
		return raw
	}

	var meta []string
	if status := rawScalar(parsed.Status); status != "" {
		meta = append(meta, "HTTP "+status)
	}
	if code := rawScalar(parsed.Code); code != "" && code != rawScalar(parsed.Status) {
		meta = append(meta, "code "+code)
	}
	if parsed.Type != "" {
		meta = append(meta, parsed.Type)
	}

	// Avoid printing the same text twice when the provider title is already
	// rendered above the details.
	for _, heading := range headings {
		if strings.EqualFold(message, strings.TrimSpace(heading)) {
			return strings.Join(meta, ", ")
		}
	}

	if len(meta) > 0 {
		message += " (" + strings.Join(meta, ", ") + ")"
	}
	return message
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// rawScalar renders a JSON scalar (string or number) without its quotes.
func rawScalar(raw json.RawMessage) string {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" {
		return ""
	}
	if unquoted, err := strconv.Unquote(value); err == nil {
		return unquoted
	}
	return value
}
