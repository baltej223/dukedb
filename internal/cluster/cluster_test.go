package cluster

import (
	"strconv"
	"sync"
	"testing"
)

func TestPeerLifecycle(t *testing.T) {
	a := NewPeer("A", "old")
	b := NewPeer("B", "b:1")
	c := NewClusterManager([]Peer{a, b})
	c.AddPeer(NewPeer("A", "new"))
	if got, ok := c.GetPeer("A"); !ok || got != (Peer{NodeID: "A", Addr: "new"}) || c.Count() != 2 {
		t.Fatalf("unexpected update: %s", c.Dump())
	}
	c.RemovePeer("B")
	c.RemovePeer("B")
	if c.HasPeer("B") || c.Dump() != "Cluster Membership:\n  A -> new\n" {
		t.Fatal(c.Dump())
	}
	snapshot := c.GetPeers()
	snapshot[0].Addr = "modified"
	if got, _ := c.GetPeer("A"); got.Addr != "new" {
		t.Fatal("snapshot modified membership")
	}
	c.ReplacePeers(map[string]Peer{"B": b})
	if _, ok := c.GetPeer("A"); ok || !c.HasPeer("B") || c.Count() != 1 {
		t.Fatal(c.Dump())
	}
}

func TestConcurrentMembership(t *testing.T) {
	c := NewClusterManager(nil)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			id := strconv.Itoa(i)
			c.AddPeer(NewPeer(id, "addr"))
			if !c.HasPeer(id) || len(c.GetPeers()) == 0 {
				t.Errorf("missing peer %s", id)
			}
			c.RemovePeer(id)
		})
	}
	wg.Wait()
	if c.Count() != 0 {
		t.Fatal(c.Dump())
	}
}
