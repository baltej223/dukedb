package transport

import (
	"bytes"
	"reflect"
	"testing"
)

func TestWireFormat(t *testing.T) {
	msg := Message{Type: GET, RequestID: "id", Headers: map[string]string{"NODE_ID": "A", "REQUEST_ID": "ignored", "KEY": "two words", "MEMBERSHIP_VERSION": "7"}}
	const wire = "GET\nREQUEST_ID id\nKEY two words\nMEMBERSHIP_VERSION 7\nNODE_ID A\n"
	if got := Serialize(msg); got != wire {
		t.Fatalf("wire = %q, want %q", got, wire)
	}
	got, err := Parse(wire)
	if err != nil || got.Key != "two words" || got.RequestID != "id" || got.NodeID != "A" || got.MembershipVersion != 7 || got.Type != GET {
		t.Fatalf("parsed %#v, %v", got, err)
	}
}

func TestMessageRoundTrip(t *testing.T) {
	peers := []Peer{{NodeID: "A", Addr: "a:1"}, {NodeID: "B", Addr: "b:2"}}
	v := []byte{0, 255, 10}
	request := func(m Message, err error) Message {
		t.Helper()
		if err != nil || len(m.RequestID) != 20 {
			t.Fatalf("request ID %q, error %v", m.RequestID, err)
		}
		return m
	}
	syncReply, err := CreateSYNCMebershipResponseMessage(peers, 7, "id")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		msg  Message
		want ParsedMessage
	}{
		{request(CreatePingMessage("A")), ParsedMessage{Type: PING, NodeID: "A"}},
		{request(CreateJoinMessage("A", "a:1")), ParsedMessage{Type: JOIN, NodeID: "A", Addr: "a:1"}},
		{request(CreatePutMessage("k", v, "A", 7)), ParsedMessage{Type: PUT, Key: "k", Value: v, NodeID: "A", MembershipVersion: 7}},
		{request(CreateGetMessage("k", "A", 7)), ParsedMessage{Type: GET, Key: "k", NodeID: "A", MembershipVersion: 7}},
		{request(CreateSYNCMembershipMessage("A")), ParsedMessage{Type: SYNC_MEMBERSHIP, NodeID: "A"}},
		{request(CreateMembershipMessage(peers, peers[1:], 7)), ParsedMessage{Type: GOSSIPMEMBERSHIP, Peers: peers, SuspectedDeadPeers: []SuspectedPeer{{Peer: peers[1]}}, MembershipVersion: 7}},
		{CreatePongMessage("id", "B"), ParsedMessage{Type: PONG, NodeID: "B", RequestID: "id"}},
		{CreatePutACKMessage("id"), ParsedMessage{Type: PUT_ACK, Success: true, RequestID: "id"}},
		{CreateGetResponseMessage("id", true, v), ParsedMessage{Type: GET_RESPONSE, Found: true, Value: v, RequestID: "id"}},
		{CreateJoinACKMessage("id", peers, 7), ParsedMessage{Type: JOIN_ACK, Peers: peers, MembershipVersion: 7, RequestID: "id"}},
		{CreateJoinREJECTMessage("id", "duplicate ID"), ParsedMessage{Type: JOIN_REJECT, Reason: "duplicate ID", RequestID: "id"}},
		{syncReply, ParsedMessage{Type: SYNC_MEMBERSHIP_RESPONSE, Peers: peers, MembershipVersion: 7, RequestID: "id"}},
	} {
		t.Run(tc.want.Type.String(), func(t *testing.T) {
			if tc.want.RequestID == "" {
				tc.want.RequestID = tc.msg.RequestID
			}
			got, err := Parse(Serialize(tc.msg))
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, %v; want %#v", got, err, tc.want)
			}
		})
	}
}

func TestNegativeReplyRouting(t *testing.T) {
	owner := Peer{NodeID: "B", Addr: "b:2"}
	for _, tc := range []struct {
		msg    Message
		kind   MessageType
		target Peer
	}{
		{CreateGetREJMessage("id", 7), GET_REJ, Peer{}},
		{CreatePutREJMessage("id", 7), PUT_REJ, Peer{}},
		{CreateGetRedirectMessage("id", owner, 7), GET_REDIRECT, owner},
		{CreatePutRedirectMessage("id", owner, 7), PUT_REDIRECT, owner},
	} {
		got, err := Parse(Serialize(tc.msg))
		if err != nil || got.Type != tc.kind || got.RequestID != "id" || got.MembershipVersion != 7 || got.SuggestedOwner != tc.target.NodeID || got.SuggestedAddr != tc.target.Addr {
			t.Errorf("%v: %#v %v", tc.kind, got, err)
		}
	}
}

func TestInvalidMessages(t *testing.T) {
	for _, raw := range []string{"", "UNKNOWN", "PING\nbroken", "GET\nMEMBERSHIP_VERSION bad", "PUT", "PUT\nMEMBERSHIP_VERSION 2\nVALUE_BASE64 !", "GET_RESPONSE\nVALUE_BASE64 !", "GOSSIP_MEMBERSHIP\nMEMBERSHIP_VERSION 2\nPEER_COUNT 0\nSUSPECTED_PEER_COUNT bad"} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
}

func FuzzValueCodec(f *testing.F) {
	f.Add([]byte{})
	f.Add([]byte{0, 255, 10})
	f.Fuzz(func(t *testing.T, v []byte) {
		got, err := DecodeValue(EncodeValue(v))
		if err != nil || !bytes.Equal(got, v) {
			t.Fatalf("value round trip failed: %v", err)
		}
	})
}
