package commands

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/spf13/cobra"

	"featherless.ai/featherless-cloud/internal/api"
	"featherless.ai/featherless-cloud/internal/commands/shared"
	"featherless.ai/featherless-cloud/internal/config"
	"featherless.ai/featherless-cloud/internal/output"
)

// jobJSON is the TypeScript tests' JOB fixture.
const jobJSON = `{
	"id": "4d3af7b0-3498-48b3-ab3f-af81ef246cd6",
	"shortId": "vgjggsynrr",
	"name": "capture",
	"state": "running",
	"computeType": "cpu",
	"computeSku": "cpu.general.2vcpu",
	"gpuCount": 0,
	"resources": {"gpuModel": null, "gpuMemoryGiB": null, "cpuCores": 2, "memoryGiB": 8},
	"ephemeralDiskGiB": 20,
	"command": ["/bin/sh", "-c", "echo one; echo two"],
	"workingDirectory": "/workspace",
	"environment": [],
	"timeoutSeconds": 120,
	"preemptionRetries": 0,
	"attemptNumber": 1,
	"attempts": [{
		"number": 1, "state": "running", "scheduledAt": "2026-09-04T12:29:41.000Z", "startedAt": "2026-09-04T12:29:43.109Z", "finishedAt": null, "exitCode": null, "containerRunId": null
	}],
	"retainLogs": true,
	"logsComplete": false,
	"logsTruncated": false,
	"exitCode": null,
	"statusReason": null,
	"statusMessage": null,
	"scheduledAt": "2026-09-04T12:29:41.000Z",
	"startedAt": "2026-09-04T12:29:43.109Z",
	"finishedAt": null,
	"costMicrosPerHour": "82740",
	"image": {"source": "custom", "reference": "docker.io/library/alpine@sha256:abc"},
	"networkVolumeMounts": [],
	"createdAt": "2026-09-04T12:29:39.833Z",
	"updatedAt": "2026-09-04T12:29:43.109Z"
}`

func jobFixture(t *testing.T, state api.RunJobState, exitCode *int) api.RunJob {
	t.Helper()
	var job api.RunJob

	if err := json.Unmarshal([]byte(jobJSON), &job); err != nil {
		t.Fatal(err)
	}

	job.State = state
	job.ExitCode = exitCode

	return job
}

func TestJobClientReturnsTheRemoteProcessExitCode(t *testing.T) {
	cases := []struct {
		state    api.RunJobState
		exitCode *int
		want     int
	}{
		{api.JobSucceeded, new(0), 0},
		{api.JobFailed, new(37), 37},
		{api.JobTimedOut, nil, 124},
		{api.JobCancelled, nil, 130},
	}

	for _, c := range cases {
		job := jobFixture(t, c.state, c.exitCode)

		if got := remoteExitCode(job); got != c.want {
			t.Errorf("%s: remoteExitCode = %d, want %d", c.state, got, c.want)
		}
	}
}

// submitDetached runs exec --detach against an API that answers the submission
// with submitted and the queue with queue, and returns what it printed and how
// often it read the queue.
func submitDetached(t *testing.T, submitted api.RunJob, queue api.RunJobQueue) (string, string, int) {
	t.Helper()
	t.Setenv("FEATHERLESS_CLOUD_CONSOLE_URL", "https://console.example")
	queueReads := 0

	cloud := &fakeCloud{
		pricing: func(workload api.Workload) ([]api.PriceRate, error) {
			rate := api.PriceRate{SKU: "run-job.cpu.general.2vcpu", ResourceType: "run-job.cpu", Unit: api.UnitVCPUHour, Resources: &api.Resources{CPUCores: 2}}
			return []api.PriceRate{rate}, nil
		},
		createJob: func(body api.CreateRunJobBody) (api.RunJob, error) {
			return submitted, nil
		},
		jobQueue: func() (api.RunJobQueue, error) {
			queueReads++
			return queue, nil
		},
	}

	var stdout, stderr bytes.Buffer

	swap(t, &shared.ResolveAuth, func(profile string) (config.ResolvedAuth, error) {
		return config.ResolvedAuth{APIBase: "https://api.example", APIKey: "key", Profile: "work"}, nil
	})
	swap(t, &shared.NewCloud, func(apiBase, apiKey string) api.Cloud { return cloud })
	swap(t, &shared.NewContext, func(cmd *cobra.Command) *output.Context {
		ctx := output.FromCommand(cmd)
		ctx.Stdout = &stdout
		ctx.Stderr = &stderr

		return ctx
	})

	err := execute("--non-interactive", "exec", "--detach", "--no-config-file", "--image", "alpine:3.20", "--cpu-cores", "2", "--", "true")

	if err != nil {
		t.Fatal(err)
	}

	return stdout.String(), stderr.String(), queueReads
}

func TestExecSaysWhatCreditARunJobWaitingForCreditNeeds(t *testing.T) {
	waitingFor := func(reason string, creditRequired *string) api.RunJob {
		job := jobFixture(t, api.JobQueued, nil)
		job.StatusReason = &reason
		job.CreditRequiredMicros = creditRequired

		return job
	}

	forADay := waitingFor("queue_credit", new("60107517"))
	forADay.TimeoutSeconds = 86400

	enforced := api.RunJobQueue{Waiting: 1, QueueLimit: 1000, AvailableCreditMicros: api.Some("9833332")}
	unenforced := api.RunJobQueue{Waiting: 1, QueueLimit: 1000}
	warning := func(timeLimit string) string {
		return "Warning: Run Job vgjggsynrr is waiting for credit. Credit must cover the full " + timeLimit + " time limit. Add $50.28 more at https://console.example/billing to start this job.\n"
	}

	cases := []struct {
		name           string
		submitted      api.RunJob
		queue          api.RunJobQueue
		wantStderr     string
		wantQueueReads int
	}{
		{"short of credit", waitingFor("queue_credit", new("60107517")), enforced, warning("2 min"), 1},
		{"short of credit for a day", forADay, enforced, warning("24 h"), 1},
		{"waiting for capacity", waitingFor("queue_capacity", new("60107517")), enforced, "", 0},
		{"an API that does not say what it needs", waitingFor("queue_credit", nil), enforced, "", 0},
		{"credit that does not hold Run Jobs back", waitingFor("queue_credit", new("60107517")), unenforced, "", 1},
		{"credit that covers it by now", waitingFor("queue_credit", new("9833332")), enforced, "", 1},
	}

	for _, c := range cases {
		stdout, stderr, queueReads := submitDetached(t, c.submitted, c.queue)

		if stdout != "vgjggsynrr\n" {
			t.Errorf("%s: stdout %q, want the short id alone", c.name, stdout)
		}

		if stderr != c.wantStderr {
			t.Errorf("%s: stderr %q, want %q", c.name, stderr, c.wantStderr)
		}

		if queueReads != c.wantQueueReads {
			t.Errorf("%s: read the queue %d times, want %d", c.name, queueReads, c.wantQueueReads)
		}
	}
}

func TestRoundUpToCentNeverRoundsAnAmountDown(t *testing.T) {
	cases := map[int64]int64{60_107_517: 60_110_000, 60_100_000: 60_100_000, 1: 10_000, -4_999: 0, -15_000: -10_000}

	for micros, want := range cases {
		if got := roundUpToCent(micros); got != want {
			t.Errorf("roundUpToCent(%d) = %d, want %d", micros, got, want)
		}
	}
}
