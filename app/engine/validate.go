package engine

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
)

type CreateRuleInput struct {
	Name      string          `json:"name"`
	Symbols   []string        `json:"symbols"`
	Condition json.RawMessage `json:"condition"`
}

func ValidateCreateRule(raw []byte) (CreateRuleInput, Condition, string, error) {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	var in CreateRuleInput
	if err := dec.Decode(&in); err != nil {
		return CreateRuleInput{}, Condition{}, "", fmt.Errorf("invalid JSON: %v", err)
	}
	if err := validateSymbols(in.Symbols); err != nil {
		return CreateRuleInput{}, Condition{}, "", err
	}
	cond, err := validateCondition("condition", in.Condition)
	if err != nil {
		return CreateRuleInput{}, Condition{}, "", err
	}
	if err := validateIntervalMix(cond); err != nil {
		return CreateRuleInput{}, Condition{}, "", err
	}
	if err := validateCreateLimits(cond); err != nil {
		return CreateRuleInput{}, Condition{}, "", err
	}
	mode := ClassifyMode(cond)
	return in, cond, mode, nil
}

func validateSymbols(symbols []string) error {
	if len(symbols) == 0 {
		return fmt.Errorf("symbols: must not be empty")
	}
	for i, s := range symbols {
		if strings.TrimSpace(s) == "" {
			return fmt.Errorf("symbols[%d]: must not be empty", i)
		}
	}
	return nil
}

func validateCondition(path string, raw json.RawMessage) (Condition, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return Condition{}, fmt.Errorf("%s: invalid condition: %v", path, err)
	}
	if len(m) == 0 {
		return Condition{}, fmt.Errorf("%s: condition must not be empty", path)
	}

	if allRaw, ok := m["all"]; ok {
		if len(m) != 1 {
			return Condition{}, fmt.Errorf("%s: condition must have exactly one shape (all, any, comparison, or news)", path)
		}
		var items []json.RawMessage
		if err := json.Unmarshal(allRaw, &items); err != nil {
			return Condition{}, fmt.Errorf("%s.all: must be an array", path)
		}
		if len(items) == 0 {
			return Condition{}, fmt.Errorf("%s.all: must not be empty", path)
		}
		var out Condition
		out.All = make([]Condition, 0, len(items))
		for i, item := range items {
			child, err := validateCondition(fmt.Sprintf("%s.all[%d]", path, i), item)
			if err != nil {
				return Condition{}, err
			}
			out.All = append(out.All, child)
		}
		return out, nil
	}

	if anyRaw, ok := m["any"]; ok {
		if len(m) != 1 {
			return Condition{}, fmt.Errorf("%s: condition must have exactly one shape (all, any, comparison, or news)", path)
		}
		var items []json.RawMessage
		if err := json.Unmarshal(anyRaw, &items); err != nil {
			return Condition{}, fmt.Errorf("%s.any: must be an array", path)
		}
		if len(items) == 0 {
			return Condition{}, fmt.Errorf("%s.any: must not be empty", path)
		}
		var out Condition
		out.Any = make([]Condition, 0, len(items))
		for i, item := range items {
			child, err := validateCondition(fmt.Sprintf("%s.any[%d]", path, i), item)
			if err != nil {
				return Condition{}, err
			}
			out.Any = append(out.Any, child)
		}
		return out, nil
	}

	if _, ok := m["left"]; ok {
		return validateComparison(path, raw, m)
	}

	if newsRaw, ok := m["news"]; ok {
		if len(m) != 1 {
			return Condition{}, fmt.Errorf("%s: condition must have exactly one shape (all, any, comparison, or news)", path)
		}
		var news NewsCondition
		if string(newsRaw) != "null" {
			if err := json.Unmarshal(newsRaw, &news); err != nil {
				return Condition{}, fmt.Errorf("%s.news: invalid news condition", path)
			}
			if err := disallowUnknown(newsRaw, map[string]struct{}{"contains": {}}); err != nil {
				return Condition{}, fmt.Errorf("%s.news: %v", path, err)
			}
		}
		return Condition{News: &news}, nil
	}

	return Condition{}, fmt.Errorf("%s: condition must have exactly one shape (all, any, comparison, or news)", path)
}

func validateComparison(path string, raw json.RawMessage, m map[string]json.RawMessage) (Condition, error) {
	allowed := map[string]struct{}{
		"left": {}, "op": {}, "right": {},
	}
	if err := disallowUnknown(raw, allowed); err != nil {
		return Condition{}, fmt.Errorf("%s: %v", path, err)
	}
	var cmp struct {
		Left  json.RawMessage `json:"left"`
		Op    string          `json:"op"`
		Right json.RawMessage `json:"right"`
	}
	if err := json.Unmarshal(raw, &cmp); err != nil {
		return Condition{}, fmt.Errorf("%s: invalid comparison", path)
	}
	if len(cmp.Left) == 0 {
		return Condition{}, fmt.Errorf("%s.left: is required", path)
	}
	if cmp.Op == "" {
		return Condition{}, fmt.Errorf("%s.op: is required", path)
	}
	if len(cmp.Right) == 0 {
		return Condition{}, fmt.Errorf("%s.right: is required", path)
	}
	if _, ok := operators[cmp.Op]; !ok {
		return Condition{}, fmt.Errorf("%s.op: %q is not supported, use one of gt, gte, lt, lte, crosses_above, crosses_below", path, cmp.Op)
	}
	if err := validateOperand(path+".left", cmp.Left); err != nil {
		return Condition{}, err
	}
	if err := validateOperand(path+".right", cmp.Right); err != nil {
		return Condition{}, err
	}
	out := Condition{
		Comparison: true,
		Left:       cmp.Left,
		Op:         cmp.Op,
		Right:      cmp.Right,
	}
	if l, ok := compileOperand(cmp.Left); ok {
		out.leftC = l
	}
	if r, ok := compileOperand(cmp.Right); ok {
		out.rightC = r
	}
	return out, nil
}

func validateOperand(path string, raw json.RawMessage) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("%s: invalid operand", path)
	}
	if len(m) != 1 {
		return fmt.Errorf("%s: operand must have exactly one key", path)
	}
	for key, body := range m {
		switch key {
		case "value":
			var v float64
			if err := json.Unmarshal(body, &v); err != nil {
				return fmt.Errorf("%s.value: must be a number", path)
			}
			if !isFinite(v) {
				return fmt.Errorf("%s.value: must be a finite number", path)
			}
		case "price":
			if string(body) != "{}" && string(body) != "null" {
				var extra map[string]json.RawMessage
				if json.Unmarshal(body, &extra) == nil && len(extra) > 0 {
					return fmt.Errorf("%s.price: unexpected fields", path)
				}
			}
		case "field":
			var f string
			if err := json.Unmarshal(body, &f); err != nil || strings.TrimSpace(f) == "" {
				return fmt.Errorf("%s.field: must be a non-empty string", path)
			}
		case "indicator":
			return validateIndicator(path+".indicator", body)
		default:
			return fmt.Errorf("%s: unknown operand %q", path, key)
		}
	}
	return nil
}

func validateIndicator(path string, raw json.RawMessage) error {
	var ind IndicatorOperand
	if err := json.Unmarshal(raw, &ind); err != nil {
		return fmt.Errorf("%s: invalid indicator", path)
	}
	allowed := map[string]struct{}{
		"name": {}, "interval": {}, "time_period": {}, "output": {},
		"fast_period": {}, "slow_period": {}, "signal_period": {}, "sd": {},
	}
	if err := disallowUnknown(raw, allowed); err != nil {
		return fmt.Errorf("%s: %v", path, err)
	}
	if strings.TrimSpace(ind.Name) == "" {
		return fmt.Errorf("%s.name: is required", path)
	}
	if _, ok := allowedIntervals[ind.Interval]; !ok {
		return fmt.Errorf("%s.interval: %q is not supported, use one of 1min, 5min, 1h, 1day", path, ind.Interval)
	}
	if _, intraday := intradayIntervals[ind.Interval]; intraday {
		if _, ok := streamIndicators[ind.Name]; !ok {
			return fmt.Errorf("%s.name: %q is not computed locally for stream intervals, use one of sma, ema, rsi, macd, bbands, roc", path, ind.Name)
		}
	}
	switch ind.Name {
	case "macd":
		if ind.TimePeriod > 0 {
			return fmt.Errorf("%s.time_period: must not be set for macd, use fast_period, slow_period, signal_period", path)
		}
		if ind.FastPeriod < 0 || ind.SlowPeriod < 0 || ind.SignalPeriod < 0 {
			return fmt.Errorf("%s: macd periods must not be negative", path)
		}
		f, s, sig := MACDPeriods(ind)
		if f <= 0 || s <= 0 || sig <= 0 {
			return fmt.Errorf("%s: macd periods must be greater than 0", path)
		}
		if f >= s {
			return fmt.Errorf("%s: fast_period must be less than slow_period", path)
		}
		out := MACDOutput(ind)
		if ind.Output != nil {
			valid := false
			for _, o := range MACDOutputs() {
				if o == out {
					valid = true
					break
				}
			}
			if !valid {
				return fmt.Errorf("%s.output: %q is not valid for macd, use macd, macd_signal, or macd_hist", path, out)
			}
		}
	case "bbands":
		if err := validatePeriod(path, ind.TimePeriod); err != nil {
			return err
		}
		if ind.SD < 0 || (ind.SD != 0 && !ValidatedNumeric(ind.SD)) {
			return fmt.Errorf("%s.sd: must be a positive number", path)
		}
		out := BBandsOutput(ind)
		if ind.Output != nil {
			valid := false
			for _, o := range BBandsOutputs() {
				if o == out {
					valid = true
					break
				}
			}
			if !valid {
				return fmt.Errorf("%s.output: %q is not valid for bbands, use upper_band, middle_band, or lower_band", path, out)
			}
		}
	default:
		if err := validatePeriod(path, ind.TimePeriod); err != nil {
			return err
		}
	}
	return nil
}

func validatePeriod(path string, p int) error {
	if p <= 0 {
		return fmt.Errorf("%s.time_period: must be greater than 0", path)
	}
	return nil
}

// MaxIndicatorPeriod bounds indicator periods so warm-up fits the stream close ring
// (1000 bars) and backtest history requests stay within Twelve Data's outputsize.
const MaxIndicatorPeriod = 500

// validateCreateLimits applies checks that only gate new rules. They are kept out of
// ParseStoredCondition so rules already in the database keep loading at startup.
func validateCreateLimits(c Condition) error {
	if c.Comparison {
		if err := indicatorLimits("condition.left", c.Left); err != nil {
			return err
		}
		return indicatorLimits("condition.right", c.Right)
	}
	for _, ch := range c.All {
		if err := validateCreateLimits(ch); err != nil {
			return err
		}
	}
	for _, ch := range c.Any {
		if err := validateCreateLimits(ch); err != nil {
			return err
		}
	}
	return nil
}

func indicatorLimits(path string, raw json.RawMessage) error {
	op, err := ParseOperand(raw)
	if err != nil || op.Indicator == nil {
		return nil
	}
	ind := *op.Indicator
	path += ".indicator"
	switch ind.Name {
	case "macd":
		_, s, sig := MACDPeriods(ind)
		if s > MaxIndicatorPeriod || sig > MaxIndicatorPeriod {
			return fmt.Errorf("%s: macd periods must be at most %d", path, MaxIndicatorPeriod)
		}
	case "bbands":
		if ind.TimePeriod > MaxIndicatorPeriod {
			return fmt.Errorf("%s.time_period: must be at most %d", path, MaxIndicatorPeriod)
		}
	default:
		if ind.TimePeriod > MaxIndicatorPeriod {
			return fmt.Errorf("%s.time_period: must be at most %d", path, MaxIndicatorPeriod)
		}
		// Only multi-series indicators have outputs; any other value builds a context
		// key nothing computes, so the rule could never fire.
		if ind.Output != nil && *ind.Output != "" {
			return fmt.Errorf("%s.output: not supported for %s (only macd and bbands have outputs)", path, ind.Name)
		}
	}
	return nil
}

func validateIntervalMix(cond Condition) error {
	hasDaily := false
	hasIntra := false
	walkMix(cond, &hasDaily, &hasIntra)
	if hasDaily && hasIntra {
		return fmt.Errorf("condition: cannot mix daily operands (1day or field) with intraday intervals (1min, 5min, 1h) in the same rule")
	}
	return nil
}

func walkMix(c Condition, hasDaily, hasIntra *bool) {
	if c.News != nil {
		return
	}
	if c.Comparison {
		checkOperandMix(c.Left, hasDaily, hasIntra)
		checkOperandMix(c.Right, hasDaily, hasIntra)
		return
	}
	for _, child := range c.All {
		walkMix(child, hasDaily, hasIntra)
	}
	for _, child := range c.Any {
		walkMix(child, hasDaily, hasIntra)
	}
}

func checkOperandMix(raw json.RawMessage, hasDaily, hasIntra *bool) {
	op, err := ParseOperand(raw)
	if err != nil {
		return
	}
	if op.Field != nil {
		*hasDaily = true
		return
	}
	if op.Indicator == nil {
		return
	}
	switch op.Indicator.Interval {
	case "1day":
		*hasDaily = true
	case "1min", "5min", "1h":
		*hasIntra = true
	}
}

func disallowUnknown(raw json.RawMessage, allowed map[string]struct{}) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return err
	}
	for k := range m {
		if _, ok := allowed[k]; !ok {
			return fmt.Errorf("unknown field %q", k)
		}
	}
	return nil
}

func ValidatedNumeric(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
