package validation_test

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"strconv"
	"testing"

	"github.com/go-ozzo/ozzo-validation/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pathKeyBizID is the integer business number that indexes the approval form's
// detail table. A named integer type exercises the same key rendering as int.
type pathKeyBizID int

// pathKeyStringID is a business number stored as a string, including numeric ones
// such as "12".
type pathKeyStringID string

// pathKeyRow is one detail row. Its only field error carries the row marker, so a
// test can prove a path segment points back at the exact source row and not at a
// positional neighbor.
type pathKeyRow struct {
	ID     int    `json:"id"`
	Marker string `json:"marker"`
	Name   string `json:"name"`
}

func (r *pathKeyRow) Validate() error {
	return validation.ValidateStruct(r,
		validation.Field(&r.Name, validation.By(func(value interface{}) error {
			if r.Name == "" {
				return validation.NewError("pathkey_name_required",
					fmt.Sprintf("row id=%d marker=%s: name is required", r.ID, r.Marker))
			}
			return nil
		})),
	)
}

// pathKeyLeafSegments returns the FieldError keyed by the table-level segment
// immediately above the leaf "name" field, whatever the nesting prefix is.
func pathKeyLeafSegments(t *testing.T, err error) map[string]validation.FieldError {
	t.Helper()
	out := make(map[string]validation.FieldError)
	for _, fe := range validation.Flatten(err) {
		if n := len(fe.Path); n >= 2 && fe.Path[n-1] == "name" {
			out[fe.Path[n-2]] = fe
		}
	}
	return out
}

func pathKeySegmentSet(segments map[string]validation.FieldError) []string {
	set := make([]string, 0, len(segments))
	for segment := range segments {
		set = append(set, segment)
	}
	return set
}

// The headline incident: one submission with three failing rows in an
// integer-numbered table must return three errors, each carrying the bare decimal
// business number of its own row (no "<... Value>" type segment).
func TestPathKeyThreeIntegerRowsAllRetained(t *testing.T) {
	rows := map[pathKeyBizID]*pathKeyRow{
		11: {ID: 11, Marker: "m-11", Name: "ok"},
		12: {ID: 12, Marker: "m-12", Name: ""},
		13: {ID: 13, Marker: "m-13", Name: ""},
		14: {ID: 14, Marker: "m-14", Name: ""},
		15: {ID: 15, Marker: "m-15", Name: "ok"},
	}

	err := validation.Validate(rows, validation.Each())
	errs, ok := err.(validation.Errors)
	require.True(t, ok, "expected validation.Errors, got %T: %v", err, err)
	assert.Len(t, errs, 3, "three failing rows at one level must not collapse")

	bySegment := pathKeyLeafSegments(t, err)
	require.Len(t, bySegment, 3)
	for _, id := range []int{12, 13, 14} {
		segment := strconv.Itoa(id)
		fe, exists := bySegment[segment]
		require.True(t, exists, "business id %d has no path segment; got %v", id, pathKeySegmentSet(bySegment))
		assert.Equal(t, []string{segment, "name"}, fe.Path)
		assert.Contains(t, fe.Message, fmt.Sprintf("marker=m-%d", id),
			"segment %q must point back to row %d", segment, id)
	}

	for _, fe := range validation.Flatten(err) {
		for _, segment := range fe.Path {
			assert.NotContains(t, segment, "<", "type-name wrapper leaked into path: %v", fe.Path)
			assert.NotContains(t, segment, ">", "type-name wrapper leaked into path: %v", fe.Path)
		}
	}
}

// A table whose numbers are strings keeps the numeric string as the business key.
// The segment "12" must resolve to the row keyed "12"; treating it as a 0-based
// array index would land on cell 13 (business id 13 in the positional decoy).
func TestPathKeyStringNumericIDsResolveToOwnRow(t *testing.T) {
	rows := map[string]*pathKeyRow{
		"11": {ID: 11, Marker: "m-11", Name: "ok"},
		"12": {ID: 12, Marker: "m-12", Name: ""},
		"13": {ID: 13, Marker: "m-13", Name: ""},
	}

	err := validation.Validate(rows, validation.Each())
	bySegment := pathKeyLeafSegments(t, err)

	fe12, ok := bySegment["12"]
	require.True(t, ok, "missing segment 12; got %v", pathKeySegmentSet(bySegment))
	assert.Equal(t, []string{"12", "name"}, fe12.Path)
	assert.Contains(t, fe12.Message, "marker=m-12")
	fe13, ok := bySegment["13"]
	require.True(t, ok)
	assert.Contains(t, fe13.Message, "marker=m-13")

	// The page highlights by business key lookup, exactly as the emitted path
	// supports. The positional slice below is the trap the old behavior fell into:
	// index 12 is the 13th cell and holds business id 13.
	positional := make([]*pathKeyRow, 14)
	for i := range positional {
		positional[i] = &pathKeyRow{ID: i + 1, Marker: fmt.Sprintf("pos-%d", i)}
	}
	keyResolved := rows["12"]
	indexResolved := positional[12]
	require.NotSame(t, keyResolved, indexResolved)
	assert.Equal(t, 12, keyResolved.ID)
	assert.Equal(t, 13, indexResolved.ID, "document the off-by-one positional misread")
}

// A nil/empty "empty key" and the explicit empty-string key are two different map
// keys and must each keep one error, including in the JSON returned to the page.
func TestPathKeyEmptyKeyAndEmptyStringKeyEachSurvive(t *testing.T) {
	rows := map[any]*pathKeyRow{
		nil: {ID: -1, Marker: "marker-nil-key", Name: ""},
		"":  {ID: 0, Marker: "marker-empty-string-key", Name: ""},
		12:  {ID: 12, Marker: "marker-12", Name: ""},
	}

	err := validation.Validate(rows, validation.Each())
	errs, ok := err.(validation.Errors)
	require.True(t, ok)
	assert.Len(t, errs, 3, "nil key and empty-string key must not merge")
	assert.Contains(t, errs, "")
	assert.Contains(t, errs, "<nil>")

	bySegment := pathKeyLeafSegments(t, err)
	require.Len(t, bySegment, 3)
	assert.Contains(t, bySegment[""].Message, "marker-empty-string-key")
	assert.Contains(t, bySegment["<nil>"].Message, "marker-nil-key")
	assert.Contains(t, bySegment["12"].Message, "marker-12")

	raw, marshalErr := json.Marshal(err)
	require.NoError(t, marshalErr)
	var encoded map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &encoded))
	assert.Contains(t, encoded, "")
	assert.Contains(t, encoded, "<nil>")
	assert.Contains(t, encoded, "12")
}

// The randomized property gate: 3000 groups of random keys (integer and string
// business numbers, named types, empty/nil keys, mixed interface maps). Every bad
// key must produce exactly one path segment that points at its own row.
func TestPathKeyRandomKeyGroups3000(t *testing.T) {
	rng := rand.New(rand.NewSource(0x5eed_2026_1209))
	const groups = 3000

	randomScalarKey := func() any {
		switch rng.Intn(9) {
		case 0:
			return []int{0, 1, 12, 42, -7, rng.Intn(5000)}[rng.Intn(6)]
		case 1:
			return []pathKeyBizID{0, 1, 12, 42, pathKeyBizID(rng.Intn(5000))}[rng.Intn(5)]
		case 2:
			return int64(rng.Intn(5000))
		case 3:
			return uint64(rng.Intn(5000))
		case 4:
			return []string{"", "0", "12", "100", strconv.Itoa(rng.Intn(5000)),
				"row-" + strconv.Itoa(rng.Intn(100)), "a/b", "x.y", "~tilde"}[rng.Intn(9)]
		case 5:
			return pathKeyStringID([]string{"", "12", "id-" + strconv.Itoa(rng.Intn(5000))}[rng.Intn(3)])
		case 6:
			return true
		case 7:
			return float64(rng.Intn(5000)) + 0.5
		default:
			return nil
		}
	}

	for group := 0; group < groups; group++ {
		keyCount := 1 + rng.Intn(24)
		rows := make(map[any]*pathKeyRow, keyCount)
		want := make(map[string]*pathKeyRow, keyCount)
		usedCanonical := make(map[string]bool, keyCount)
		badCount := 0

		for i := 0; i < keyCount; i++ {
			key := randomScalarKey()
			canonical := fmt.Sprintf("%v", key)
			if usedCanonical[canonical] {
				continue
			}
			usedCanonical[canonical] = true
			bad := rng.Intn(2) == 0
			row := &pathKeyRow{
				ID:     i,
				Marker: fmt.Sprintf("g%d-k%d-%s", group, i, canonical),
			}
			if bad {
				row.Name = ""
				badCount++
			} else {
				row.Name = "valid-name"
			}
			rows[key] = row
			if bad {
				want[canonical] = row
			}
		}

		err := validation.Validate(rows, validation.Each())
		if badCount == 0 {
			assert.NoError(t, err, "group %d with no bad rows must validate", group)
			continue
		}

		errs, ok := err.(validation.Errors)
		if !assert.True(t, ok, "group %d: expected Errors, got %T", group, err) {
			continue
		}
		assert.Lenf(t, errs, badCount, "group %d: lost/merged errors", group)

		bySegment := pathKeyLeafSegments(t, err)
		assert.Lenf(t, bySegment, badCount, "group %d: flattened segments mismatch", group)
		for canonical, row := range want {
			fe, exists := bySegment[canonical]
			if !assert.Truef(t, exists, "group %d: missing segment %q (keys %v)", group, canonical, pathKeySegmentSet(bySegment)) {
				continue
			}
			assert.Equalf(t, []string{canonical, "name"}, fe.Path, "group %d segment path", group)
			assert.Containsf(t, fe.Message, row.Marker, "group %d segment %q misattributed", group, canonical)
		}
	}
}

// The production shape: an approval form with a nested detail table keyed by
// auto-increment integer ids 1..1000. Validation must still return one path per bad
// row and attribute it to the original row even when many rows fail together.
func TestPathKeyNestedAutoIncrement1000Attribution(t *testing.T) {
	const n = 1000
	form := &pathKeyApprovalForm{
		FormNo: "APPROVAL-2026-0001",
		Lines:  make(map[int]*pathKeyPerfLine, n),
	}
	badIDs := map[int]bool{12: true, 100: true, 999: true}
	rng := rand.New(rand.NewSource(4242))
	for id := 1; id <= n; id++ {
		bad := badIDs[id] || rng.Intn(10) == 0
		line := &pathKeyPerfLine{Code: "ITEM", Name: "line-" + strconv.Itoa(id), Qty: id}
		if bad {
			line.Name = ""
		}
		form.Lines[id] = line
	}

	err := validation.ValidateStruct(form,
		validation.Field(&form.FormNo, validation.Required, validation.Length(1, 40)),
		validation.Field(&form.Lines, validation.Each()),
	)
	errs, ok := err.(validation.Errors)
	require.True(t, ok)

	linesErrs, ok := errs["lines"].(validation.Errors)
	require.True(t, ok, "the Lines field must carry the nested per-row Errors")

	expectedBad := 0
	for _, line := range form.Lines {
		if line.Name == "" {
			expectedBad++
		}
	}
	assert.Len(t, linesErrs, expectedBad, "every bad auto-increment row must survive at the row level")

	bySegment := pathKeyLeafSegments(t, err)
	require.Len(t, bySegment, expectedBad)
	for id, line := range form.Lines {
		if line.Name != "" {
			continue
		}
		segment := strconv.Itoa(id)
		fe, exists := bySegment[segment]
		require.True(t, exists, "auto-increment id %d lost", id)
		assert.Equal(t, []string{"lines", segment, "name"}, fe.Path)
	}
}

// EachUntilFirstError shares the map-key naming path and must not emit the
// angle-bracket type segment either.
func TestPathKeyEachUntilFirstErrorMapKey(t *testing.T) {
	rows := map[pathKeyBizID]*pathKeyRow{
		12: {ID: 12, Marker: "m-12", Name: ""},
		13: {ID: 13, Marker: "m-13", Name: ""},
	}
	err := validation.Validate(rows, validation.EachUntilFirstError())
	errs, ok := err.(validation.Errors)
	require.True(t, ok)
	assert.Len(t, errs, 1)
	for key := range errs {
		assert.NotContains(t, key, "<")
		assert.NotContains(t, key, ">")
		if key != "12" && key != "13" {
			t.Fatalf("unexpected key %q", key)
		}
	}
}

// The struct-field-name error road and its deterministic ordering are out of scope
// for the key fix and must keep their existing shape and sort order.
func TestPathKeyStructFieldRoadAndOrderUnchanged(t *testing.T) {
	type approvalHeader struct {
		Zeta  string `json:"zeta"`
		Alpha string `json:"alpha"`
	}
	header := approvalHeader{}
	err := validation.ValidateStruct(&header,
		validation.Field(&header.Zeta, validation.Required),
		validation.Field(&header.Alpha, validation.Required),
	)
	assert.EqualError(t, err, "alpha: cannot be blank; zeta: cannot be blank.")
}

type pathKeyApprovalForm struct {
	FormNo string                   `json:"formNo"`
	Lines  map[int]*pathKeyPerfLine `json:"lines"`
}

type pathKeyPerfLine struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

func (l *pathKeyPerfLine) Validate() error {
	return validation.ValidateStruct(l,
		validation.Field(&l.Code, validation.Required, validation.Length(1, 32)),
		validation.Field(&l.Name, validation.Required, validation.Length(1, 64)),
		validation.Field(&l.Qty, validation.Required, validation.Min(1), validation.Max(10000)),
	)
}

func newPathKeyPerfForm(n int, allBad bool) *pathKeyApprovalForm {
	form := &pathKeyApprovalForm{
		FormNo: "APPROVAL-PERF-0001",
		Lines:  make(map[int]*pathKeyPerfLine, n),
	}
	for id := 1; id <= n; id++ {
		line := &pathKeyPerfLine{Code: "ITEM-CODE", Name: "detail line name", Qty: id}
		if allBad {
			line.Name = ""
			line.Code = ""
		}
		form.Lines[id] = line
	}
	return form
}

// BenchmarkPathKeyNestedAutoIncrement1000 measures the production-shaped nested
// validation over 1000 auto-increment integer-keyed rows, all failing (worst case
// for error construction and key retention).
func BenchmarkPathKeyNestedAutoIncrement1000(b *testing.B) {
	form := newPathKeyPerfForm(1000, true)
	fields := []*validation.FieldRules{
		validation.Field(&form.FormNo, validation.Required, validation.Length(1, 40)),
		validation.Field(&form.Lines, validation.Each()),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := validation.ValidateStruct(form, fields...); err == nil {
			b.Fatal("expected validation errors")
		}
	}
}

// BenchmarkPathKeyNestedAutoIncrement1000Flatten additionally walks every error
// into the flat field-path list the page highlight consumes.
func BenchmarkPathKeyNestedAutoIncrement1000Flatten(b *testing.B) {
	form := newPathKeyPerfForm(1000, true)
	fields := []*validation.FieldRules{
		validation.Field(&form.FormNo, validation.Required, validation.Length(1, 40)),
		validation.Field(&form.Lines, validation.Each()),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		err := validation.ValidateStruct(form, fields...)
		flat := validation.Flatten(err)
		if len(flat) != 2000 { // 1000 rows x code+name failures (qty stays valid)
			b.Fatalf("expected 2000 field errors, got %d", len(flat))
		}
	}
}
