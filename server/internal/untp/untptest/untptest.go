// Package untptest checks what Attesta publishes against the schemas of UNTP 0.8.0. It holds
// copies of them, so that a test needs no network; testdata/SOURCES.md says where they are from.
package untptest

import (
	"bytes"
	"embed"
	"fmt"

	"github.com/dlclark/regexp2"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

//go:embed testdata/*.json
var schemas embed.FS

func CheckCredential(raw []byte) error { return check("DigitalProductPassport-0.8.0.json", raw) }

func CheckLinkset(raw []byte) error { return check("LinksetSchema-0.8.0.json", raw) }

func check(name string, raw []byte) error {
	text, err := schemas.ReadFile("testdata/" + name)
	if err != nil {
		return err
	}
	schema, err := jsonschema.UnmarshalJSON(bytes.NewReader(text))
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	// Draft 2020-12 takes a format for a note unless it is asked to check it.
	compiler.AssertFormat()
	// The library's own check is url.Parse, which lets spaces through.
	compiler.RegisterFormat(&jsonschema.Format{Name: "uri", Validate: func(v any) error {
		if text, isText := v.(string); isText && !untp.IsURI(text) {
			return fmt.Errorf("%q is not a URI", text)
		}
		return nil
	}})
	// The default loader opens files that a $ref names.
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	compiler.UseRegexpEngine(ecmaRegexp)
	if err := compiler.AddResource(name, schema); err != nil {
		return err
	}
	compiled, err := compiler.Compile(name)
	if err != nil {
		return err
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	return compiled.Validate(value)
}

// The linkset schema looks ahead, which Go's own regexp cannot do.
func ecmaRegexp(pattern string) (jsonschema.Regexp, error) {
	re, err := regexp2.Compile(pattern, regexp2.ECMAScript)
	if err != nil {
		return nil, err
	}
	return lookahead{re}, nil
}

type lookahead struct{ *regexp2.Regexp }

func (l lookahead) MatchString(s string) bool {
	matched, err := l.Regexp.MatchString(s)
	return err == nil && matched
}
