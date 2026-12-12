package service

import (
	"context"
	"encoding/json"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
)

// FieldSource resolves fundamental field operands for a symbol.
type FieldSource interface {
	ResolveField(ctx context.Context, symbol, fieldRef string) (float64, bool, error)
}

// CollectFieldPaths returns unique {"field": "..."} paths in a condition tree.
func CollectFieldPaths(cond engine.Condition) []string {
	seen := map[string]struct{}{}
	var out []string
	var walk func(engine.Condition)
	walk = func(c engine.Condition) {
		if c.News != nil {
			return
		}
		if c.Comparison {
			collectOperandFields(c.Left, seen, &out)
			collectOperandFields(c.Right, seen, &out)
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

func collectOperandFields(raw json.RawMessage, seen map[string]struct{}, out *[]string) {
	op, err := engine.ParseOperand(raw)
	if err != nil || op.Field == nil {
		return
	}
	f := *op.Field
	if _, ok := seen[f]; ok {
		return
	}
	seen[f] = struct{}{}
	*out = append(*out, f)
}

// ResolveFields loads all field operands for a symbol into engine context keys.
func ResolveFields(ctx context.Context, src FieldSource, symbol string, paths []string) (engine.EvalContext, error) {
	ctxMap := engine.EvalContext{}
	for _, p := range paths {
		v, ok, err := src.ResolveField(ctx, symbol, p)
		if err != nil {
			return nil, err
		}
		if ok {
			ctxMap["field:"+p] = v
		}
	}
	return ctxMap, nil
}

// MergeEvalContext copies field (and other) values into dst.
func MergeEvalContext(dst, src engine.EvalContext) {
	for k, v := range src {
		dst[k] = v
	}
}
