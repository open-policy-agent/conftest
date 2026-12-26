package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/open-policy-agent/conftest/output"
	"github.com/open-policy-agent/conftest/runner"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const verifyDesc = `
This command executes Rego unit tests.

Any file with a '_test' postfix and '.rego' extension will be compiled and
any Rego tests inside of them will be executed. For more information on how
to write tests check out the Rego testing documentation:
https://www.openpolicyagent.org/docs/latest/policy-testing/.

The policy location defaults to the policy directory in the local folder.
The location can be overridden with the '--policy' flag, e.g.:

	$ conftest verify --policy <my-directory>

Some policies are dependent on external data. This data is loaded in separately
from policies. The location of any data directory or file can be specified with
the '--data' flag.

	$ conftest verify --data <data-directory>

If a directory is specified, it will be recursively searched for
any data files. Data will be made available in Rego based on
the structure of the data that was loaded.

For example, if a yaml file was loaded that had the structure:

people:
  ages:
  - 18
  - 21

The data is made available under 'import data.people'.

As with the test command, verify supports the '--output' flag to specify the type, e.g.:

	$ conftest verify --output json

For a full list of available output types, see the use of the '--output' flag.

When debugging policies it can be useful to use a more verbose policy evaluation output. By using the '--trace' flag
the output will include a detailed trace of how the policy was evaluated, e.g.

	$ conftest verify --trace

Use '--report' to get a report of the results with a summary. You can scope down to output full or notes or failed evaluation events {full|notes|fails}.
	'full' - outputs all of the trace events
	'notes' - outputs the trace events with 'trace(msg)' calls
	'fails' - outputs the trace events of the failed queries

Use '--coverage' to print a JSON report of the policy lines that the tests evaluated. The report replaces the test
results, which are only printed when a test fails.

	$ conftest verify --coverage

Use '--threshold' to fail when less than the given percentage of the policy lines is covered. It can be used without
'--coverage' to keep the test results in the format selected by '--output'.

	$ conftest verify --threshold 80
`

// NewVerifyCommand creates a new verify command which allows users
// to validate their rego unit tests.
func NewVerifyCommand(ctx context.Context) *cobra.Command {
	cmd := cobra.Command{
		Use:   "verify <path> [path [...]]",
		Short: "Verify Rego unit tests",
		Long:  verifyDesc,
		PreRunE: func(cmd *cobra.Command, _ []string) error {
			flagNames := []string{
				"data",
				"no-color",
				"output",
				"policy",
				"trace",
				"report",
				"quiet",
				"junit-hide-message",
				"github-hide-passed",
				"capabilities",
				"rego-version",
				"strict",
				"proto-file-dirs",
				"show-builtin-errors",
				"var-values",
				"namespace",
				"coverage",
				"threshold",
			}
			for _, name := range flagNames {
				if err := viper.BindPFlag(name, cmd.Flags().Lookup(name)); err != nil {
					return fmt.Errorf("bind flag: %w", err)
				}
			}

			return nil
		},
		RunE: func(_ *cobra.Command, _ []string) error {
			var runner runner.VerifyRunner
			if err := viper.Unmarshal(&runner); err != nil {
				return fmt.Errorf("unmarshal parameters: %w", err)
			}

			reportFlag := "report"
			if runner.VarValues && !runner.IsReportOptionOn() {
				runner.Report = "fails"
				reportFlag = "var-values"
			}

			outputter := output.Get(runner.Output, output.Options{
				NoColor:          runner.NoColor,
				Tracing:          runner.Trace,
				ShowSkipped:      true,
				JUnitHideMessage: viper.GetBool("junit-hide-message"),
				GitHubHidePassed: viper.GetBool("github-hide-passed"),
				VarValues:        runner.VarValues,
			})

			var reporter output.Reporter
			if runner.IsReportOptionOn() {
				var ok bool
				if reporter, ok = outputter.(output.Reporter); !ok {
					return fmt.Errorf("%s flag is not supported with %s output", reportFlag, runner.Output)
				}
			}

			results, raw, err := runner.Run(ctx)
			if err != nil {
				return fmt.Errorf("running verification: %w", err)
			}

			exitCode := results.ExitCode()
			if runner.Coverage && exitCode == 0 {
				encoder := json.NewEncoder(os.Stdout)
				encoder.SetIndent("", "  ")
				if err := encoder.Encode(runner.CoverageReport()); err != nil {
					return fmt.Errorf("output coverage: %w", err)
				}
			} else if !runner.Quiet || exitCode != 0 {
				if reporter != nil {
					if err := reporter.Report(raw, runner.Report); err != nil {
						return fmt.Errorf("report results: %w", err)
					}
				} else if err := outputter.Output(results); err != nil {
					return fmt.Errorf("output results: %w", err)
				}
			}

			if exitCode > 0 {
				os.Exit(exitCode)
			}

			return runner.CheckThreshold()
		},
	}

	cmd.Flags().Bool("no-color", false, "Disable color when printing")
	cmd.Flags().Bool("quiet", false, "Disable successful test output")
	cmd.Flags().Bool("trace", false, "Enable more verbose trace output for Rego queries")
	cmd.Flags().Bool("strict", false, "Enable strict mode for Rego policies")
	cmd.Flags().String("report", "", "Shows output for Rego queries as a report with summary. Available options are {full|notes|fails}.")
	cmd.Flags().Bool("show-builtin-errors", false, "Collect and return all encountered built-in errors")

	cmd.Flags().StringP("output", "o", output.OutputStandard, fmt.Sprintf("Output format for conftest results - valid options are: %s", output.Outputs()))
	cmd.Flags().Bool("junit-hide-message", false, "Do not include the violation message in the JUnit test name")
	cmd.Flags().Bool("github-hide-passed", false, "In the GitHub output, skip input files whose checks all passed")

	cmd.Flags().String("capabilities", "", "Path to JSON file that can restrict opa functionality against a given policy. Default: all operations allowed")
	cmd.Flags().String("rego-version", "v1", "Which version of Rego syntax to use. Options: v0, v1")
	cmd.Flags().StringSliceP("data", "d", []string{}, "A list of paths from which data for the rego policies will be recursively loaded")
	cmd.Flags().StringSliceP("policy", "p", []string{"policy"}, "Path to the Rego policy files directory")

	cmd.Flags().StringSlice("proto-file-dirs", []string{}, "A list of directories containing Protocol Buffer definitions")
	cmd.Flags().Bool("var-values", false, "Show variables and values in failing test expressions")
	cmd.Flags().StringSliceP("namespace", "n", []string{}, "Verify policies in specific namespaces. Supports glob wildcards (*, ?, [...]) where * matches any sequence of characters including dots (e.g. 'main.*'). When empty, all namespaces are verified")
	cmd.Flags().Bool("coverage", false, "Print a JSON coverage report instead of the results when all tests pass")
	cmd.Flags().Float64("threshold", 0, "Fail if the coverage percentage is less than this value")

	return &cmd
}
