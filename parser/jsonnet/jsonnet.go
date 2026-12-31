package jsonnet

import (
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/google/go-jsonnet"
)

// Parser is a Jsonnet parser.
type Parser struct {
	path string
}

// SetPath sets the original file path for relative imports
func (p *Parser) SetPath(path string) {
	p.path = path
}

type snippetImporter struct {
	jsonnet.FileImporter
	path string
}

func (i *snippetImporter) Import(from, path string) (jsonnet.Contents, string, error) {
	// Only the top-level snippet has no filename. Nested imports already
	// carry the path of the file that imported them.
	if from == "" {
		from = i.path
	}
	return i.FileImporter.Import(from, path)
}

// Unmarshal unmarshals Jsonnet files.
func (p *Parser) Unmarshal(data []byte, v any) error {
	vm := jsonnet.MakeVM()
	vm.ErrorFormatter.SetMaxStackTraceSize(20)

	if p.path != "" {
		vm.Importer(&snippetImporter{
			FileImporter: jsonnet.FileImporter{JPaths: []string{filepath.Dir(p.path)}},
			path:         p.path,
		})
	}

	snippetStream, err := vm.EvaluateAnonymousSnippet("", string(data))
	if err != nil {
		return fmt.Errorf("evaluate anonymous snippet: %w", err)
	}

	if err := json.Unmarshal([]byte(snippetStream), v); err != nil {
		return fmt.Errorf("unmarshal json failed: %w", err)
	}

	return nil
}
