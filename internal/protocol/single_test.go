package protocol

import "testing"

func TestSingle(t *testing.T) {
	single := Single{Model: "test", Prompt: "question"}
	request, err := single.Next(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Request{Model: "test", Prompt: "question"}
	if request == nil || *request != want {
		t.Fatalf("first request = %v, want %v", request, want)
	}

	history := []Response{{Model: "test", Content: "answer"}}
	request, err = single.Next(history)
	if err != nil || request != nil {
		t.Fatalf("after response got (%v, %v), want (nil, nil)", request, err)
	}
}
