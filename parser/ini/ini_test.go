package ini

import (
	"reflect"
	"testing"
)

func TestIniParser(t *testing.T) {
	parser := &Parser{}
	sample := `[Local Variables]
	Name=name
	Title=title
	Visibility=show/hide
	Delay=10


	[Navigation Controls]
	OnNext=node path
	Help=help file

	# Test comment`

	var input any
	if err := parser.Unmarshal([]byte(sample), &input); err != nil {
		t.Fatalf("parser should not have thrown an error: %v", err)
	}

	if input == nil {
		t.Error("there should be information parsed but its nil")
	}

	inputMap := input.(map[string]any)
	item := inputMap["Local Variables"]
	if len(item.(map[string]any)) == 0 {
		t.Error("there should be at least one item defined in the parsed file, but none found")
	}
}

func TestConvertTypes(t *testing.T) {
	testTable := []struct {
		name           string
		input          map[string]string
		expectedOutput any
	}{
		{"Test number literal", map[string]string{"test": "3.0"}, 3.0},
		{"Test string literal", map[string]string{"test": "conftest"}, "conftest"},
		{"Test boolean literal", map[string]string{"test": "true"}, true},
	}

	for _, testUnit := range testTable {
		t.Run(testUnit.name, func(t *testing.T) {
			val := convertKeyTypes(testUnit.input)
			for _, v := range val {
				if v != testUnit.expectedOutput {
					t.Fatalf("convert type got wrong value %v want %v", v, testUnit.expectedOutput)
				}
			}
		})
	}
}

func TestNonFiniteLiterals(t *testing.T) {
	for _, value := range []string{"NaN", "nan", "Inf", "+Inf", "-Inf", "Infinity", "-Infinity"} {
		t.Run(value, func(t *testing.T) {
			var input map[string]map[string]any
			if err := (&Parser{}).Unmarshal([]byte("[settings]\nvalue="+value), &input); err != nil {
				t.Fatal(err)
			}
			if got := input["settings"]["value"]; got != value {
				t.Fatalf("got %v, want string %q", got, value)
			}
		})
	}
}

func TestDefaultSection(t *testing.T) {
	testTable := []struct {
		name           string
		input          string
		expectedOutput map[string]any
	}{
		{
			name:  "keys before the first section",
			input: "app_mode = production\n[server]\nhttp_port = 3000",
			expectedOutput: map[string]any{
				"DEFAULT": map[string]any{"app_mode": "production"},
				"server":  map[string]any{"http_port": 3000.0},
			},
		},
		{
			name:  "explicit default section",
			input: "[DEFAULT]\ndebug = true",
			expectedOutput: map[string]any{
				"DEFAULT": map[string]any{"debug": true},
			},
		},
		{
			name:  "no default keys",
			input: "[server]\nhttp_port = 3000",
			expectedOutput: map[string]any{
				"server": map[string]any{"http_port": 3000.0},
			},
		},
	}

	for _, testUnit := range testTable {
		t.Run(testUnit.name, func(t *testing.T) {
			var input any
			if err := (&Parser{}).Unmarshal([]byte(testUnit.input), &input); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(input, testUnit.expectedOutput) {
				t.Fatalf("got %v, want %v", input, testUnit.expectedOutput)
			}
		})
	}
}
