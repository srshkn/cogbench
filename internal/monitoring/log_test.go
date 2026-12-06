package monitoring

import (
	"bytes"
	"encoding/json"
	"io"
	"sync"
	"testing"
)

func TestConcurrentWrites(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := logger.Write(map[string]any{"index": i}); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	dec := json.NewDecoder(&buf)
	count := 0
	for {
		var event map[string]any
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		count++
	}
	if count != 100 {
		t.Fatalf("got %d events", count)
	}
}
