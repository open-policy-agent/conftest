package output

import (
	"bytes"
	"strings"
	"testing"
)

func TestGitHubEscapesNewlinesInMessage(t *testing.T) {
	var buf bytes.Buffer
	err := NewGitHub(&buf, false).Output(CheckResults{{
		FileName:  "deploy.yaml",
		Namespace: "main",
		Failures: []Result{{
			Message: "bad image\n::error file=other.yaml::injected\r\nmore",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if strings.Contains(out, "\n::error file=other.yaml::injected") {
		t.Fatalf("unescaped newline allowed workflow command injection:\n%s", out)
	}
	if !strings.Contains(out, "bad image%0A::error file=other.yaml::injected%0D%0Amore") {
		t.Fatalf("expected CR/LF to be percent-escaped, got:\n%s", out)
	}
}

func TestAzureDevOpsEscapesNewlines(t *testing.T) {
	var buf bytes.Buffer
	err := NewAzureDevOps(&buf).Output(CheckResults{{
		FileName:  "deploy.yaml\n##vso[task.setvariable variable=X]1",
		Namespace: "main\r\n##[error]spoof",
		Failures: []Result{{
			Message: "bad image\n##vso[task.complete result=Succeeded;]bypass",
		}},
		Warnings: []Result{{
			Message: "warn\r\n##vso[task.debug]injected",
		}},
		Exceptions: []Result{{
			Message: "exc\n##vso[task.logissue type=error]injected",
		}},
		Skipped: []Result{{
			Message: "skip\n##vso[task.logissue type=error]injected",
		}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, forbidden := range []string{
		"\n##vso[task.setvariable",
		"\n##vso[task.complete",
		"\n##vso[task.debug]",
		"\n##[error]spoof",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("unescaped newline allowed Azure DevOps command injection (%q):\n%s", forbidden, out)
		}
	}
	if !strings.Contains(out, "bad image%0A##vso[task.complete result=Succeeded;]bypass") {
		t.Fatalf("expected escaped message newline, got:\n%s", out)
	}
}
