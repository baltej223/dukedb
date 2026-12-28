package transport

import (
	"net"
	"testing"
	"time"
)

func TestHandleConnection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		chunks []string
		calls  int
	}{
		{"fragmented", []string{"1", "5\nPI", "NG\nNODE_ID A\n"}, 1},
		{"truncated", []string{"8\nPING"}, 0},
		{"invalid length", []string{"abc\n"}, 0},
		{"invalid payload", []string{"3\nBAD"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, writer := net.Pipe()
			defer reader.Close()
			if err := reader.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				defer writer.Close()
				for _, chunk := range tc.chunks {
					if _, err := writer.Write([]byte(chunk)); err != nil {
						done <- err
						return
					}
				}
				done <- nil
			}()
			calls := 0
			HandleConnection(reader, func(m ParsedMessage) {
				calls++
				if m.Type != PING || m.NodeID != "A" {
					t.Errorf("unexpected dispatch %#v", m)
				}
			})
			reader.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if calls != tc.calls {
				t.Fatalf("dispatch count %d, want %d", calls, tc.calls)
			}
		})
	}
}
