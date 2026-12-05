package z_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	stdjson "encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	z "github.com/leandroluk/golang-zod"
)

// --- extras ---

// @spec REQ-EXT-001
func TestCoverFObjectFieldKinds(t *testing.T) {
	s := z.Object(func(b *z.ObjectBuilder) {
		b.Field("custom", z.CustomFn[string](func(v any) bool { return v == "ok" }))
		b.Field("nan", z.NaN())
		b.Field("json", z.JSON())
		b.Field("success", z.Success[string](z.String()))
		b.Field("nonopt", z.NonOptional[string](z.String().Optional()))
	})
	got, err := s.Parse(z.Dyn{"custom": "ok", "nan": math.NaN(), "json": z.Dyn{"a": []any{1}}, "success": 5, "nonopt": "v"})
	if err != nil {
		t.Fatal(err)
	}
	if got["custom"] != "ok" || got["success"] != false || got["nonopt"] != "v" || got["json"] == nil {
		t.Fatalf("unexpected output: %v", got)
	}
	if f, _ := got["nan"].(float64); !math.IsNaN(f) {
		t.Fatalf("nan: %v", got["nan"])
	}
}

func TestCoverFJSONValueRejectsNestedInvalid(t *testing.T) {
	bad := make(chan int)
	for name, in := range map[string]any{
		"slice": []any{"a", bad},
		"map":   map[string]any{"k": bad},
		"nan":   math.NaN(),
	} {
		if _, err := z.JSON().Parse(in); err == nil {
			t.Fatalf("%s: expected rejection", name)
		}
	}
	if _, err := z.JSON().Parse(map[string]any{"a": []any{1.5, "x", nil, true}}); err != nil {
		t.Fatal(err)
	}
}

func TestCoverFNonOptionalForeignAndNoneOutputs(t *testing.T) {
	none := z.NewTestSchema[z.Option[string]](func(ctx any, in any) (any, bool) { return z.None[string](), true })
	if _, err := z.NonOptional[string](none).Parse("x"); err == nil {
		t.Fatal("None must be rejected")
	}
	foreign := z.NewTestSchema[z.Option[string]](func(ctx any, in any) (any, bool) { return "plain", true })
	if got, err := z.NonOptional[string](foreign).Parse("x"); err != nil || got != "plain" {
		t.Fatalf("non-option output must pass through, got %v err %v", got, err)
	}
	failing := z.NewTestSchema[z.Option[string]](func(ctx any, in any) (any, bool) { return nil, false })
	if _, err := z.NonOptional[string](failing).Parse("x"); err == nil {
		t.Fatal("inner failure must propagate")
	}
}

func TestCoverFExactOptionalAndFinite(t *testing.T) {
	o := z.ExactOptional[string](z.String())
	if v, err := o.Parse("a"); err != nil || !v.IsSome() {
		t.Fatalf("%v %v", v, err)
	}
	if _, err := o.Parse(1); err == nil {
		t.Fatal("inner schema must still validate")
	}
	f := z.Number().Finite()
	if _, err := f.Parse(math.Inf(1)); err == nil {
		t.Fatal("Inf must be rejected")
	}
	if _, err := f.Parse(math.NaN()); err == nil {
		t.Fatal("NaN must be rejected")
	}
	if v, err := f.Parse(2.5); err != nil || v != 2.5 {
		t.Fatalf("%v %v", v, err)
	}
}

func TestCoverFInvertCodec(t *testing.T) {
	c := z.Codec[string, int](z.String(), z.Int(),
		func(s string) (int, error) { return len(s), nil },
		func(n int) (string, error) { return strings.Repeat("x", n), nil })
	inv := z.InvertCodec(c)
	if got, err := inv.Parse(3); err != nil || got != "xxx" {
		t.Fatalf("inverted decode: %q %v", got, err)
	}
	if got, err := inv.Encode("abcd"); err != nil || got != 4 {
		t.Fatalf("inverted encode: %v %v", got, err)
	}

	oneWay := z.Codec[string, int](z.String(), z.Int(), func(s string) (int, error) { return len(s), nil }, nil)
	invOne := z.InvertCodec(oneWay)
	if _, err := invOne.Parse(3); err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("expected unsupported error, got %v", err)
	}
	if got, err := invOne.Encode("hello"); err != nil || got != 5 {
		t.Fatalf("%v %v", got, err)
	}

	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "output schema") {
			t.Fatalf("got %v", r)
		}
	}()
	z.InvertCodec(z.RawJSON())
}

func TestCoverFTemplateLiteral(t *testing.T) {
	s := z.TemplateLiteral(
		"a.b-", z.String(), "-", z.Boolean(), "-", z.Int(), "-", z.Int64(), "-", z.Float64(), "-",
		z.Enum("x", "y"), "-", z.Literal("p", "q"), "-", z.Literal(1, 2),
	)
	for _, ok := range []string{"a.b-any-true-5-7-1.5-x-q-2", "a.b--false--1-0-2-y-p-1"} {
		if _, err := s.Parse(ok); err != nil {
			t.Fatalf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"aXb-any-true-5-7-1.5-x-q-2", "a.b-any-maybe-5-7-1.5-x-q-2", "a.b-any-true-5-7-1.5-z-q-2", "a.b-any-true-5-7-1.5-x-q-3"} {
		if _, err := s.Parse(bad); err == nil {
			t.Fatalf("%q: expected rejection", bad)
		}
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "unsupported TemplateLiteral part") {
			t.Fatalf("got %v", r)
		}
	}()
	z.TemplateLiteral(42)
}

// --- Hash ---

func TestCoverFHash(t *testing.T) {
	sum := sha256.Sum256([]byte("x"))
	if _, err := z.Hash(z.SHA256).Parse(hex.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if _, err := z.Hash(z.SHA256, z.HashBase64).Parse(base64.StdEncoding.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	url := z.Hash(z.SHA256, z.HashBase64URL)
	if _, err := url.Parse(base64.RawURLEncoding.EncodeToString(sum[:])); err != nil {
		t.Fatal(err)
	}
	if _, err := url.Parse(base64.RawURLEncoding.EncodeToString(sum[:5])); err == nil {
		t.Fatal("wrong length must be rejected")
	}
	if _, err := z.Hash(z.HashAlgorithm("bogus")).Parse(strings.Repeat("a", 64)); err == nil {
		t.Fatal("unknown algorithm must reject everything")
	}
	if _, err := z.Hash(z.SHA256, z.HashEncoding("rot13")).Parse(hex.EncodeToString(sum[:])); err == nil {
		t.Fatal("unknown encoding must reject everything")
	}
}

// --- GetMeta ---

type coverFMetaOnly struct{}

func (coverFMetaOnly) GetMeta() z.Meta { return z.Meta{Description: "exported"} }

func TestCoverFGetMetaSources(t *testing.T) {
	if m := z.GetMeta(nil); m.Description != "" {
		t.Fatalf("nil: %+v", m)
	}
	if m := z.GetMeta(coverFMetaOnly{}); m.Description != "exported" {
		t.Fatalf("exported-only GetMeta: %+v", m)
	}
	if m := z.GetMeta(42); m.Description != "" {
		t.Fatalf("non schema: %+v", m)
	}
	s := z.String().Meta(func(m *z.MetaBuilder) { m.Description("d") })
	if m := z.GetMeta(s); m.Description != "d" {
		t.Fatalf("schema: %+v", m)
	}
}

// --- Object / Ptr / RawJSON ---

func TestCoverFObjectFieldNilSchemaPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil || !strings.Contains(r.(string), "field schema cannot be nil") {
			t.Fatalf("got %v", r)
		}
	}()
	z.Object(func(b *z.ObjectBuilder) { b.Field("a", nil) })
}

func TestCoverFPtrExports(t *testing.T) {
	out, err := z.ToJSONSchema(z.String().Ptr())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"type":["string","null"]`) {
		t.Fatalf("ptr export: %s", out)
	}
}

func TestCoverFRawJSONCodec(t *testing.T) {
	s := z.RawJSON()
	if got, err := s.Parse([]byte(`{"a":1}`)); err != nil || string(got) != `{"a":1}` {
		t.Fatalf("%s %v", got, err)
	}
	if _, err := s.Parse([]byte(`{bad`)); err == nil {
		t.Fatal("invalid []byte JSON must be rejected")
	}
	// float32 NaN passes JSON validation but cannot be marshaled.
	if _, err := s.Parse(float32(math.NaN())); err == nil || !strings.Contains(err.Error(), "invalid JSON value") {
		t.Fatalf("expected marshal failure, got %v", err)
	}
	enc, err := s.Encode(stdjson.RawMessage(`{"k":[1,"a"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := enc.(map[string]any); !ok || m["k"] == nil {
		t.Fatalf("encode: %#v", enc)
	}
	if _, err = s.Encode(stdjson.RawMessage(`{bad`)); err == nil {
		t.Fatal("invalid raw message must fail to encode")
	}
}

// --- Struct ---

// coverFNoParse hides the Parse method of the schema it wraps, leaving only GetMeta and the node.
type coverFNoParse struct{ z.AnySchema }

type CoverFPlain struct {
	X int `json:"x"`
}

type coverFHolder struct {
	CoverFPlain
	Name string `json:"name"`
}

type CoverFBaseA struct {
	ID string `json:"id"`
}

type coverFEntityA struct {
	CoverFBaseA
	Name string `json:"name"`
}

type coverFOpaque struct {
	Raw string `json:"raw"`
}

type coverFOpaqueHolder struct {
	coverFOpaque
	Name string `json:"name"`
}

func coverFBaseSchema() *z.StructSchema[CoverFBaseA] {
	return z.Struct(func(s *z.StructBuilder, b *CoverFBaseA) {
		s.Field(&b.ID, z.String().Min(3).Meta(func(m *z.MetaBuilder) { m.Examples("abc") }))
	})
}

func coverFEntitySchema() *z.StructSchema[coverFEntityA] {
	base := coverFBaseSchema()
	return z.Struct(func(s *z.StructBuilder, e *coverFEntityA) {
		s.Field(&e.Name, z.String())
		s.Embed(base)
	})
}

func TestCoverFStructFieldWithoutParseMethod(t *testing.T) {
	s := z.Struct(func(b *z.StructBuilder, p *CoverFPlain) {
		b.Field(&p.X, coverFNoParse{z.Int()})
	})
	if got, err := s.Parse(map[string]any{"x": 3}); err != nil || got.X != 3 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestCoverFStructInlineFieldWithoutFieldNames(t *testing.T) {
	inner := z.NewTestSchema[CoverFPlain](func(ctx any, in any) (any, bool) { return CoverFPlain{X: 9}, true })
	s := z.Struct(func(b *z.StructBuilder, h *coverFHolder) {
		b.Field(&h.CoverFPlain, inner)
		b.Field(&h.Name, z.String())
	})
	if names := s.FieldNames(); len(names) != 1 || names[0] != "name" {
		t.Fatalf("names: %v", names)
	}
	got, err := s.Parse(map[string]any{"name": "n"})
	if err != nil || got.X != 9 || got.Name != "n" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err = s.Strict().Parse(map[string]any{"name": "n", "x": 1}); err == nil {
		t.Fatal("strict must reject keys not contributed by the embedded schema")
	}
}

func TestCoverFStructInlineFieldSchemaLookup(t *testing.T) {
	s := coverFEntitySchema()
	if s.FieldSchema("id") == nil || s.FieldSchema("name") == nil {
		t.Fatal("embedded and own fields must be found")
	}
	if s.FieldSchema("missing") != nil {
		t.Fatal("unknown field must yield nil")
	}
}

func TestCoverFStructInlineCancelAndAbort(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	canceling := z.Struct(func(b *z.StructBuilder, e *coverFEntityA) {
		b.Field(&e.Name, z.Refine(z.String(), func(v string) bool { cancel(); return true }))
		b.Embed(coverFBaseSchema())
	})
	if _, err := canceling.Parse(map[string]any{"name": "n", "id": "abc"}, ctx); err == nil {
		t.Fatal("expected cancellation to stop the embedded parse")
	}

	s := coverFEntitySchema()
	if _, err := s.Parse(map[string]any{"name": "n", "id": "a"}); err == nil {
		t.Fatal("embedded constraint must apply")
	}
	_, err := s.Parse(map[string]any{"name": "n", "id": "a"}, z.WithAbortEarly(context.Background()))
	var ze *z.ZodError
	if !errors.As(err, &ze) || len(ze.Issues()) != 1 {
		t.Fatalf("expected a single issue under abort-early, got %v", err)
	}
}

func TestCoverFStructEmbedPanics(t *testing.T) {
	cases := map[string]struct {
		want  string
		build func()
	}{
		"nil schema": {"schema cannot be nil", func() {
			z.Struct(func(b *z.StructBuilder, e *coverFEntityA) { b.Embed[CoverFBaseA](nil) })
		}},
		"unexported embedded": {"must be exported", func() {
			opaque := z.Struct(func(b *z.StructBuilder, o *coverFOpaque) { b.Field(&o.Raw, z.String()) })
			z.Struct(func(b *z.StructBuilder, h *coverFOpaqueHolder) { b.Embed(opaque) })
		}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				r := recover()
				if s, _ := r.(string); !strings.Contains(s, tc.want) {
					t.Fatalf("got %v", r)
				}
			}()
			tc.build()
		})
	}
}

func TestCoverFStructExamplesFromMixedSources(t *testing.T) {
	s := z.Struct(func(b *z.StructBuilder, e *coverFEntityA) {
		b.Field(&e.Name, z.String())
		b.Embed(coverFBaseSchema())
	}).Meta(func(m *z.MetaBuilder) {
		m.Examples[any](
			map[string]any{"name": "Bia"},
			struct {
				Name string `json:"name"`
			}{Name: "Cy"},
			make(chan int), // not marshalable: skipped
			"text",         // not an object: skipped
			nil,            // null: skipped
		)
	})
	out, err := z.ToJSONSchema(s)
	if err != nil {
		t.Fatal(err)
	}
	want := `"examples":[{"id":"abc","name":"Bia"},{"id":"abc","name":"Cy"}]`
	if !strings.Contains(string(out), want) {
		t.Fatalf("want %s in %s", want, out)
	}
}
