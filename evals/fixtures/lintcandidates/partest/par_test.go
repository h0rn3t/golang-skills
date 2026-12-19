package partest

import "testing"

func TestTopOnly(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			if name == "" {
				t.Fatal("empty")
			}
		})
	}
}

func TestBoth(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name == "" {
				t.Fatal("empty")
			}
		})
	}
}

func TestSerial(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(t *testing.T) {
			if name == "" {
				t.Fatal("empty")
			}
		})
	}
}
