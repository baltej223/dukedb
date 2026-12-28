package transport

import "testing"

func TestEmptyWireValues(t *testing.T) {
	put, err := CreatePutMessage("k", nil, "A", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []Message{put, CreateGetResponseMessage("id", false, nil), CreateGetResponseMessage("id", true, nil)} {
		if got, err := Parse(Serialize(m)); err != nil || len(got.Value) != 0 || got.Found != (m.Headers["FOUND"] == "true") {
			t.Errorf("%v headers %v: got %#v, err=%v", m.Type, m.Headers, got, err)
		}
	}
}

func TestNegativeRepliesAreUnsuccessful(t *testing.T) {
	p := Peer{NodeID: "B", Addr: "b:2"}
	for _, m := range []Message{CreateGetREJMessage("id", 1), CreatePutREJMessage("id", 1), CreateGetRedirectMessage("id", p, 1), CreatePutRedirectMessage("id", p, 1)} {
		got, err := Parse(Serialize(m))
		if err != nil || got.Success {
			t.Errorf("%v success=%t, err=%v", m.Type, got.Success, err)
		}
	}
}
