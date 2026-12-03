package validation

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

type overrideModel struct {
	Email string
	Name  string
}

type overrideValidatable string

func (v overrideValidatable) Validate() error {
	if string(v) == "bad" {
		return errors.New("bad value")
	}
	return nil
}

type overrideCountingValue struct {
	validated bool
}

func (v *overrideCountingValue) Validate() error {
	v.validated = true
	return nil
}

func TestFieldRulesOverrideIsPerCall(t *testing.T) {
	m := overrideModel{}
	email := Field(&m.Email, Required)
	name := Field(&m.Name, Required)

	err := ValidateStruct(&m, email)
	assert.EqualError(t, err, "Email: cannot be blank.")
	err = ValidateStructWithContext(context.Background(), &m, email)
	assert.EqualError(t, err, "Email: cannot be blank.")

	optional := email.Override()
	err = ValidateStruct(&m, optional)
	assert.NoError(t, err)
	err = ValidateStructWithContext(context.Background(), &m, optional)
	assert.NoError(t, err)

	// The override was derived for one call only; the shared rule set still requires the field.
	err = ValidateStruct(&m, email, name)
	assert.EqualError(t, err, "Email: cannot be blank; Name: cannot be blank.")
	assert.Len(t, email.rules, 1, "the original rule slice must not be modified")
}

func TestFieldRulesOverrideDoesNotAliasSharedRules(t *testing.T) {
	shared := make([]Rule, 1, 8)
	shared[0] = Required

	first := overrideModel{}
	second := overrideModel{}
	firstEmail := Field(&first.Email, shared...)
	secondEmail := Field(&second.Email, shared...)

	backing := shared[:cap(shared)]
	before := make([]Rule, len(backing))
	copy(before, backing)

	optionalFirst := firstEmail.Override()
	assert.NoError(t, ValidateStruct(&first, optionalFirst))
	assert.EqualError(t, ValidateStruct(&second, secondEmail), "Email: cannot be blank.")
	assert.Equal(t, before, shared[:cap(shared)], "the shared rules backing array must stay untouched")
}

func TestOverrideDoesNotAliasSharedRuleSlice(t *testing.T) {
	baseRule := &validateAbc{}
	override := &validateXyz{}
	shared := make([]Rule, 1, 8)
	shared[0] = baseRule

	each := Each(shared...)
	before := make([]Rule, cap(each.rules))
	copy(before, each.rules[:cap(each.rules)])
	derived := each.Override(override)
	backingAfter := each.rules[:cap(each.rules)]
	assert.Equal(t, before, backingAfter, "deriving an override must not write into the shared backing array")

	assert.NoError(t, each.Validate([]string{"abc"}))
	assert.EqualError(t, derived.Validate([]string{"abc"}), "0: error xyz.")
}

func TestOverrideNestedEachAndWhen(t *testing.T) {
	items := []string{"", "abc"}
	baseEach := Each(Required)
	assert.EqualError(t, Validate(items, baseEach), "0: cannot be blank.")
	assert.NoError(t, Validate(items, baseEach.Override()))

	baseWhen := When(true, Required)
	assert.EqualError(t, Validate("", baseWhen), "cannot be blank")
	assert.NoError(t, Validate("", baseWhen.Override()))

	// Overrides must survive a level of Each and When instead of falling back to the
	// original rules stored by those value types.
	nested := Each(Each(When(true, Required)))
	assert.EqualError(t, Validate([][]string{{""}}, nested), "0: (0: cannot be blank.).")
	assert.NoError(t, Validate([][]string{{""}}, nested.Override(Each(When(true, Override())))))
}

func TestOverrideAndSkipPosition(t *testing.T) {
	value := &overrideCountingValue{}

	// Skip before the override wins: neither the override rules nor the value Validate run.
	err := Validate(value, Skip, Override(Required))
	assert.NoError(t, err)
	assert.False(t, value.validated)

	// Override before Skip replaces the remaining original rules. The original Skip is gone,
	// so the value Validate still runs after the replacement rules pass.
	err = Validate(value, Override(), Skip)
	assert.NoError(t, err)
	assert.True(t, value.validated)

	// A Skip inside the replacement list keeps its usual meaning.
	value = &overrideCountingValue{}
	err = Validate(value, Override(Skip))
	assert.NoError(t, err)
	assert.False(t, value.validated)
}

func TestKeyRulesOverrideAndMissingKey(t *testing.T) {
	m := map[string]interface{}{}

	present := map[string]interface{}{"X": ""}
	assert.NoError(t, Validate(present, Map(Key("X", Required).Override())))

	// A custom Required error from the original rules must not leak into the override.
	key := Key("X", Required.Error("is required"))
	assert.EqualError(t, Validate(m, Map(key)), "X: is required.")
	assert.EqualError(t, Validate(m, Map(key.Override(Length(3, 5)))), "X: required key is missing.")

	// A missing key follows the override's own customized error.
	assert.EqualError(t, Validate(m, Map(key.Override(Required.Error("override required")))), "X: override required.")

	// A manual Skip before the override keeps the missing-key fallback.
	assert.EqualError(t, Validate(m, Map(Key("X", Skip, Override(Required.Error("inside")),
		Required.Error("is required")))), "X: required key is missing.")

}

func TestWhenRuleOverrideSelectedBranch(t *testing.T) {
	assert.NoError(t, Validate("", When(true, Required).Override()))
	assert.EqualError(t, Validate("", When(false, Required).Override(Required)), "cannot be blank")
	assert.NoError(t, Validate("", When(false, Required).Else(Required).Override()))
}

func TestEachUntilFirstErrorOverride(t *testing.T) {
	base := EachUntilFirstError(Required)
	assert.EqualError(t, Validate([]string{"", "abc"}, base), "0: cannot be blank.")
	assert.NoError(t, Validate([]string{"", "abc"}, base.Override()))
}

func TestOverrideWithContext(t *testing.T) {
	type key int
	const k key = 1
	ctx := context.WithValue(context.Background(), k, "abc")
	rule := WithContext(func(ctx context.Context, value interface{}) error {
		if ctx.Value(k) != value.(string) {
			return errors.New("unexpected context")
		}
		return nil
	})

	assert.NoError(t, ValidateWithContext(ctx, "abc", Override(rule)))
	assert.EqualError(t, ValidateWithContext(context.WithValue(context.Background(), k, "xyz"), "abc", Override(rule)), "unexpected context")
}

func TestOverrideEmptyRuleListStillValidatesValue(t *testing.T) {
	assert.EqualError(t, Validate(overrideValidatable("bad"), Override()), "bad value")
	assert.NoError(t, Validate(overrideValidatable("ok"), Override()))
}
