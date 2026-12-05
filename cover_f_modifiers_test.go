package z_test

import (
	"math/big"
	"reflect"
	"testing"
	"time"

	z "github.com/leandroluk/golang-zod"
)

// coverFMods is the modifier surface shared by every schema type that offers
// DefaultFunc, Prefault, PrefaultFunc, Catch, CatchFunc and Readonly.
type coverFMods[T any] interface {
	z.Schema[T]
	DefaultFunc(fn func() T) z.DefaultSchema[T]
	Prefault(v T) z.PrefaultSchema[T]
	PrefaultFunc(fn func() T) z.PrefaultSchema[T]
	Catch(fallback T) z.CatchSchema[T]
	CatchFunc(fn func(issues []z.Issue) T) z.CatchSchema[T]
	Readonly() z.ReadonlySchema[T]
}

// coverFRunMods checks the behavior of the modifier methods against base schema s.
// good must parse successfully, bad (when non-nil) must fail and alt is a valid replacement value.
func coverFRunMods[T any](t *testing.T, name string, s coverFMods[T], good, bad any, alt T) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		want, err := s.Parse(good)
		if err != nil {
			t.Fatalf("base parse of good input: %v", err)
		}

		// DefaultFunc: supplier runs on every absent input and never on present input.
		calls := 0
		d := s.DefaultFunc(func() T { calls++; return alt })
		for i := 1; i <= 2; i++ {
			got, derr := d.Parse(nil)
			if derr != nil || !reflect.DeepEqual(got, alt) || calls != i {
				t.Fatalf("DefaultFunc absent #%d: got %v err %v calls %d", i, got, derr, calls)
			}
		}
		if got, derr := d.Parse(good); derr != nil || !reflect.DeepEqual(got, want) || (good != nil && calls != 2) {
			t.Fatalf("DefaultFunc present: got %v err %v calls %d", got, derr, calls)
		}

		// Prefault(v) on absent input is equivalent to parsing v with the schema.
		wantAlt, altErr := s.Parse(alt)
		pc := 0
		pf := s.PrefaultFunc(func() T { pc++; return alt })
		for label, p := range map[string]z.Schema[T]{"Prefault": s.Prefault(alt), "PrefaultFunc": pf} {
			got, perr := p.Parse(nil)
			if (perr == nil) != (altErr == nil) || (perr == nil && !reflect.DeepEqual(got, wantAlt)) {
				t.Fatalf("%s absent: got %v err %v, base(alt)=%v err %v", label, got, perr, wantAlt, altErr)
			}
		}
		if pc != 1 {
			t.Fatalf("PrefaultFunc supplier calls on absent input: %d", pc)
		}
		if got, perr := pf.Parse(good); perr != nil || !reflect.DeepEqual(got, want) || (good != nil && pc != 1) {
			t.Fatalf("PrefaultFunc present: got %v err %v calls %d", got, perr, pc)
		}

		// Catch / CatchFunc: fallbacks only replace failures.
		c := s.Catch(alt)
		var seen []z.Issue
		cf := s.CatchFunc(func(issues []z.Issue) T { seen = issues; return alt })
		if got, cerr := c.Parse(good); cerr != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Catch on good input: got %v err %v", got, cerr)
		}
		if got, cerr := cf.Parse(good); cerr != nil || !reflect.DeepEqual(got, want) || seen != nil {
			t.Fatalf("CatchFunc on good input: got %v err %v issues %v", got, cerr, seen)
		}
		if bad != nil {
			if got, cerr := c.Parse(bad); cerr != nil || !reflect.DeepEqual(got, alt) {
				t.Fatalf("Catch on bad input: got %v err %v", got, cerr)
			}
			if got, cerr := cf.Parse(bad); cerr != nil || !reflect.DeepEqual(got, alt) || len(seen) == 0 {
				t.Fatalf("CatchFunc on bad input: got %v err %v issues %v", got, cerr, seen)
			}
		}

		// Readonly leaves parsing untouched.
		ro := s.Readonly()
		if got, rerr := ro.Parse(good); rerr != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("Readonly: got %v err %v", got, rerr)
		}
		if bad != nil {
			if _, rerr := ro.Parse(bad); rerr == nil {
				t.Fatal("Readonly must still reject bad input")
			}
		}
	})
}

type coverFPerson struct {
	Name string `json:"name"`
}

func coverFPersonSchema() *z.StructSchema[coverFPerson] {
	return z.Struct(func(s *z.StructBuilder, p *coverFPerson) { s.Field(&p.Name, z.String()) })
}

func coverFObj(field string) *z.ObjectSchema {
	return z.Object(func(s *z.ObjectBuilder) { s.Field(field, z.String()) })
}

// @spec REQ-PIPE-001 REQ-PIPE-002
func TestCoverFModifierMethods(t *testing.T) {
	coverFRunMods[string](t, "string", z.String(), "ab", 5, "alt")
	coverFRunMods[float64](t, "number", z.Number(), 1.5, "x", 9.0)
	coverFRunMods[int](t, "int", z.Int(), 3, "x", 7)
	coverFRunMods[*big.Int](t, "bigint", z.BigInt(), big.NewInt(5), []int{}, big.NewInt(9))
	coverFRunMods[bool](t, "boolean", z.Boolean(), true, "x", false)
	coverFRunMods[time.Time](t, "date", z.Date(), time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), "x", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	coverFRunMods[[]byte](t, "bytes", z.Bytes(), []byte("a"), 5, []byte("z"))
	coverFRunMods[string](t, "literal", z.Literal("a", "b"), "a", "zzz", "b")
	coverFRunMods[string](t, "enum", z.Enum("a", "b"), "a", "q", "b")
	coverFRunMods[[]string](t, "array", z.Array(z.String()), []any{"a"}, "x", []string{"z"})
	coverFRunMods[map[string]int](t, "map", z.Map(z.String(), z.Int()), map[string]any{"a": 1}, "x", map[string]int{"k": 1})
	coverFRunMods[map[string]int](t, "record", z.Record(z.String(), z.Int()), map[string]any{"a": 1}, "x", map[string]int{"k": 1})
	coverFRunMods[map[string]struct{}](t, "set", z.Set(z.String()), []any{"a"}, "x", map[string]struct{}{"z": {}})
	coverFRunMods[[]any](t, "tuple", z.Tuple(z.String(), z.Int()), []any{"a", 1}, "x", []any{"b", 2})
	coverFRunMods[z.Dyn](t, "object", coverFObj("a"), z.Dyn{"a": "x"}, "x", z.Dyn{"a": "y"})
	coverFRunMods[any](t, "intersection", z.Intersection(coverFObj("a"), coverFObj("b")),
		z.Dyn{"a": "x", "b": "y"}, "x", z.Dyn{"a": "1", "b": "2"})
	coverFRunMods[any](t, "union", z.Union(z.String(), z.Int()), "a", true, "alt")
	coverFRunMods[any](t, "any", z.Any(), "a", nil, "alt")
	coverFRunMods[any](t, "null", z.Null(), nil, "x", nil)
	coverFRunMods[string](t, "refined", z.Refine(z.String(), func(v string) bool { return len(v) > 1 }), "ab", "a", "xyz")
	coverFRunMods[coverFPerson](t, "struct", coverFPersonSchema(), map[string]any{"name": "a"}, "x", coverFPerson{Name: "z"})
}

// coverFPtrer is the Ptr surface shared by the schema types that offer it.
type coverFPtrer[T any] interface {
	z.Schema[T]
	Ptr() *z.PtrSchema[T]
}

func coverFRunPtr[T any](t *testing.T, name string, s coverFPtrer[T], good, bad any) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		want, err := s.Parse(good)
		if err != nil {
			t.Fatalf("base parse: %v", err)
		}
		p := s.Ptr()
		if got, perr := p.Parse(nil); perr != nil || got != nil {
			t.Fatalf("absent input must yield nil, got %v err %v", got, perr)
		}
		got, perr := p.Parse(good)
		if perr != nil || got == nil || !reflect.DeepEqual(*got, want) {
			t.Fatalf("present input: got %v err %v", got, perr)
		}
		if _, perr = p.Parse(bad); perr == nil {
			t.Fatal("bad input must be rejected")
		}
		if p.Unwrap() == nil {
			t.Fatal("Unwrap must return the inner schema")
		}
	})
}

// @spec REQ-OBJ-004
func TestCoverFPtrMethods(t *testing.T) {
	coverFRunPtr[string](t, "enum", z.Enum("a", "b"), "a", "q")
	coverFRunPtr[float64](t, "number", z.Number(), 1.5, "x")
	coverFRunPtr[*big.Int](t, "bigint", z.BigInt(), big.NewInt(5), []int{})
	coverFRunPtr[bool](t, "boolean", z.Boolean(), true, "x")
	coverFRunPtr[time.Time](t, "date", z.Date(), time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC), "x")
	coverFRunPtr[[]byte](t, "bytes", z.Bytes(), []byte("a"), 5)
	coverFRunPtr[string](t, "literal", z.Literal("a"), "a", "q")
	coverFRunPtr[string](t, "refined", z.Refine(z.String(), func(v string) bool { return len(v) > 1 }), "ab", "a")
	coverFRunPtr[string](t, "string", z.String(), "ab", 5)
	coverFRunPtr[coverFPerson](t, "struct", coverFPersonSchema(), map[string]any{"name": "a"}, "x")
	coverFRunPtr[[]string](t, "array", z.Array(z.String()), []any{"a"}, "x")
	coverFRunPtr[map[string]int](t, "map", z.Map(z.String(), z.Int()), map[string]any{"a": 1}, "x")
	coverFRunPtr[map[string]int](t, "record", z.Record(z.String(), z.Int()), map[string]any{"a": 1}, "x")
}

// A Ptr over a schema whose node yields a foreign type reports failure instead of a bogus pointer.
func TestCoverFPtrRejectsForeignNodeOutput(t *testing.T) {
	bad := z.NewTestSchema[string](func(ctx any, in any) (any, bool) { return 42, true })
	if got, err := z.Ptr(bad).Parse("x"); err == nil || got != nil {
		t.Fatalf("expected failure, got %v err %v", got, err)
	}
}

// @spec REQ-CORE-002
func TestCoverFMetaOnWrappersAndHelpers(t *testing.T) {
	desc := func(m *z.MetaBuilder) { m.Description("d") }
	str := z.String()
	opt := func(s z.AnySchema) {
		t.Helper()
		if s.GetMeta().Description != "d" {
			t.Fatalf("%T: description not set", s)
		}
	}
	opt(str.Optional().Meta(desc))
	opt(str.Nullable().Meta(desc))
	opt(str.Nullish().Meta(desc))
	opt(str.Default("x").Meta(desc))
	opt(str.Prefault("x").Meta(desc))
	opt(str.Catch("x").Meta(desc))
	opt(str.Readonly().Meta(desc))
	opt(str.Ptr().Meta(desc))

	opt(z.CustomFn[any](func(v any) bool { return true }).Meta(desc))
	opt(z.Success[string](str).Meta(desc))
	opt(z.Transform(str, func(v string) (int, error) { return 1, nil }).Meta(desc))
	opt(z.Pipe[string, string](str, z.String()).Meta(desc))
	opt(z.Preprocess[string](func(raw any) any { return raw }, str).Meta(desc))
	opt(z.NonOptional[string](str.Optional()).Meta(desc))
	opt(z.NaN().Meta(desc))
	opt(z.JSON().Meta(desc))
	opt(z.Refine(str, func(v string) bool { return true }).Meta(desc))
	opt(z.Codec[string, string](str, z.String(), func(s string) (string, error) { return s, nil }, nil).Meta(desc))

	// Meta returns a copy: the receiver keeps its own metadata.
	if str.Optional().GetMeta().Description != "" {
		t.Fatal("base metadata must be untouched")
	}
}
