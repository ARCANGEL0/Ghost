package chat

import "testing"

func TestPrettyErrorDetail(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		headings []string
		want     string
	}{
		{
			name: "plain text is unchanged",
			in:   "pre_tool_use hook failed: boom",
			want: "pre_tool_use hook failed: boom",
		},
		{
			name: "json body keeps message and metadata",
			in:   `{"message":"Service temporarily overloaded","type":"Overloaded","code":503}`,
			want: "Service temporarily overloaded (code 503, Overloaded)",
		},
		{
			name: "status becomes http label",
			in:   `{"status":429,"title":"Too Many Requests"}`,
			want: "Too Many Requests (HTTP 429)",
		},
		{
			name:     "title duplicating heading is dropped",
			in:       `{"status":429,"title":"Too Many Requests"}`,
			headings: []string{"Too Many Requests"},
			want:     "HTTP 429",
		},
		{
			name:     "message differing from heading is kept",
			in:       `{"message":"The server is overloaded","code":503}`,
			headings: []string{"Service Unavailable"},
			want:     "The server is overloaded (code 503)",
		},
		{
			name: "json embedded in text",
			in:   `upstream said: {"message":"busy","code":500} thanks`,
			want: "busy (code 500)",
		},
		{
			name: "invalid json is unchanged",
			in:   `{"message":`,
			want: `{"message":`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := prettyErrorDetail(tt.in, tt.headings...); got != tt.want {
				t.Fatalf("prettyErrorDetail(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
