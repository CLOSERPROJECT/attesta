package org

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/blues/jsonata-go"
	"github.com/blues/jsonata-go/jtypes"
)

// ExprBindings are JSONata variables ($name). `$` is the evaluation input separately.
type ExprBindings map[string]any

type exprError struct {
	Kind    string
	Message string
}

// configRuleError is what $error(text) in a Config expression fails with: text the author wrote
// for the person, unlike an expression that breaks.
type configRuleError struct{ text string }

func (e configRuleError) Error() string { return "org: config rule: " + e.text }

var configRuleFunc = map[string]jsonata.Extension{
	"error": {Func: func(text string) (any, error) { return nil, configRuleError{text} }},
}

func (e exprError) Error() string {
	return fmt.Sprintf("org: expr %s: %s", e.Kind, e.Message)
}

// evaluateExpr runs a JSONata expression. ErrUndefined → (nil, nil) so callers can omit.
func evaluateExpr(expression string, input any, bindings ExprBindings) (any, error) {
	c, err := compileExpr(expression, bindings)
	if err != nil {
		return nil, err
	}
	return c.eval(input)
}

// parsedExpr is what every evaluation of one expression text shares, on any goroutine.
// It is read only: bind copies whatever an evaluation writes on.
type parsedExpr struct {
	source string
	// expr is nil when a parse serves one evaluation only: `x ~> $f(y)` makes jsonata-go
	// insert x into the parsed call for good, so a second one would pass x twice.
	expr *jsonata.Expr
	// builtins are the library's functions the text may call. jsonata-go keeps one object
	// per function for the whole process and writes the called name and the evaluation
	// context on it at each call, so evaluations running together must not share them.
	builtins map[string]reflect.Value
}

// parsedExprs is keyed by expression text. Texts come from Config, so it grows with
// Config edits and not with requests.
var parsedExprs sync.Map

func parseExpr(source string) (*parsedExpr, error) {
	if p, ok := parsedExprs.Load(source); ok {
		return p.(*parsedExpr), nil
	}
	expr, err := jsonata.Compile(source)
	if err != nil {
		return nil, exprError{Kind: "compile", Message: err.Error()}
	}
	p := &parsedExpr{source: source, expr: expr, builtins: sharedBuiltins(source)}
	if strings.Contains(source, "~>") {
		p.expr = nil
	}
	parsedExprs.Store(source, p)
	return p, nil
}

func (p *parsedExpr) bind(bindings ExprBindings) (*jsonata.Expr, error) {
	expr := p.expr
	if expr == nil {
		var err error
		if expr, err = jsonata.Compile(p.source); err != nil {
			return nil, exprError{Kind: "compile", Message: err.Error()}
		}
	}
	own := *expr
	vars := make(map[string]any, len(p.builtins)+len(bindings))
	for name, shared := range p.builtins {
		fn := reflect.New(shared.Type())
		fn.Elem().Set(shared)
		vars[name] = fn.Interface()
	}
	for name, v := range bindings {
		vars[name] = v
	}
	_, throws := vars["error"]
	delete(vars, "error")
	if err := own.RegisterVars(vars); err != nil {
		return nil, exprError{Kind: "compile", Message: err.Error()}
	}
	if throws {
		if err := own.RegisterExts(configRuleFunc); err != nil {
			return nil, exprError{Kind: "compile", Message: err.Error()}
		}
	}
	return &own, nil
}

// compiledExpr lets a loop over entities bind once, then Eval per entity. It is for one
// goroutine: its functions carry state from the evaluation that calls them.
type compiledExpr struct {
	parsed   *parsedExpr
	bindings ExprBindings
	expr     *jsonata.Expr
	used     bool
}

func compileExpr(expression string, bindings ExprBindings) (*compiledExpr, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, exprError{Kind: "compile", Message: "empty expression"}
	}
	parsed, err := parseExpr(expression)
	if err != nil {
		return nil, err
	}
	c := &compiledExpr{parsed: parsed}
	return c, c.rebind(bindings)
}

func (c *compiledExpr) rebind(bindings ExprBindings) error {
	expr, err := c.parsed.bind(bindings)
	if err != nil {
		return err
	}
	c.expr, c.bindings, c.used = expr, bindings, false
	return nil
}

func (c *compiledExpr) eval(input any) (any, error) {
	if c.used && c.parsed.expr == nil {
		if err := c.rebind(c.bindings); err != nil {
			return nil, err
		}
	}
	c.used = true
	value, err := c.expr.Eval(input)
	if err != nil {
		if errors.Is(err, jsonata.ErrUndefined) {
			return nil, nil
		}
		var rule configRuleError
		if errors.As(err, &rule) {
			return nil, rule
		}
		return nil, exprError{Kind: "evaluate", Message: err.Error()}
	}
	return value, nil
}

var exprNameRE = regexp.MustCompile(`\$([A-Za-z0-9_]+)`)

// sharedBuiltins finds the library's per-process functions among the $names of a text. It
// only reads them: calling one would write on it. A function the library builds anew for
// each evaluation ($now, $millis hold its clock) is not shared.
func sharedBuiltins(source string) map[string]reflect.Value {
	found := map[string]reflect.Value{}
	for _, m := range exprNameRE.FindAllStringSubmatch(source, -1) {
		name := m[1]
		if _, seen := found[name]; seen {
			continue
		}
		expr, err := jsonata.Compile("$" + name)
		if err != nil {
			continue
		}
		first, _ := expr.Eval(nil)
		second, _ := expr.Eval(nil)
		if v := reflect.ValueOf(first); jtypes.IsCallable(v) && first == second {
			found[name] = v.Elem()
		}
	}
	return found
}
