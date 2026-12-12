package stream

import (
	"encoding/json"
	"strings"
	"sync/atomic"

	"github.com/carpick/hackathon-2026-12-12/app/engine"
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
	BySymbol    map[string][]*CompiledRule
	LiveSymbols map[string]struct{}
}

type indexHolder struct {
	ptr atomic.Pointer[RuleIndex]
}

func (h *indexHolder) load() *RuleIndex {
	if idx := h.ptr.Load(); idx != nil {
		return idx
	}
	empty := &RuleIndex{BySymbol: map[string][]*CompiledRule{}, LiveSymbols: map[string]struct{}{}}
	return empty
}

func (h *indexHolder) store(idx *RuleIndex) {
	h.ptr.Store(idx)
}

func buildIndex(rules []rulerepo.Rule) (*RuleIndex, error) {
	idx := &RuleIndex{
		BySymbol:    make(map[string][]*CompiledRule),
		LiveSymbols: make(map[string]struct{}),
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
			if !strings.HasPrefix(sym, "EVAL:") {
				idx.LiveSymbols[sym] = struct{}{}
			}
		}
	}
	return idx, nil
}

func cloneIndexAdd(idx *RuleIndex, cr *CompiledRule) *RuleIndex {
	next := &RuleIndex{
		BySymbol:    make(map[string][]*CompiledRule, len(idx.BySymbol)+1),
		LiveSymbols: make(map[string]struct{}, len(idx.LiveSymbols)+1),
	}
	for sym, rules := range idx.BySymbol {
		cp := make([]*CompiledRule, len(rules))
		copy(cp, rules)
		next.BySymbol[sym] = cp
	}
	for sym := range idx.LiveSymbols {
		next.LiveSymbols[sym] = struct{}{}
	}
	sym := cr.Symbol
	list := append([]*CompiledRule{}, next.BySymbol[sym]...)
	list = append(list, cr)
	next.BySymbol[sym] = list
	if !strings.HasPrefix(sym, "EVAL:") {
		next.LiveSymbols[sym] = struct{}{}
	}
	return next
}

func cloneIndexRemoveRule(idx *RuleIndex, ruleID string) *RuleIndex {
	next := &RuleIndex{
		BySymbol:    make(map[string][]*CompiledRule),
		LiveSymbols: make(map[string]struct{}),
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
		}
	}
	return next
}

func valuesJSON(price float64) json.RawMessage {
	b, _ := json.Marshal(map[string]float64{"price": price})
	return json.RawMessage(b)
}
