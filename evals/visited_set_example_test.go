package evals_test

import (
	"go/format"
	"testing"
)

func TestVisitedSetExample(t *testing.T) {
	code := exampleBlock(t, "skills/go-data-structures/SKILL.md", "### Visited Sets in Recursion")
	// The fragment sits one level deeper here, so format the whole file.
	src, err := format.Source([]byte(`package example

import (
	"reflect"
	"testing"
)

type tree map[string]tree

func expand(refs map[string][]string, ref string, seen map[string]struct{}) tree {
	` + code + `
	out := tree{}
	for _, child := range refs[ref] {
		out[child] = expand(refs, child, seen)
	}
	return out
}

func TestExpand(t *testing.T) {
	refs := map[string][]string{
		"root": {"home", "work"},
		"home": {"address"}, "work": {"address"}, // siblings share one ref
		"address": {"city"},
		"loop":    {"loop"},
	}
	address := tree{"address": {"city": {}}}
	if got, want := expand(refs, "root", map[string]struct{}{}), (tree{"home": address, "work": address}); !reflect.DeepEqual(got, want) {
		t.Errorf("expand(root) = %v, want %v", got, want)
	}
	if got, want := expand(refs, "loop", map[string]struct{}{}), (tree{"loop": nil}); !reflect.DeepEqual(got, want) {
		t.Errorf("expand(loop) = %v, want %v", got, want)
	}
}
`))
	if err != nil {
		t.Fatal(err)
	}
	runExampleTest(t, string(src))
}
