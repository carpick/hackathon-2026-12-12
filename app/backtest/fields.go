package backtest

import (
	"context"
	"encoding/json"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

// FieldData resolves fundamental field operands during backtest (issue #8 wires a production impl).
type FieldData interface {
	ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error)
}

func collectFieldPaths(cond engine.Condition) []string {
	seen := map[string]struct{}{}
	var out []string
	var walk func(engine.Condition)
	walk = func(c engine.Condition) {
		if c.Comparison {
			addFieldPath(c.Left, seen, &out)
			addFieldPath(c.Right, seen, &out)
			return
		}
		for _, ch := range c.All {
			walk(ch)
		}
		for _, ch := range c.Any {
			walk(ch)
		}
	}
	walk(cond)
	return out
}

func addFieldPath(raw json.RawMessage, seen map[string]struct{}, out *[]string) {
	op, err := engine.ParseOperand(raw)
	if err != nil || op.Field == nil {
		return
	}
	ref := *op.Field
	if _, ok := seen[ref]; ok {
		return
	}
	seen[ref] = struct{}{}
	*out = append(*out, ref)
}

func resolveFields(ctx context.Context, fields FieldData, symbol string, paths []string) (engine.EvalContext, error) {
	ctxMap := engine.EvalContext{}
	for _, ref := range paths {
		v, ok, err := fields.ResolveField(ctx, symbol, ref)
		if err != nil {
			return nil, err
		}
		if ok {
			ctxMap["field:"+ref] = v
		}
	}
	return ctxMap, nil
}

func mergeEvalContext(dst, src engine.EvalContext) {
	for k, v := range src {
		dst[k] = v
	}
}
