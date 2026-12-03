package validation

import "context"

// When returns a validation rule that executes the given list of rules when the condition is true.
func When(condition bool, rules ...Rule) WhenRule {
	return WhenRule{
		condition: condition,
		rules:     rules,
		elseRules: []Rule{},
	}
}

// WhenRule is a validation rule that executes the given list of rules when the condition is true.
type WhenRule struct {
	condition bool
	rules     []Rule
	elseRules []Rule
}

// Override returns a copy of the rule with the given rules replacing the rules of the branch
// selected by the condition. The other branch is copied but otherwise left unchanged.
func (r WhenRule) Override(rules ...Rule) WhenRule {
	r.rules = cloneRules(r.rules)
	r.elseRules = cloneRules(r.elseRules)
	if r.condition {
		r.rules = withOverride(r.rules, rules)
	} else {
		r.elseRules = withOverride(r.elseRules, rules)
	}
	return r
}

// Validate checks if the condition is true and if so, it validates the value using the specified rules.
func (r WhenRule) Validate(value interface{}) error {
	return r.ValidateWithContext(nil, value)
}

// ValidateWithContext checks if the condition is true and if so, it validates the value using the specified rules.
func (r WhenRule) ValidateWithContext(ctx context.Context, value interface{}) error {
	if r.condition {
		return validateWithOptionalContext(ctx, value, r.rules...)
	}

	return validateWithOptionalContext(ctx, value, r.elseRules...)
}

// Else returns a validation rule that executes the given list of rules when the condition is false.
func (r WhenRule) Else(rules ...Rule) WhenRule {
	r.elseRules = rules
	return r
}
