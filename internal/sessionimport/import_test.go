package sessionimport

import "testing"

func TestSourcesIncludeCursorAndCline(t *testing.T) {
	want := map[string]string{
		"cursor": "Cursor CLI",
		"cline":  "Cline",
	}
	for _, source := range Sources() {
		if name, ok := want[source.ID]; ok {
			if source.Name != name {
				t.Fatalf("source %q: want name %q, got %q", source.ID, name, source.Name)
			}
			delete(want, source.ID)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing sources: %#v", want)
	}
}
