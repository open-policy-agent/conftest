package jsonc

import (
	"bytes"
	"fmt"

	"github.com/muhammadmuzzammil1998/jsonc"
)

// Parser is a JSON parser.
type Parser struct{}

// Unmarshal unmarshals JSON files.
func (p *Parser) Unmarshal(data []byte, v any) error {
	// Match the JSON parser's handling of a leading UTF-8 byte order mark.
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	if err := jsonc.Unmarshal(data, v); err != nil {
		return fmt.Errorf("unmarshal jsonc: %w", err)
	}

	return nil
}
