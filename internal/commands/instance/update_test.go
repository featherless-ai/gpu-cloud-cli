package instance

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"featherless.ai/featherless-cloud/internal/api"
)

// updateWithEnvironment runs instance update against an instance with A=1 and
// B=1 and returns the environment of each update it sent.
func updateWithEnvironment(t *testing.T, args ...string) ([][]api.EnvVar, *session, error) {
	t.Helper()

	instance := api.Instance{
		ID:          "0b5c5f7e-2a4c-4f3e-9a51-6f0f7d2c1e8a",
		ShortID:     "rcsrvch012",
		Name:        "trainer",
		State:       api.InstanceStopped,
		Environment: []api.EnvVar{{Name: "A", Value: "1"}, {Name: "B", Value: "1"}},
	}

	var sent [][]api.EnvVar

	cloud := &fakeCloud{
		getInstance: func(id string) (api.Instance, error) {
			return instance, nil
		},
		patchInstance: func(id string, body api.UpdateInstanceBody) (api.Instance, error) {
			sent = append(sent, body.Environment)
			return instance, nil
		},
	}

	recorded := isolate(t, cloud)
	err := run(append([]string{"instance", "update", instance.ShortID}, args...)...)

	return sent, recorded, err
}

func TestUpdateEnvSetsTheTypedVariablesAndKeepsTheOthers(t *testing.T) {
	sent, _, err := updateWithEnvironment(t, "--env", "B=2", "--env", "C=3")
	want := [][]api.EnvVar{{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}, {Name: "C", Value: "3"}}}

	if err != nil || !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %#v, %v; want %#v", sent, err, want)
	}
}

func TestUpdateRemoveEnvDropsOnlyThoseVariables(t *testing.T) {
	sent, _, err := updateWithEnvironment(t, "--remove-env", "A")
	want := [][]api.EnvVar{{{Name: "B", Value: "1"}}}

	if err != nil || !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %#v, %v; want %#v", sent, err, want)
	}
}

func TestUpdateRemovingEveryVariableSendsAnEmptyList(t *testing.T) {
	sent, _, err := updateWithEnvironment(t, "--remove-env", "A", "--remove-env", "B")
	want := [][]api.EnvVar{{}}

	if err != nil || !reflect.DeepEqual(sent, want) {
		t.Errorf("sent %#v, %v; want %#v", sent, err, want)
	}
}

// An unchanged environment would still restart a running instance.
func TestUpdateEnvThatChangesNothingSendsNoUpdate(t *testing.T) {
	sent, recorded, err := updateWithEnvironment(t, "--env", "A=1", "--remove-env", "MISSING")

	if len(sent) != 0 {
		t.Errorf("sent %#v, want no update", sent)
	}

	if err == nil || !strings.Contains(recorded.stderr.String(), "Nothing to update.") {
		t.Errorf("error %v, stderr %q; want Nothing to update.", err, recorded.stderr.String())
	}
}

func TestUpdateWithoutEnvFlagsSendsNoEnvironment(t *testing.T) {
	var sent []api.UpdateInstanceBody

	cloud := &fakeCloud{
		getInstance: func(id string) (api.Instance, error) {
			return api.Instance{}, errors.New("fetched the instance")
		},
		patchInstance: func(id string, body api.UpdateInstanceBody) (api.Instance, error) {
			sent = append(sent, body)
			return api.Instance{ShortID: id, Name: "renamed"}, nil
		},
	}

	isolate(t, cloud)
	err := run("instance", "update", "rcsrvch012", "--name", "renamed")

	if err != nil || len(sent) != 1 || sent[0].Environment != nil {
		t.Errorf("sent %#v, %v; want one update without an environment", sent, err)
	}
}
