package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/open-policy-agent/conftest/output"
	"github.com/open-policy-agent/conftest/policy"
	"github.com/open-policy-agent/opa/v1/cover"
	"github.com/open-policy-agent/opa/v1/tester"
	"github.com/open-policy-agent/opa/v1/topdown"
)

// VerifyRunner is the runner for the Verify command, executing
// Rego policy unit-tests.
type VerifyRunner struct {
	Capabilities      string
	RegoVersion       string `mapstructure:"rego-version"`
	Policy            []string
	Data              []string
	Output            string
	NoColor           bool `mapstructure:"no-color"`
	Trace             bool
	Strict            bool
	Report            string
	Quiet             bool
	ShowBuiltinErrors bool `mapstructure:"show-builtin-errors"`
	VarValues         bool `mapstructure:"var-values"`
	Namespace         []string
	Coverage          bool
	Threshold         float64

	coverageReport *cover.Report
}

const (
	ReportFull  = "full"
	ReportNotes = "notes"
	ReportFails = "fails"
)

// Run executes the Rego tests for the given policies.
func (r *VerifyRunner) Run(ctx context.Context) (output.CheckResults, []*tester.Result, error) {
	if err := r.validateCoverageOptions(); err != nil {
		return nil, nil, err
	}
	if r.isCoverageOn() {
		r.coverageReport = nil
	}

	capabilities, err := policy.LoadCapabilities(r.Capabilities)
	if err != nil {
		return nil, nil, fmt.Errorf("load capabilities: %w", err)
	}
	opts := policy.CompilerOptions{
		Strict:       r.Strict,
		RegoVersion:  r.RegoVersion,
		Capabilities: capabilities,
	}
	engine, err := policy.LoadWithData(r.Policy, r.Data, opts)
	if err != nil {
		return nil, nil, fmt.Errorf("load: %w", err)
	}

	// Traces should be enabled when Trace or Report options are on
	enableTracing := r.Trace || r.IsReportOptionOn() || r.VarValues
	if enableTracing {
		engine.EnableTracing()
	}

	runner := tester.NewRunner().
		SetCompiler(engine.Compiler()).
		SetStore(engine.Store()).
		SetModules(engine.Modules()).
		EnableTracing(enableTracing).
		SetRuntime(engine.Runtime()).
		RaiseBuiltinErrors(r.ShowBuiltinErrors)

	var coverage *cover.Cover
	if r.isCoverageOn() {
		coverage = cover.New()
		runner.SetCoverageQueryTracer(coverage)
	}

	ch, err := runner.RunTests(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("running tests: %w", err)
	}

	// When namespaces are requested, restrict the reported results to the
	// matching namespaces. Patterns may be literal or contain glob wildcards
	// (see filterNamespaces); an empty list keeps every namespace.
	var allowedNamespaces map[string]bool
	if len(r.Namespace) > 0 {
		matched, err := filterNamespaces(engine.Namespaces(), r.Namespace)
		if err != nil {
			return nil, nil, fmt.Errorf("filter namespaces: %w", err)
		}

		allowedNamespaces = make(map[string]bool, len(matched))
		for _, namespace := range matched {
			allowedNamespaces[namespace] = true
		}
	}

	var results output.CheckResults
	var rawResults []*tester.Result
	for result := range ch {
		if allowedNamespaces != nil {
			namespace := strings.TrimPrefix(result.Package, "data.")
			if !allowedNamespaces[namespace] {
				continue
			}
		}

		if result.Error != nil {
			return nil, nil, fmt.Errorf("run test: %w", result.Error)
		}

		rawResults = append(rawResults, result)
		buf := new(bytes.Buffer)
		topdown.PrettyTrace(buf, result.Trace)
		var traces []string
		for _, line := range strings.Split(buf.String(), "\n") {
			if len(line) > 0 {
				traces = append(traces, line)
			}
		}

		var outputResult output.Result
		if result.Fail || result.Skip {
			outputResult.Message = result.Package + "." + result.Name
		}

		queryResult := output.QueryResult{
			Query:   result.Name,
			Results: []output.Result{outputResult},
			Traces:  traces,
		}

		checkResult := output.CheckResult{
			FileName: result.Location.File,
			Queries:  []output.QueryResult{queryResult},
		}
		if result.Fail {
			checkResult.Failures = []output.Result{outputResult}
		} else if result.Skip {
			checkResult.Skipped = []output.Result{outputResult}
		} else {
			checkResult.Successes++
		}

		results = append(results, checkResult)
	}

	if coverage != nil {
		report := coverage.Report(engine.Modules())
		r.coverageReport = &report
	}

	return results, rawResults, nil
}

// CoverageReport returns the policy coverage measured by the last Run, or nil
// when neither Coverage nor Threshold is set.
func (r *VerifyRunner) CoverageReport() *cover.Report {
	if !r.isCoverageOn() {
		return nil
	}
	return r.coverageReport
}

// CheckThreshold returns an error that lists the lines that are not covered
// when the coverage measured by Run is below Threshold.
func (r *VerifyRunner) CheckThreshold() error {
	report := r.CoverageReport()
	if report == nil || report.Coverage >= r.Threshold {
		return nil
	}

	return &cover.CoverageThresholdError{
		Coverage:  report.Coverage,
		Threshold: r.Threshold,
		Report:    report,
	}
}

// IsReportOptionOn returns true if the reporting option is turned on, otherwise false.
func (r *VerifyRunner) IsReportOptionOn() bool {
	return r.Report == ReportFull ||
		r.Report == ReportNotes ||
		r.Report == ReportFails
}

func (r *VerifyRunner) isCoverageOn() bool {
	return r.Coverage || r.Threshold > 0
}

func (r *VerifyRunner) validateCoverageOptions() error {
	inRange := r.Threshold >= 0 && r.Threshold <= 100
	if !inRange {
		return errors.New("coverage threshold must be between 0 and 100")
	}

	// The OPA test runner does not support coverage and tracing in the same run.
	if r.isCoverageOn() && (r.Trace || r.IsReportOptionOn() || r.VarValues) {
		return errors.New("coverage and threshold cannot be combined with trace, report or var-values")
	}

	return nil
}
