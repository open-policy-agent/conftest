package yaml

import (
	"bytes"
	"fmt"
	"regexp"
	"slices"

	"sigs.k8s.io/yaml"
)

// Parser is a YAML parser.
type Parser struct{}

var (
	lf   = []byte{'\n'}
	crlf = []byte{'\r', '\n'}
	sep  = []byte{'-', '-', '-'}

	// documentSeparator matches a "---" line between two documents. The
	// marker may be followed by trailing whitespace or a comment.
	documentSeparator = regexp.MustCompile(`\r?\n---(?:[ \t]+#[^\r\n]*|[ \t]*)\r?\n`)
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
	parts := splitDocuments(data)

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
	return parts
}

// splitDocuments splits data around each document separator. Like
// bytes.Split, the returned parts have their capacity capped, so appending
// to one does not overwrite the next.
func splitDocuments(data []byte) [][]byte {
	var parts [][]byte
	start := 0
	for _, loc := range documentSeparator.FindAllIndex(data, -1) {
		parts = append(parts, data[start:loc[0]:loc[0]])
		start = loc[1]
	}

	return append(parts, data[start:])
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
