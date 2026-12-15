package yaml

import (
	"bytes"
	"fmt"
	"slices"

	"sigs.k8s.io/yaml"
)

// Parser is a YAML parser.
type Parser struct{}

var (
	lf   = []byte{'\n'}
	crlf = []byte{'\r', '\n'}
	sep  = []byte{'-', '-', '-'}
)

// Unmarshal unmarshals YAML files.
func (yp *Parser) Unmarshal(p []byte, v any) error {
	subDocuments := separateSubDocuments(p)
	if len(subDocuments) > 1 {
		if err := unmarshalMultipleDocuments(subDocuments, v); err != nil {
			return fmt.Errorf("unmarshal multiple documents: %w", err)
		}

		return nil
	}

	if err := yaml.Unmarshal(p, v); err != nil {
		return fmt.Errorf("unmarshal yaml: %w", err)
	}

	return nil
}

func separateSubDocuments(data []byte) [][]byte {
	// Determine line ending style
	linebreak := lf
	if bytes.Contains(data, crlf) {
		linebreak = crlf
	}

	separator := slices.Concat(linebreak, sep, linebreak)

	// Count actual document separators
	parts := bytes.Split(data, separator)

	// If we have a directive, first part is not a separate document
	if bytes.HasPrefix(data, []byte("%")) {
		if len(parts) <= 2 {
			// Single document with directive
			return [][]byte{data}
		}
		// Multiple documents - combine directive with first real document
		firstDoc := append(parts[0], append(separator, parts[1]...)...)
		result := [][]byte{firstDoc}
		result = append(result, parts[2:]...)
		return result
	}

	// No directive case
	if len(parts) <= 1 {
		// Single document
		return [][]byte{data}
	}

	// Comments and empty lines before the first document separator are not a document
	if isBlankOrComments(parts[0]) {
		parts = parts[1:]
	}
	return parts
}

func isBlankOrComments(data []byte) bool {
	for _, line := range bytes.Split(data, lf) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		return false
	}
	return true
}

func unmarshalMultipleDocuments(subDocuments [][]byte, v any) error {
	var documentStore []any
	for _, subDocument := range subDocuments {
		var documentObject any
		if err := yaml.Unmarshal(subDocument, &documentObject); err != nil {
			return fmt.Errorf("unmarshal subdocument yaml: %w", err)
		}

		documentStore = append(documentStore, documentObject)
	}

	yamlConfigBytes, err := yaml.Marshal(documentStore)
	if err != nil {
		return fmt.Errorf("marshal yaml document: %w", err)
	}

	if err := yaml.Unmarshal(yamlConfigBytes, v); err != nil {
		return fmt.Errorf("unmarshal yaml: %w", err)
	}

	return nil
}
