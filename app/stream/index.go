package stream

import (
	"strings"
	"sync/atomic"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
	"github.com/carpick/hackathon-2026-12-12/app/indicator"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
)

const shardCount = 16

// CompiledRule is a stream rule ready for evaluation.
type CompiledRule struct {
	RuleID    string
	UserID    string
	Symbol    string
	Condition engine.Condition
}

// RuleIndex maps symbols to active stream rules and tracks live WS symbols.
type RuleIndex struct {
	BySymbol       map[string][]*CompiledRule
	LiveSymbols    map[string]struct{}
	IndicatorSpecs map[string][]indicator.Spec
	NeedsIntraday  map[string]struct{}
}

type indexHolder struct {
	ptr atomic.Pointer[RuleIndex]
}

func (h *indexHolder) load() *RuleIndex {
	if idx := h.ptr.Load(); idx != nil {
		return idx
	}
	empty := &RuleIndex{
		BySymbol:       map[string][]*CompiledRule{},
		LiveSymbols:    map[string]struct{}{},
		IndicatorSpecs: map[string][]indicator.Spec{},
		NeedsIntraday:  map[string]struct{}{},
	}
	return empty
}

func (h *indexHolder) store(idx *RuleIndex) {
	h.ptr.Store(idx)
}

func buildIndex(rules []rulerepo.Rule) (*RuleIndex, error) {
	idx := &RuleIndex{
		BySymbol:       make(map[string][]*CompiledRule),
		LiveSymbols:    make(map[string]struct{}),
		IndicatorSpecs: make(map[string][]indicator.Spec),
		NeedsIntraday:  make(map[string]struct{}),
	}
	for _, r := range rules {
		if r.Mode != engine.ModeStream {
			continue
		}
		cond, err := engine.ParseStoredCondition(r.Condition)
		if err != nil {
			return nil, err
		}
		for _, sym := range r.Symbols {
			cr := &CompiledRule{
				RuleID:    r.RuleID,
				UserID:    r.UserID,
				Symbol:    sym,
				Condition: cond,
			}
			idx.BySymbol[sym] = append(idx.BySymbol[sym], cr)
			if specs := engine.CollectIntradayIndicators(cond); len(specs) > 0 {
				idx.NeedsIntraday[sym] = struct{}{}
				idx.IndicatorSpecs[sym] = mergeSpecs(idx.IndicatorSpecs[sym], specs)
			}
			if !strings.HasPrefix(sym, "EVAL:") {
				idx.LiveSymbols[sym] = struct{}{}
			}
		}
	}
	return idx, nil
}

func mergeSpecs(cur []indicator.Spec, add []engine.IndicatorOperand) []indicator.Spec {
	seen := map[string]struct{}{}
	for _, s := range cur {
		seen[s.InstanceKey()] = struct{}{}
	}
	for _, op := range add {
		sp := indicator.Spec{IndicatorOperand: op}
		if _, ok := seen[sp.InstanceKey()]; ok {
			continue
		}
		seen[sp.InstanceKey()] = struct{}{}
		cur = append(cur, sp)
	}
	return cur
}

func cloneIndexAdd(idx *RuleIndex, cr *CompiledRule) *RuleIndex {
	next := cloneIndexShell(idx)
	sym := cr.Symbol
	list := append([]*CompiledRule{}, next.BySymbol[sym]...)
	list = append(list, cr)
	next.BySymbol[sym] = list
	if specs := engine.CollectIntradayIndicators(cr.Condition); len(specs) > 0 {
		next.NeedsIntraday[sym] = struct{}{}
		next.IndicatorSpecs[sym] = mergeSpecs(next.IndicatorSpecs[sym], specs)
	}
	if !strings.HasPrefix(sym, "EVAL:") {
		next.LiveSymbols[sym] = struct{}{}
	}
	return next
}

func cloneIndexRemoveRule(idx *RuleIndex, ruleID string) *RuleIndex {
	next := &RuleIndex{
		BySymbol:       make(map[string][]*CompiledRule),
		LiveSymbols:    make(map[string]struct{}),
		IndicatorSpecs: make(map[string][]indicator.Spec),
		NeedsIntraday:  make(map[string]struct{}),
	}
	for sym, rules := range idx.BySymbol {
		filtered := make([]*CompiledRule, 0, len(rules))
		for _, r := range rules {
			if r.RuleID != ruleID {
				filtered = append(filtered, r)
			}
		}
		if len(filtered) > 0 {
			next.BySymbol[sym] = filtered
			if !strings.HasPrefix(sym, "EVAL:") {
				next.LiveSymbols[sym] = struct{}{}
			}
			for _, rule := range filtered {
				if specs := engine.CollectIntradayIndicators(rule.Condition); len(specs) > 0 {
					next.NeedsIntraday[sym] = struct{}{}
					next.IndicatorSpecs[sym] = mergeSpecs(next.IndicatorSpecs[sym], specs)
				}
			}
		}
	}
	return next
}

func cloneIndexShell(idx *RuleIndex) *RuleIndex {
	next := &RuleIndex{
		BySymbol:       make(map[string][]*CompiledRule, len(idx.BySymbol)),
		LiveSymbols:    make(map[string]struct{}, len(idx.LiveSymbols)),
		IndicatorSpecs: make(map[string][]indicator.Spec, len(idx.IndicatorSpecs)),
		NeedsIntraday:  make(map[string]struct{}, len(idx.NeedsIntraday)),
	}
	for sym, rules := range idx.BySymbol {
		cp := make([]*CompiledRule, len(rules))
		copy(cp, rules)
		next.BySymbol[sym] = cp
	}
	for sym := range idx.LiveSymbols {
		next.LiveSymbols[sym] = struct{}{}
	}
	for sym, specs := range idx.IndicatorSpecs {
		cp := make([]indicator.Spec, len(specs))
		copy(cp, specs)
		next.IndicatorSpecs[sym] = cp
	}
	for sym := range idx.NeedsIntraday {
		next.NeedsIntraday[sym] = struct{}{}
	}
	return next
}
