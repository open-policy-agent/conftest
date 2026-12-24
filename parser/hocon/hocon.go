package hocon

import (
	"math"
	"strconv"

	"github.com/go-akka/configuration"
	"github.com/go-akka/configuration/hocon"

	"github.com/open-policy-agent/conftest/parser/internal/convert"
)

// Parser is a HOCON parser.
type Parser struct{}

// Unmarshal unmarshals HOCON files.
func (i *Parser) Unmarshal(p []byte, v any) error {
	rootCfg := configuration.ParseString(string(p))

	return convert.Remarshal("hocon", getObject(rootCfg.Root().GetObject()), v)
}

// getObject converts an object by looking its keys up directly. Joining them
// into a dotted path would split quoted keys that contain a dot.
func getObject(obj *hocon.HoconObject) map[string]any {
	result := make(map[string]any)

	for _, key := range obj.GetKeys() {
		result[key] = getValue(obj.GetKey(key))
	}

	return result
}

// getValue returns the converted value. Only objects are traversed, so a scalar
// is never asked for its keys.
func getValue(value *hocon.HoconValue) any {
	if value.IsObject() {
		return getObject(value.GetObject())
	}

	return convertType(value)
}

func convertType(value *hocon.HoconValue) any {
	str := value.String()
	switch {
	case isNumberLiteral(str):
		num, _ := strconv.ParseFloat(str, 64)
		return num
	case isBooleanLiteral(str):
		b, _ := strconv.ParseBool(str)
		return b
	default:
		return str
	}
}

// isNumberLiteral reports whether f is a number that JSON can represent, which
// excludes the NaN and infinity spellings accepted by ParseFloat.
func isNumberLiteral(f string) bool {
	n, err := strconv.ParseFloat(f, 64)
	return err == nil && !math.IsNaN(n) && !math.IsInf(n, 0)
}

func isBooleanLiteral(b string) bool {
	_, err := strconv.ParseBool(b)
	return err == nil
}
