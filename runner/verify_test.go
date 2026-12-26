package runner

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/open-policy-agent/conftest/builtins"
	"github.com/open-policy-agent/opa/v1/cover"
)

const coveragePolicy = `package main

deny contains "no name" if {
	not input.name
}

deny contains "no owner" if {
	input.kind == "Service"
	not input.owner
}
`

const coverageTest = `package main

test_no_name if {
	deny["no name"] with input as {}
}
`

func writePolicies(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, contents := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatalf("write policy %q: %v", name, err)
		}
	}
	return dir
}

func TestVerifyCoverage(t *testing.T) {
	t.Parallel()

	dir := writePolicies(t, map[string]string{
		"deny.rego":      coveragePolicy,
		"deny_test.rego": coverageTest,
	})

	r := VerifyRunner{Policy: []string{dir}, RegoVersion: "v1", Coverage: true}
	results, _, err := r.Run(context.Background())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := results.ExitCode(); got != 0 {
		t.Fatalf("ExitCode() = %d, want 0", got)
	}

	report := r.CoverageReport()
	if report == nil {
		t.Fatal("CoverageReport() = nil, want a report")
	}
	if report.Coverage <= 0 || report.Coverage >= 100 {
		t.Errorf("Coverage = %v, want a partial coverage", report.Coverage)
	}

	policyFile := filepath.Join(dir, "deny.rego")
	if !report.IsCovered(policyFile, 4) {
		t.Error("line 4 is evaluated by the test, but is not covered")
	}
	if !report.Files[policyFile].IsNotCovered(9) {
		t.Error("line 9 is never evaluated, but is not reported as not covered")
	}
}

func TestVerifyCoverageOfCustomBuiltins(t *testing.T) {
	t.Parallel()

	dir := writePolicies(t, map[string]string{
		"deny.rego": coveragePolicy,
		"deny_test.rego": `package main

test_no_owner if {
	cfg := parse_config("yaml", "{name: a, kind: Service}")
	deny["no owner"] with input as cfg
}

test_no_name if {
	deny["no name"] with input as {}
}
`,
	})

	r := VerifyRunner{Policy: []string{dir}, RegoVersion: "v1", Threshold: 100}
	if _, _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := r.CoverageReport().Coverage; got != 100 {
		t.Errorf("Coverage = %v, want 100", got)
	}
	if err := r.CheckThreshold(); err != nil {
		t.Errorf("CheckThreshold() error = %v, want nil when the coverage equals the threshold", err)
	}
}

func TestVerifyCoverageOfReusedRunner(t *testing.T) {
	t.Parallel()

	dir := writePolicies(t, map[string]string{
		"deny.rego":      coveragePolicy,
		"deny_test.rego": coverageTest,
	})

	r := VerifyRunner{Policy: []string{dir}, RegoVersion: "v1", Coverage: true}
	if _, _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	r.Policy = []string{filepath.Join(dir, "missing")}
	if _, _, err := r.Run(context.Background()); err == nil {
		t.Fatal("Run() error = nil, want an error")
	}
	if got := r.CoverageReport(); got != nil {
		t.Errorf("CoverageReport() = %v after a failed run, want nil", got)
	}

	r.Policy, r.Coverage = []string{dir}, false
	if _, _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := r.CoverageReport(); got != nil {
		t.Errorf("CoverageReport() = %v after a run without coverage, want nil", got)
	}
}

func TestVerifyWithoutCoverage(t *testing.T) {
	t.Parallel()

	dir := writePolicies(t, map[string]string{
		"deny.rego":      coveragePolicy,
		"deny_test.rego": coverageTest,
	})

	r := VerifyRunner{Policy: []string{dir}, RegoVersion: "v1"}
	if _, _, err := r.Run(context.Background()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got := r.CoverageReport(); got != nil {
		t.Errorf("CoverageReport() = %v, want nil", got)
	}
	if err := r.CheckThreshold(); err != nil {
		t.Errorf("CheckThreshold() error = %v, want nil", err)
	}
}

func TestVerifyThreshold(t *testing.T) {
	t.Parallel()

	dir := writePolicies(t, map[string]string{
		"deny.rego":      coveragePolicy,
		"deny_test.rego": coverageTest,
	})

	tests := []struct {
		name      string
		threshold float64
		wantErr   bool
	}{
		{name: "coverage above the threshold", threshold: 10},
		{name: "coverage below the threshold", threshold: 100, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := VerifyRunner{Policy: []string{dir}, RegoVersion: "v1", Threshold: tt.threshold}
			if _, _, err := r.Run(context.Background()); err != nil {
				t.Fatalf("Run() error = %v", err)
			}

			err := r.CheckThreshold()
			if !tt.wantErr {
				if err != nil {
					t.Errorf("CheckThreshold() error = %v, want nil", err)
				}
				return
			}

			var thresholdErr *cover.CoverageThresholdError
			if !errors.As(err, &thresholdErr) {
				t.Fatalf("CheckThreshold() error = %v, want a CoverageThresholdError", err)
			}
			if want := filepath.Join(dir, "deny.rego") + ":"; !strings.Contains(err.Error(), want) {
				t.Errorf("CheckThreshold() error = %q, want it to list lines of %q", err, want)
			}
		})
	}
}

func TestVerifyCoverageInvalidOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		runner VerifyRunner
	}{
		{name: "negative threshold", runner: VerifyRunner{Threshold: -1}},
		{name: "threshold above 100", runner: VerifyRunner{Threshold: 101}},
		{name: "threshold is not a number", runner: VerifyRunner{Threshold: math.NaN()}},
		{name: "coverage with trace", runner: VerifyRunner{Coverage: true, Trace: true}},
		{name: "coverage with report", runner: VerifyRunner{Coverage: true, Report: ReportFails}},
		{name: "threshold with var-values", runner: VerifyRunner{Threshold: 80, VarValues: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := writePolicies(t, map[string]string{"deny_test.rego": "package main\n\ntest_ok if true\n"})
			tt.runner.Policy = []string{dir}
			tt.runner.RegoVersion = "v1"

			if _, _, err := tt.runner.Run(context.Background()); err == nil {
				t.Error("Run() error = nil, want an error")
			}
		})
	}
}
