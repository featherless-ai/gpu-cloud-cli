package instance

import (
	"testing"

	"featherless.ai/featherless-cloud/internal/api"
)

func TestStartCommand(t *testing.T) {
	vllm := api.Some(api.TemplateRef{Name: "vLLM (ROCm)"})
	serve := []string{"vllm", "serve", "Qwen/Qwen3-4B", "--port", "8000"}

	cases := []struct {
		name string
		item api.Instance
		want string
	}{
		{
			name: "own command",
			item: api.Instance{Template: vllm, Command: []string{"vllm", "serve", "zai-org/GLM-5.3"}, DefaultCommand: serve},
			want: "vllm serve zai-org/GLM-5.3",
		},
		{
			name: "template's command in its place",
			item: api.Instance{Template: vllm, Command: []string{}, DefaultCommand: serve},
			want: "vllm serve Qwen/Qwen3-4B --port 8000 (template default)",
		},
		{
			name: "template default not known",
			item: api.Instance{Template: vllm, Command: []string{}},
			want: "Template default",
		},
		{
			name: "custom image",
			item: api.Instance{Command: []string{}},
			want: "Image default",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := startCommand(tc.item); got != tc.want {
				t.Fatalf("startCommand() = %q, want %q", got, tc.want)
			}
		})
	}
}
