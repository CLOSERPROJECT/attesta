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

// compiledExpr lets a loop over entities compile and bind once, then Eval per entity.
// It is for one goroutine: its functions carry state from the evaluation that calls them.
type compiledExpr struct {
	source   string
	bindings ExprBindings
	expr     *jsonata.Expr
	used     bool
}

func compileExpr(expression string, bindings ExprBindings) (*compiledExpr, error) {
	expression = strings.TrimSpace(expression)
	if expression == "" {
		return nil, exprError{Kind: "compile", Message: "empty expression"}
	}
	c := &compiledExpr{source: expression}
	return c, c.rebind(bindings)
}

func (c *compiledExpr) rebind(bindings ExprBindings) error {
	expr, err := jsonata.Compile(c.source)
	if err != nil {
		return exprError{Kind: "compile", Message: err.Error()}
	}
	vars := ownBuiltins(c.source)
	for k, v := range bindings {
		vars[k] = v
	}
	if err := expr.RegisterVars(vars); err != nil {
		return exprError{Kind: "compile", Message: err.Error()}
	}
	c.expr, c.bindings, c.used = expr, bindings, false
	return nil
}

// singleUse: evaluating `x ~> $f(y)` makes jsonata-go insert x into the parsed call for
// good, so the next evaluation of the same parse would pass x twice.
func (c *compiledExpr) singleUse() bool { return strings.Contains(c.source, "~>") }

func (c *compiledExpr) eval(input any) (any, error) {
	if c.used && c.singleUse() {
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
		return nil, exprError{Kind: "evaluate", Message: err.Error()}
	}
	return value, nil
}

var exprNameRE = regexp.MustCompile(`\$([A-Za-z0-9_]+)`)

// ownBuiltins returns a private copy of every built-in function the expression may call,
// to register over the library's. jsonata-go keeps one object per built-in for the whole
// process and writes the called name and the evaluation context on it at each call, so two
// evaluations running together race and one can read the other's context.
func ownBuiltins(expression string) map[string]any {
	own := map[string]any{}
	for _, m := range exprNameRE.FindAllStringSubmatch(expression, -1) {
		if shared := sharedBuiltin(m[1]); shared.IsValid() {
			fn := reflect.New(shared.Type())
			fn.Elem().Set(shared)
			own[m[1]] = fn.Interface()
		}
	}
	return own
}

var sharedBuiltins sync.Map // name → reflect.Value of the library's function; invalid when the name is not one

// sharedBuiltin only reads the library's function: calling it would write on it. A function
// the library builds anew for each evaluation ($now, $millis hold its clock) is not shared.
func sharedBuiltin(name string) reflect.Value {
	if v, ok := sharedBuiltins.Load(name); ok {
		return v.(reflect.Value)
	}
	var fn reflect.Value
	if expr, err := jsonata.Compile("$" + name); err == nil {
		first, _ := expr.Eval(nil)
		second, _ := expr.Eval(nil)
		if v := reflect.ValueOf(first); jtypes.IsCallable(v) && first == second {
			fn = v.Elem()
		}
	}
	sharedBuiltins.Store(name, fn)
	return fn
}
