package frontmatter

import (
	"reflect"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name       string
		in         string
		wantFields map[string]any
		wantBody   string
		wantErr    bool
	}{
		{
			name: "simple",
			in:   "---\nlayout: post\ntitle: Hi\n---\n\nbody here\n",
			wantFields: map[string]any{"layout": "post", "title": "Hi"},
			wantBody:   "\nbody here\n",
		},
		{
			name: "no front matter",
			in:   "just a body\n",
			wantFields: nil,
			wantBody:   "just a body\n",
		},
		{
			name: "list values (categories)",
			in:   "---\ncategories:\n  - project\ntags:\n  - implemented\n---\nbody\n",
			wantFields: map[string]any{
				"categories": []any{"project"},
				"tags":       []any{"implemented"},
			},
			wantBody: "body\n",
		},
		{
			name: "quoted empty string",
			in:   "---\nbaseurl: \"\"\n---\nbody\n",
			wantFields: map[string]any{"baseurl": ""},
			wantBody:   "body\n",
		},
		{
			name: "unterminated",
			in:   "---\nlayout: post\nbody without closing fence\n",
			wantErr: true,
		},
		{
			name: "body may start with --- after content",
			in:   "---\ntitle: X\n---\n\ntext\n\n---\n\nmore text\n",
			wantFields: map[string]any{"title": "X"},
			wantBody:   "\ntext\n\n---\n\nmore text\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fields, body, err := Split([]byte(tt.in))
			if tt.wantErr {
				if err == nil {
					t.Fatal("want error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("Split: %v", err)
			}
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
			if tt.wantFields == nil {
				if fields != nil {
					t.Errorf("fields = %v, want nil", fields)
				}
				return
			}
			for k, want := range tt.wantFields {
				got, ok := fields[k]
				if !ok || !reflect.DeepEqual(got, want) {
					t.Errorf("fields[%q] = %v (ok=%v), want %v", k, got, ok, want)
				}
			}
		})
	}
}
