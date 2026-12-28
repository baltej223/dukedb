package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/baltej223/dukedb/internal/cluster"
	"github.com/baltej223/dukedb/internal/node"
	"github.com/baltej223/dukedb/internal/storing"
	"github.com/baltej223/dukedb/internal/transport"
)

type addresses struct{ TCP, HTTP string }
type snapshot struct {
	Members []cluster.Peer
	Version int
	Found   bool
	Value   string
}

// Run each node in its own test process because the store is package-global.
// The parent closes stdin to stop the node, including its background loops.
func TestClusterNodeProcess(t *testing.T) {
	id := os.Getenv("DUKE_TEST_NODE_ID")
	if id == "" {
		t.Skip("started by TestThreeNodeCluster")
	}
	storing.InitialiseKV()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var peers []cluster.Peer
	if id != "A" {
		peers = []cluster.Peer{cluster.NewPeer("A", os.Getenv("DUKE_TEST_SEED"))}
	}
	n := node.Initialise(id, listener.Addr().String(), peers, 10*time.Millisecond, 2, nil)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			transport.HandleConnection(conn, func(m transport.ParsedMessage) { node.Dispatch(m, n) })
			conn.Close()
		}
	}()
	if id != "A" {
		join, err := transport.CreateJoinMessage(id, n.Hostname)
		if err != nil {
			t.Fatal(err)
		}
		reply, err := n.SendRequestAndWait(peers[0], join, 3*time.Second)
		if err != nil || reply.Type != transport.JOIN_ACK {
			t.Fatalf("join: %#v %v", reply, err)
		}
	}

	api := NewServer("", n)
	mux := http.NewServeMux()
	mux.HandleFunc("/put", api.handlePut)
	mux.HandleFunc("/get", api.handleGet)
	// These endpoints exist only on the loopback test server.
	mux.HandleFunc("/state", func(w http.ResponseWriter, r *http.Request) {
		v, found := storing.Get(r.URL.Query().Get("key"))
		json.NewEncoder(w).Encode(snapshot{n.AllNodesSort(), node.GetMembershipVersion(n), found, string(v)})
	})
	mux.HandleFunc("/gossip", func(w http.ResponseWriter, r *http.Request) {
		go n.StartGossipLoop(false)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/check", func(w http.ResponseWriter, r *http.Request) {
		peer, ok := n.Cluster.GetPeer("C")
		if !ok {
			http.Error(w, "missing C", 400)
			return
		}
		before := node.GetMembershipVersion(n)
		n.AddSuspectedDeadPeer(peer)
		n.CheckSuspectedPeers()
		if n.Cluster.HasPeer("C") || node.GetMembershipVersion(n) <= before {
			http.Error(w, "failed peer was not removed with a version increase", 500)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	ready, err := json.Marshal(addresses{n.Hostname, server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("DUKE_TEST_READY"), ready, 0600); err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, os.Stdin)
}

func startClusterNode(t *testing.T, id, seed string) (addresses, func()) {
	t.Helper()
	ready := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestClusterNodeProcess$")
	cmd.Env = append(os.Environ(), "DUKE_TEST_NODE_ID="+id, "DUKE_TEST_SEED="+seed, "DUKE_TEST_READY="+ready)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("node %s: %v", id, err)
		}
		if t.Failed() {
			t.Logf("node %s output: %s", id, logs.String())
		}
	}
	t.Cleanup(stop)
	var addr addresses
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
		data, err := os.ReadFile(ready)
		if err == nil && json.Unmarshal(data, &addr) == nil {
			return addr, stop
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("node %s failed to start", id)
	return addresses{}, nil
}

func TestThreeNodeCluster(t *testing.T) {
	if testing.Short() {
		t.Skip("multi-process cluster")
	}
	a, _ := startClusterNode(t, "A", "")
	b, _ := startClusterNode(t, "B", a.TCP)
	c, stopC := startClusterNode(t, "C", a.TCP)
	client := &http.Client{Timeout: 4 * time.Second}
	defer client.CloseIdleConnections()
	call := func(addr addresses, path, body string, out any) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, err := http.NewRequest(method, addr.HTTP+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode/100 != 2 {
			t.Fatalf("%s %s: %s", addr.HTTP, path, resp.Status)
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatal(err)
			}
		}
	}
	waitFor := func(addr addresses, members string, minVersion int, value string) {
		t.Helper()
		var last snapshot
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			call(addr, "/state?key=c", "", &last)
			ids := ""
			for _, p := range last.Members {
				ids += p.NodeID
			}
			if ids == members && last.Version >= minVersion && last.Found == (value != "") && last.Value == value {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%s: want members %s version >= %d value %q, last state %+v", addr.HTTP, members, minVersion, value, last)
	}
	// B joined first and can learn about C only through gossip from A.
	waitFor(b, "AB", 1, "")
	waitFor(c, "ABC", 2, "")
	call(a, "/gossip", "{}", nil)
	waitFor(b, "ABC", 2, "")
	read := func(addr addresses, want string) {
		t.Helper()
		var got GetResponse
		call(addr, "/get?key=c", "", &got)
		if !got.Found || got.Value != want || got.Error != "" {
			t.Fatalf("GET: %+v, want %q", got, want)
		}
	}
	// For key c, C owns the key and A is its only replica.
	for _, v := range []string{"first", "second"} {
		var put PutResponse
		call(b, "/put", `{"key":"c","value":"`+v+`"}`, &put)
		if !put.Success || put.Error != "" {
			t.Fatalf("PUT: %+v", put)
		}
		waitFor(c, "ABC", 2, v)
		waitFor(a, "ABC", 2, v)
		waitFor(b, "ABC", 2, "")
		read(a, v)
		read(b, v)
	}
	stopC()
	read(b, "second") // Connection refused at C must fall back to A.
	call(b, "/check", "{}", nil)
	waitFor(b, "AB", 3, "")
}
