package templates

import (
	"context"
	"encoding/json"
	"io"
	"reflect"
	"testing"

	"github.com/spf13/cobra"

	"featherless.ai/featherless-cloud/internal/api"
	"featherless.ai/featherless-cloud/internal/commands/shared"
	"featherless.ai/featherless-cloud/internal/config"
	"featherless.ai/featherless-cloud/internal/output"
)

var (
	official = api.Template{
		ID:          "5d0c8f43-31a9-4c6e-9a9b-0d6f0b7f6c11",
		ShortID:     "bbbbbbbbbb",
		Name:        "vLLM",
		Official:    true,
		Environment: []api.EnvVar{{Name: "HF_HOME", Value: "/workspace/hf"}, {Name: "PORT", Value: "8000"}},
	}
	trainer = api.Template{
		ID:          "8e2f6a51-7c3b-4d1e-8f2a-9b4c6d7e8f90",
		ShortID:     "cccccccccc",
		Name:        "trainer",
		CanEdit:     true,
		Environment: []api.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Value: "1"}},
		SecretNames: []string{"TOKEN", "OLD"},
	}
)

// templateCloud lists the official vLLM template and trainer, and records
// each template body sent.
type templateCloud struct {
	api.Cloud
	sent []api.TemplateBody
}

func (c *templateCloud) Templates(ctx context.Context) ([]api.Template, error) {
	return []api.Template{official, trainer}, nil
}

func (c *templateCloud) CreateTemplate(ctx context.Context, body api.TemplateBody) (api.Template, error) {
	c.sent = append(c.sent, body)
	return trainer, nil
}

func (c *templateCloud) UpdateTemplate(ctx context.Context, id string, body api.TemplateBody) (api.Template, error) {
	c.sent = append(c.sent, body)
	return trainer, nil
}

// sent runs a templates command and returns each body it sent.
func sent(t *testing.T, args ...string) ([]api.TemplateBody, error) {
	t.Helper()
	cloud := &templateCloud{}

	resolveAuth, newCloud, newContext := shared.ResolveAuth, shared.NewCloud, shared.NewContext

	t.Cleanup(func() {
		shared.ResolveAuth, shared.NewCloud, shared.NewContext = resolveAuth, newCloud, newContext
	})

	shared.ResolveAuth = func(profile string) (config.ResolvedAuth, error) {
		return config.ResolvedAuth{APIBase: "https://api.example", APIKey: "key", Profile: "work"}, nil
	}

	shared.NewCloud = func(apiBase, apiKey string) api.Cloud { return cloud }

	shared.NewContext = func(cmd *cobra.Command) *output.Context {
		ctx := output.FromCommand(cmd)
		ctx.Stdout = io.Discard
		ctx.Stderr = io.Discard

		return ctx
	}

	root := &cobra.Command{Use: "featherless-cloud", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)
	root.AddCommand(Command())
	root.SetArgs(append([]string{"templates"}, args...))
	err := root.Execute()

	return cloud.sent, err
}

// sentEnvironment returns the environment of each body a templates command sent.
func sentEnvironment(t *testing.T, args ...string) ([][]api.EnvVar, error) {
	t.Helper()
	bodies, err := sent(t, args...)
	environments := make([][]api.EnvVar, len(bodies))

	for i, body := range bodies {
		environments[i] = body.Environment
	}

	return environments, err
}

// sentSecrets returns the secrets of each body a templates command sent, as
// JSON, since a saved secret is kept by sending its name without a value.
func sentSecrets(t *testing.T, args ...string) ([]string, error) {
	t.Helper()
	bodies, err := sent(t, args...)
	secrets := make([]string, len(bodies))

	for i, body := range bodies {
		encoded, marshalErr := json.Marshal(body.Secrets)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}

		secrets[i] = string(encoded)
	}

	return secrets, err
}

func TestTemplatesUpdateEnvMergesIntoTheSavedVariables(t *testing.T) {
	got, err := sentEnvironment(t, "update", trainer.ShortID, "--env", "B=2", "--env", "C=3", "--remove-env", "A")
	want := [][]api.EnvVar{{{Name: "B", Value: "2"}, {Name: "C", Value: "3"}}}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %#v, %v; want %#v", got, err, want)
	}
}

func TestTemplatesUpdateEnvThatChangesNothingIsNothingToChange(t *testing.T) {
	got, err := sentEnvironment(t, "update", trainer.ShortID, "--env", "A=1")

	if len(got) != 0 || err == nil || err.Error() != "Nothing to change. Pass the settings to change, as for templates create." {
		t.Errorf("sent %#v, %v; want nothing to change", got, err)
	}
}

func TestTemplatesEnvMergesIntoTheOfficialTemplatesVariables(t *testing.T) {
	want := [][]api.EnvVar{{{Name: "HF_HOME", Value: "/data"}, {Name: "PORT", Value: "8000"}, {Name: "X", Value: "1"}}}

	for _, args := range [][]string{
		{"create", "server", "--template", official.ShortID, "--env", "X=1", "--env", "HF_HOME=/data"},
		{"update", trainer.ShortID, "--template", official.ShortID, "--env", "X=1", "--env", "HF_HOME=/data"},
	} {
		t.Run(args[0], func(t *testing.T) {
			got, err := sentEnvironment(t, args...)

			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("sent %#v, %v; want %#v", got, err, want)
			}
		})
	}
}

func TestTemplatesCreateEnvWithoutABaseSendsOnlyTheTypedVariables(t *testing.T) {
	got, err := sentEnvironment(t, "create", "server", "--image", "ghcr.io/acme/server:1", "--env", "X=1")
	want := [][]api.EnvVar{{{Name: "X", Value: "1"}}}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %#v, %v; want %#v", got, err, want)
	}
}

func TestTemplatesUpdateSecretKeepsTheSavedSecretsByName(t *testing.T) {
	got, err := sentSecrets(t, "update", trainer.ShortID, "--secret", "KEY=x")
	want := []string{`[{"name":"TOKEN"},{"name":"OLD"},{"name":"KEY","value":"x"}]`}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, %v; want %q", got, err, want)
	}
}

func TestTemplatesUpdateSecretOverridesAndRemovesByName(t *testing.T) {
	got, err := sentSecrets(t, "update", trainer.ShortID, "--secret", "TOKEN=new", "--remove-secret", "OLD")
	want := []string{`[{"name":"TOKEN","value":"new"}]`}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, %v; want %q", got, err, want)
	}
}

func TestTemplatesUpdateRemovingEverySecretSendsAnEmptyList(t *testing.T) {
	got, err := sentSecrets(t, "update", trainer.ShortID, "--remove-secret", "TOKEN", "--remove-secret", "OLD")
	want := []string{`[]`}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, %v; want %q", got, err, want)
	}
}

func TestTemplatesUpdateRemovingAMissingSecretIsNothingToChange(t *testing.T) {
	got, err := sentSecrets(t, "update", trainer.ShortID, "--remove-secret", "MISSING")

	if len(got) != 0 || err == nil || err.Error() != "Nothing to change. Pass the settings to change, as for templates create." {
		t.Errorf("sent %q, %v; want nothing to change", got, err)
	}
}

func TestTemplatesCreateSecretSendsTheTypedSecrets(t *testing.T) {
	got, err := sentSecrets(t, "create", "server", "--image", "ghcr.io/acme/server:1", "--secret", "KEY=x")
	want := []string{`[{"name":"KEY","value":"x"}]`}

	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("sent %q, %v; want %q", got, err, want)
	}
}
