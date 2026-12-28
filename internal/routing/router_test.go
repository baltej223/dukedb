package routing

import (
	"slices"
	"testing"

	"github.com/baltej223/dukedb/internal/cluster"
)

func TestRouting(t *testing.T) {
	a, b, c := cluster.NewPeer("A", "a"), cluster.NewPeer("B", "b"), cluster.NewPeer("C", "c")
	nodes := []cluster.Peer{a, b, c}
	for _, tc := range []struct {
		name, key    string
		size, factor int
		owner        cluster.Peer
		replicas     []cluster.Peer
	}{
		{"single", "a", 1, 3, a, nil},
		{"disabled", "a", 3, 0, b, nil},
		{"owner only", "a", 3, 1, b, nil},
		{"next", "a", 3, 2, b, []cluster.Peer{c}},
		{"wrap", "c", 3, 3, c, []cluster.Peer{a, b}},
		{"capped", "a", 3, 5, b, []cluster.Peer{c, a}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ring := nodes[:tc.size]
			if got := FindOwner(tc.key, ring); got != tc.owner {
				t.Errorf("owner = %v, want %v", got, tc.owner)
			}
			if got := FindReplicas(tc.key, ring, tc.factor); !slices.Equal(got, tc.replicas) {
				t.Errorf("replicas = %v, want %v", got, tc.replicas)
			}
		})
	}
	if len(FindReplicas("a", nil, 3)) != 0 {
		t.Fatal("empty ring has replicas")
	}
}
