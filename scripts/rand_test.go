package scripts

import (
	"slices"
	"strings"
	"testing"
)

func TestRandomStrings(t *testing.T) {
	for _, n := range []int{0, 20} {
		for _, tc := range []struct {
			generate func(int) (string, error)
			alphabet string
		}{{RandomString, chars}, {RandomAplhanumericString, chars + nums}} {
			s, err := tc.generate(n)
			if err != nil || len(s) != n {
				t.Fatalf("generated %q for length %d, err %v", s, n, err)
			}
			for _, r := range s {
				if !strings.ContainsRune(tc.alphabet, r) {
					t.Fatalf("unexpected character %q", r)
				}
			}
		}
	}
}

func TestChooseRandomElements(t *testing.T) {
	input := []int{1, 2, 3}
	for _, n := range []int{-1, 0, 2, 3, 4} {
		got, err := ChooseRandomElements(input, n)
		if n < 0 || n > len(input) {
			if err == nil {
				t.Errorf("accepted size %d", n)
			}
			continue
		}
		if err != nil || len(got) != n {
			t.Fatalf("size %d: %v %v", n, got, err)
		}
		for i, v := range got {
			if !slices.Contains(input, v) || slices.Contains(got[:i], v) {
				t.Fatalf("invalid sample %v", got)
			}
		}
		if n > 0 {
			got[0] = 99
		}
		if !slices.Equal(input, []int{1, 2, 3}) {
			t.Fatal("input modified")
		}
	}
}

func TestRandomNumber(t *testing.T) {
	for _, max := range []int{1, 2, 100} {
		if got, err := RandomNumber(max); err != nil || got < 0 || got >= max {
			t.Errorf("RandomNumber(%d) = %d, %v", max, got, err)
		}
	}
}
