package cyclonedx

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/CycloneDX/cyclonedx-go"
)

// Parser is a CycloneDX parser.
type Parser struct{}

// Unmarshal unmarshals CycloneDX files.
func (*Parser) Unmarshal(p []byte, v any) error {
	bomFileFormat := cyclonedx.BOMFileFormatJSON
	if !json.Valid(p) {
		bomFileFormat = cyclonedx.BOMFileFormatXML
	}
	bom := new(cyclonedx.BOM)
	decoder := cyclonedx.NewBOMDecoder(bytes.NewBuffer(p), bomFileFormat)
	if err := decoder.Decode(bom); err != nil {
		return fmt.Errorf("decode CycloneDX BOM: %w", err)
	}

	temp := p

	if bomFileFormat == cyclonedx.BOMFileFormatXML {
		if bom.BOMFormat == "" {
			bom.BOMFormat = cyclonedx.BOMFormat
		}
		d, err := json.Marshal(bom)
		if err != nil {
			return fmt.Errorf("marshaling JSON error: %w", err)
		}
		temp = d
	}

	err := json.Unmarshal(temp, v)
	if err != nil {
		return fmt.Errorf("unmarshaling JSON error: %v", err)
	}

	return nil
}
