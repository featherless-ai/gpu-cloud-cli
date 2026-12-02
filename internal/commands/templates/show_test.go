package templates

import (
	"testing"

	"featherless.ai/featherless-cloud/internal/api"
)

func TestTemplateCommand(t *testing.T) {
	cases := []struct {
		name string
		item api.Template
		want string
	}{
		{
			name: "own command",
			item: api.Template{Command: []string{"sleep", "infinity"}},
			want: "sleep infinity",
		},
		{
			name: "current version's image command",
			item: api.Template{Versions: []api.TemplateVersionOption{
				{Version: "0.23.0", DefaultCommand: []string{"vllm", "serve", "Qwen/Qwen3-4B"}},
				{Version: "0.22.0", DefaultCommand: []string{"vllm", "serve", "Qwen/Qwen3-1.7B"}},
			}},
			want: "vllm serve Qwen/Qwen3-4B (image default)",
		},
		{
			name: "nothing known",
			item: api.Template{Versions: []api.TemplateVersionOption{{Version: "0.23.0"}}},
			want: "-",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := templateCommand(tc.item); got != tc.want {
				t.Fatalf("templateCommand() = %q, want %q", got, tc.want)
			}
		})
	}
}
