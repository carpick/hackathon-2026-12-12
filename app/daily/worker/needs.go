package worker

import (
	"strings"

	dailysvc "github.com/carpick/hackathon-2026-12-12/app/daily/service"
	"github.com/carpick/hackathon-2026-12-12/app/engine"
	rulerepo "github.com/carpick/hackathon-2026-12-12/app/rule/repository"
)

// DataKind identifies a deduplicated market fetch.
type DataKind string

const (
	KindDailyCandles DataKind = "daily_candles"
	KindField        DataKind = "field"
	KindNews         DataKind = "news"
)

// DataNeed is a unique (symbol, data_need) pair across all rules.
type DataNeed struct {
	Symbol string
	Kind   DataKind
	Field  string // set when Kind == KindField (full field ref)
}

func (n DataNeed) Key() string {
	switch n.Kind {
	case KindField:
		return n.Symbol + "|field|" + n.Field
	case KindNews:
		return n.Symbol + "|news"
	default:
		return n.Symbol + "|daily"
	}
}

type parsedRule struct {
	Rule      rulerepo.Rule
	Condition engine.Condition
}

func collectNeeds(rules []parsedRule) map[string]DataNeed {
	out := make(map[string]DataNeed)
	for _, pr := range rules {
		for _, sym := range pr.Rule.Symbols {
			switch pr.Rule.Mode {
			case engine.ModeNews:
				addNeed(out, DataNeed{Symbol: sym, Kind: KindNews})
			case engine.ModeDaily:
				addNeed(out, DataNeed{Symbol: sym, Kind: KindDailyCandles})
				for _, f := range dailysvc.CollectFieldPaths(pr.Condition) {
					addNeed(out, DataNeed{Symbol: sym, Kind: KindField, Field: f})
				}
			case engine.ModeStream:
				addNeed(out, DataNeed{Symbol: sym, Kind: KindDailyCandles})
			}
		}
	}
	return out
}

func addNeed(m map[string]DataNeed, n DataNeed) {
	m[n.Key()] = n
}

// newsContains extracts optional keyword filter from a news rule.
func newsContains(cond engine.Condition) string {
	if cond.News != nil && strings.TrimSpace(cond.News.Contains) != "" {
		return strings.TrimSpace(cond.News.Contains)
	}
	return ""
}
