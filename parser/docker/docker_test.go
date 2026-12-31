package docker

import (
	"testing"
)

func TestParser_Unmarshal(t *testing.T) {
	parser := Parser{}

	sample := `FROM foo
COPY . /
RUN echo hello`

	var input any
	if err := parser.Unmarshal([]byte(sample), &input); err != nil {
		t.Fatalf("parser should not have thrown an error: %v", err)
	}

	if input == nil {
		t.Error("there should be information parsed but its nil")
	}

	dockerFile := input.([]any)[0]
	commands := dockerFile.([]any)[0]

	expected := "from"
	actual := commands.(map[string]any)["Cmd"]

	if actual != expected {
		t.Errorf("first Docker command should be '%v', was '%v'", expected, actual)
	}
}

func TestParser_Unmarshal_Multistage(t *testing.T) {
	parser := Parser{}

	sample := `FROM golang:1.13-alpine as base
COPY go.mod .
COPY go.sum .
RUN go mod download

COPY . .
	
FROM base as builder
RUN go build -o conftest`

	var input any
	if err := parser.Unmarshal([]byte(sample), &input); err != nil {
		t.Fatalf("parser should not have thrown an error: %v", err)
	}

	if input == nil {
		t.Error("there should be information parsed but its nil")
	}

	dockerFile := input.([]any)[0]
	commands := dockerFile.([]any)

	cmd := commands[1]
	stage := cmd.(map[string]any)["Stage"].(float64)
	if stage != 0 {
		t.Errorf("expected command to be in stage 0, not stage: %v", stage)
	}

	cmd = commands[6]
	stage = cmd.(map[string]any)["Stage"].(float64)
	if stage != 1 {
		t.Errorf("expected command to be in stage 1, not stage: %v", stage)
	}
}

func TestParser_Unmarshal_OnbuildFlags(t *testing.T) {
	parser := Parser{}

	sample := `FROM alpine
ONBUILD COPY --chown=1000:1000 /src /dst
ONBUILD ADD --chmod=644 /a /b
COPY --from=builder /x /y`

	var input any
	if err := parser.Unmarshal([]byte(sample), &input); err != nil {
		t.Fatalf("parser should not have thrown an error: %v", err)
	}

	commands := input.([]any)[0].([]any)
	if len(commands) != 4 {
		t.Fatalf("expected 4 commands, got %d", len(commands))
	}

	checkCmd := func(idx int, wantCmd, wantSubCmd string, wantFlags, wantValue []string) {
		t.Helper()
		got := commands[idx].(map[string]any)
		if got["Cmd"] != wantCmd {
			t.Errorf("commands[%d].Cmd = %v, want %q", idx, got["Cmd"], wantCmd)
		}
		if got["SubCmd"] != wantSubCmd {
			t.Errorf("commands[%d].SubCmd = %v, want %q", idx, got["SubCmd"], wantSubCmd)
		}
		rawFlags, _ := got["Flags"].([]any)
		if len(rawFlags) != len(wantFlags) {
			t.Fatalf("commands[%d].Flags = %v, want %v", idx, rawFlags, wantFlags)
		}
		for i, wf := range wantFlags {
			if rawFlags[i] != wf {
				t.Errorf("commands[%d].Flags[%d] = %v, want %q", idx, i, rawFlags[i], wf)
			}
		}
		rawVal, _ := got["Value"].([]any)
		if len(rawVal) != len(wantValue) {
			t.Fatalf("commands[%d].Value = %v, want %v", idx, rawVal, wantValue)
		}
		for i, wv := range wantValue {
			if rawVal[i] != wv {
				t.Errorf("commands[%d].Value[%d] = %v, want %q", idx, i, rawVal[i], wv)
			}
		}
	}

	checkCmd(1, "onbuild", "COPY", []string{"--chown=1000:1000"}, []string{"/src", "/dst"})
	checkCmd(2, "onbuild", "ADD", []string{"--chmod=644"}, []string{"/a", "/b"})
	checkCmd(3, "copy", "", []string{"--from=builder"}, []string{"/x", "/y"})
}
