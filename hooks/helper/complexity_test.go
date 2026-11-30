package main

import (
	"maps"
	"slices"
	"testing"
)

func TestCyclomatic(t *testing.T) {
	t.Parallel()
	src := `package p

func flat() {}

func branches(a, b bool, xs []int) {
	if a && b || !a {
	}
	for i := 0; i < 1; i++ {
	}
	for range xs {
	}
}

func cases(n int, c chan int) {
	switch n {
	case 1, 2:
	case 3:
	default:
	}
	select {
	case <-c:
	default:
	}
}

func closure() func() {
	return func() {
		if true {
		}
	}
}

func errs(f func() error) (int, error) {
	if err := f(); err != nil {
		return 0, err
	}
	err := f()
	if err != nil {
		err = nil
	}
	if err != nil {
		return 1, err
	} else if f == nil {
		return 2, nil
	}
	return 3, nil
}

type T[K any] struct{}

func (*T[K]) Ptr() {}

func (T[K]) Val() {}

func asm()
`
	got, err := cyclomatic([]byte(src))
	if err != nil {
		t.Fatalf("cyclomatic: %v", err)
	}
	want := map[string]int{
		"flat":      1,
		"branches":  6, // 1 + if + && + || + for + range
		"cases":     4, // 1 + two non-default cases + one comm clause
		"closure":   2, // a function literal counts toward its enclosing function
		"errs":      4, // only the return-only error check is free
		"*T[K].Ptr": 1,
		"T[K].Val":  1,
	}
	if !maps.Equal(got, want) {
		t.Errorf("cyclomatic(src) = %v, want %v", got, want)
	}
	if got, err := cyclomatic([]byte("package p\nfunc {")); err == nil {
		t.Errorf("cyclomatic(broken source) = %v, nil; want an error", got)
	}
}

func TestComplexityGrowth(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		before, after map[string]int
		want          []string
	}{
		{name: "under the limit", before: map[string]int{"f": 3}, after: map[string]int{"f": 10}},
		{name: "crossed the limit", before: map[string]int{"f": 8}, after: map[string]int{"f": 12},
			want: []string{"f: cyclomatic 8 -> 12"}},
		{name: "grew while past it", before: map[string]int{"f": 13}, after: map[string]int{"f": 15},
			want: []string{"f: cyclomatic 13 -> 15"}},
		{name: "past it and unchanged", before: map[string]int{"f": 15}, after: map[string]int{"f": 15}},
		{name: "past it and shrunk", before: map[string]int{"f": 15}, after: map[string]int{"f": 12}},
		{name: "new function", before: nil, after: map[string]int{"f": 11},
			want: []string{"f: new, cyclomatic 11"}},
		{name: "largest first", before: map[string]int{"a": 2}, after: map[string]int{"a": 11, "b": 30, "c": 11},
			want: []string{"b: new, cyclomatic 30", "a: cyclomatic 2 -> 11", "c: new, cyclomatic 11"}},
	}
	for _, tt := range tests {
		if got := complexityGrowth(tt.before, tt.after, 10); !slices.Equal(got, tt.want) {
			t.Errorf("%s: complexityGrowth(%v, %v, 10) = %q, want %q", tt.name, tt.before, tt.after, got, tt.want)
		}
	}
}
