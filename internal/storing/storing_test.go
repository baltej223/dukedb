package storing

import (
	"bytes"
	"strconv"
	"sync"
	"testing"
)

func TestKeyLifecycle(t *testing.T) {
	InitialiseKV()
	Delete("missing")
	if _, ok := Get("key"); ok || Exists("key") || Count() != 0 {
		t.Fatal("expected empty store")
	}
	for _, v := range [][]byte{[]byte("first"), {}, {0, 255, 10}} {
		Put("key", v)
		if got, ok := Get("key"); !ok || !bytes.Equal(got, v) || !Exists("key") || Count() != 1 {
			t.Fatalf("Get = %v, %t; want %v, true and one entry", got, ok, v)
		}
	}
	Put("other", []byte("keep"))
	Delete("key")
	Delete("key")
	if Exists("key") || !Exists("other") || Count() != 1 {
		t.Fatal("delete affected wrong keys")
	}
}

func TestConcurrentKeys(t *testing.T) {
	InitialiseKV()
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Go(func() {
			k := strconv.Itoa(i)
			Put(k, []byte(k))
			if got, ok := Get(k); !ok || string(got) != k {
				t.Errorf("Get(%q) = %q, %t", k, got, ok)
			}
			if i%2 == 0 {
				Delete(k)
			}
		})
	}
	wg.Wait()
	if Count() != 16 {
		t.Fatalf("count = %d, want 16", Count())
	}
	for i := range 32 {
		if Exists(strconv.Itoa(i)) != (i%2 == 1) {
			t.Errorf("unexpected presence for key %d", i)
		}
	}
}
