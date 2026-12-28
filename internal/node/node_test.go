package node

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/baltej223/dukedb/internal/cluster"
	"github.com/baltej223/dukedb/internal/storing"
	"github.com/baltej223/dukedb/internal/transport"
)

func TestMembershipMerge(t *testing.T) {
	a, b, c := cluster.NewPeer("A", "a"), cluster.NewPeer("B", "b"), cluster.NewPeer("C", "c")
	n := Initialise("B", "b", nil, 0, 2, nil)
	msg := transport.ParsedMessage{MembershipVersion: 4, Peers: []cluster.Peer{c, b, a}, SuspectedDeadPeers: []transport.SuspectedPeer{{Peer: a}, {Peer: b}}}
	handleMembership(msg, n)
	handleMembership(msg, n)
	if got := n.AllNodesSort(); !slices.Equal(got, []cluster.Peer{a, b, c}) || GetMembershipVersion(n) != 4 {
		t.Fatalf("ring %v, version %d", got, GetMembershipVersion(n))
	}
	if got := n.GetSuspectedPeers(); !slices.Equal(got, []cluster.Peer{a}) {
		t.Fatalf("suspected %v", got)
	}
	n.RemoveSuspectedDeadPeer("A")
	if n.IsSuspectedDead("A") {
		t.Fatal("A still suspected")
	}
	msg.Peers = []cluster.Peer{cluster.NewPeer("D", "d")}
	msg.MembershipVersion = 3
	handleMembership(msg, n)
	if n.Cluster.HasPeer("D") || n.IsSuspectedDead("A") || GetMembershipVersion(n) != 4 {
		t.Fatal("stale gossip changed membership")
	}
	msg.MembershipVersion = 4
	handleMembership(msg, n)
	if !n.Cluster.HasPeer("D") || GetMembershipVersion(n) != 5 {
		t.Fatal("equal-version merge did not advance version")
	}
}

func TestPendingResponses(t *testing.T) {
	n := Initialise("A", "a", nil, 0, 1, nil)
	for _, id := range []string{"put", "timeout"} {
		n.AddPendingRequest(id, &PendingRequest{ResultChan: make(chan transport.ParsedMessage, 1)})
	}
	n.AddPendingRequest("get", &PendingRequest{ResultChan: make(chan transport.ParsedMessage)})
	done := make(chan struct{})
	go func() {
		defer close(done)
		handleGetResponse(transport.ParsedMessage{Type: transport.GET_RESPONSE, RequestID: "get", Found: true, Value: []byte("v")}, n)
	}()
	handlePutACK(transport.ParsedMessage{RequestID: "put", Success: true}, n)
	if got, err := n.WaitForPendingRequest("put", time.Second); err != nil || got.RequestID != "put" || !got.Success {
		t.Fatalf("PUT: %+v %v", got, err)
	}
	if got, err := n.WaitForPendingRequest("get", time.Second); err != nil || got.RequestID != "get" || !got.Found || string(got.Value) != "v" {
		t.Fatalf("GET: %+v %v", got, err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("GET handler blocked")
	}
	if _, ok := n.GetPendingRequest("get"); ok {
		t.Fatal("GET request still pending")
	}
	if _, err := n.WaitForPendingRequest("timeout", 0); !errors.Is(err, ErrRequestTimedOut) {
		t.Fatalf("timeout: %v", err)
	}
	n.RemovePendingRequest("put")
	handlePutACK(transport.ParsedMessage{RequestID: "put"}, n)
	if _, err := n.WaitForPendingRequest("put", 0); err == nil {
		t.Fatal("removed request still pending")
	}
}

func TestSendFailureCleansPendingRequest(t *testing.T) {
	n := Initialise("A", "a", nil, 0, 1, nil)
	peer := cluster.NewPeer("B", "missing-port")
	msg := transport.Message{Type: transport.PING, RequestID: "req"}
	for _, send := range []func(cluster.Peer, transport.Message, time.Duration) (transport.ParsedMessage, error){n.SendRequestAndWait, n.SendRequestAndWaitWithoutDeadCheckPeer} {
		if _, err := send(peer, msg, time.Second); err == nil {
			t.Fatal("expected invalid address error")
		}
		if _, ok := n.GetPendingRequest("req"); ok {
			t.Fatal("pending request leaked")
		}
	}
}

func TestReplicaWrite(t *testing.T) {
	storing.InitialiseKV()
	n := Initialise("A", "a", []cluster.Peer{cluster.NewPeer("B", "b"), cluster.NewPeer("C", "c")}, 0, 2, nil)
	// C owns c, with A as replica. B owns a, with C as replica.
	for _, key := range []string{"c", "a"} {
		handlePut(transport.ParsedMessage{Key: key, Value: []byte("value")}, n)
	}
	if v, ok := storing.Get("c"); !ok || string(v) != "value" || storing.Exists("a") {
		t.Fatal("incorrect replica placement")
	}
}

func TestJoinAcknowledgement(t *testing.T) {
	n := Initialise("A", "a", nil, 0, 1, nil)
	msg := transport.ParsedMessage{Type: transport.JOIN_ACK, RequestID: "join", MembershipVersion: 3, Peers: []cluster.Peer{cluster.NewPeer("A", "a"), cluster.NewPeer("B", "b")}}
	handleJoinACK(msg, n)
	if n.Cluster.Count() != 0 || GetMembershipVersion(n) != 0 {
		t.Fatal("unsolicited ACK changed membership")
	}
	n.AddPendingRequest("join", &PendingRequest{ResultChan: make(chan transport.ParsedMessage, 1)})
	handleJoinACK(msg, n)
	if got, err := n.WaitForPendingRequest("join", time.Second); err != nil || got.RequestID != "join" || got.Type != transport.JOIN_ACK {
		t.Fatalf("join response %#v, %v", got, err)
	}
	if n.Cluster.Count() != 1 || !n.Cluster.HasPeer("B") || GetMembershipVersion(n) != 3 {
		t.Fatal("expected only B as neighbour at version 3")
	}
}
