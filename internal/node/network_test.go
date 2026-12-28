package node

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/baltej223/dukedb/internal/cluster"
	"github.com/baltej223/dukedb/internal/transport"
)

// Hold replies until the test explicitly delivers them to Dispatch.
func capturePeer(t *testing.T) (cluster.Peer, func() transport.ParsedMessage) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	return cluster.NewPeer("B", listener.Addr().String()), func() transport.ParsedMessage {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		if err := listener.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		conn, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
		var msg transport.ParsedMessage
		transport.HandleConnection(conn, func(m transport.ParsedMessage) { msg = m })
		if msg.RequestID == "" {
			t.Fatal("missing message or request ID")
		}
		return msg
	}
}

func TestConcurrentRequestsReverseReplies(t *testing.T) {
	peer, receive := capturePeer(t)
	n := Initialise("A", "a", []cluster.Peer{peer}, 0, 1, nil)
	type result struct {
		key   string
		reply transport.ParsedMessage
		err   error
	}
	results := make(chan result, 2)
	for _, key := range []string{"one", "two"} {
		msg, err := transport.CreateGetMessage(key, n.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		go func() {
			reply, err := n.SendRequestAndWait(peer, msg, 5*time.Second)
			results <- result{key, reply, err}
		}()
	}
	first, second := receive(), receive()
	if first.RequestID == second.RequestID || first.Key == second.Key {
		t.Fatal("requests were not distinct")
	}
	for _, req := range []transport.ParsedMessage{second, first} {
		Dispatch(transport.ParsedMessage{Type: transport.GET_RESPONSE, RequestID: req.RequestID, Found: true, Value: []byte(req.Key)}, n)
		got := <-results
		if got.err != nil || got.key != req.Key || got.reply.RequestID != req.RequestID || string(got.reply.Value) != got.key {
			t.Fatalf("request %q: %+v", req.Key, got)
		}
		if _, ok := n.GetPendingRequest(req.RequestID); ok {
			t.Fatal("completed request still pending")
		}
	}
}

func TestTimeoutProbesPeerOnce(t *testing.T) {
	peer, receive := capturePeer(t)
	n := Initialise("A", "a", []cluster.Peer{peer}, 0, 1, nil)
	// A zero timeout is deterministic because the listener never replies.
	for i := range 3 {
		msg, err := transport.CreateGetMessage("k", n.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		send := n.SendRequestAndWait
		if i == 0 {
			send = n.SendRequestAndWaitWithoutDeadCheckPeer
		}
		if _, err := send(peer, msg, 0); !errors.Is(err, ErrRequestTimedOut) {
			t.Fatalf("timeout: %v", err)
		}
		if got := receive(); got.Type != transport.GET || got.RequestID != msg.RequestID {
			t.Fatalf("unexpected request %#v", got)
		}
		if _, ok := n.GetPendingRequest(msg.RequestID); ok || n.IsSuspectedDead("B") != (i > 0) {
			t.Fatalf("incorrect pending or suspicion state at step %d", i)
		}
		if i == 1 {
			ping := receive()
			if ping.Type != transport.PING || ping.NodeID != "A" {
				t.Fatalf("unexpected probe %#v", ping)
			}
		}
	}
	// This response must be next in the queue, with no duplicate probe ahead of it.
	handlePing(transport.ParsedMessage{NodeID: "B", RequestID: "probe"}, n)
	if got := receive(); got.Type != transport.PONG || got.RequestID != "probe" || got.NodeID != "A" {
		t.Fatalf("unexpected reply %#v", got)
	}
}

func TestMembershipSyncOverTCP(t *testing.T) {
	peer, receive := capturePeer(t)
	a := Initialise("A", "a", []cluster.Peer{peer, cluster.NewPeer("C", "c")}, 0, 1, nil)
	UpdateMembershipVersion(a, 7)
	b := Initialise("B", peer.Addr, []cluster.Peer{cluster.NewPeer("A", "a")}, 0, 1, nil)
	b.AddPendingRequest("sync", &PendingRequest{ResultChan: make(chan transport.ParsedMessage, 1)})
	handleSYNCMembership(transport.ParsedMessage{NodeID: "B", RequestID: "sync"}, a)
	Dispatch(receive(), b)
	reply, err := b.WaitForPendingRequest("sync", 3*time.Second)
	if err != nil || reply.Type != transport.SYNC_MEMBERSHIP_RESPONSE || GetMembershipVersion(b) != 7 || !b.Cluster.HasPeer("C") || b.Cluster.HasPeer("B") {
		t.Fatalf("sync: %#v, %v, %s", reply, err, b.Cluster.Dump())
	}
}

func TestRedirectRetry(t *testing.T) {
	for _, kind := range []transport.MessageType{transport.GET_REDIRECT, transport.PUT_REDIRECT} {
		t.Run(kind.String(), func(t *testing.T) {
			target, receive := capturePeer(t)
			n := Initialise("A", "a", nil, 0, 1, nil)
			var original transport.Message
			var err error
			if kind == transport.GET_REDIRECT {
				original, err = transport.CreateGetMessage("key", "A", 0)
			} else {
				original, err = transport.CreatePutMessage("key", []byte("value"), "A", 0)
			}
			if err != nil {
				t.Fatal(err)
			}
			pending := &PendingRequest{Message: original, ResultChan: make(chan transport.ParsedMessage, 1)}
			n.AddPendingRequest(original.RequestID, pending)
			Dispatch(transport.ParsedMessage{Type: kind, RequestID: original.RequestID, SuggestedOwner: target.NodeID, SuggestedAddr: target.Addr}, n)
			retry := receive()
			if retry.Type != original.Type || retry.Key != "key" || retry.NodeID != "A" {
				t.Fatalf("bad retry: %#v", retry)
			}
			if peer, ok := n.Cluster.GetPeer("B"); !ok || peer != target {
				t.Fatalf("redirect did not add %v", target)
			}
			if kind == transport.GET_REDIRECT {
				Dispatch(transport.ParsedMessage{Type: transport.GET_RESPONSE, RequestID: retry.RequestID, Found: true, Value: []byte("value")}, n)
			} else {
				if string(retry.Value) != "value" {
					t.Fatalf("retry lost value: %q", retry.Value)
				}
				Dispatch(transport.ParsedMessage{Type: transport.PUT_ACK, RequestID: retry.RequestID, Success: true}, n)
			}
			select {
			case reply := <-pending.ResultChan:
				if kind == transport.GET_REDIRECT && (!reply.Found || string(reply.Value) != "value") || kind == transport.PUT_REDIRECT && !reply.Success {
					t.Fatalf("unexpected response %#v", reply)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("redirect did not complete")
			}
		})
	}
}
