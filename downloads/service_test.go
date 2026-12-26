package downloads

import (
	"context"
	"testing"
)

type fakeDispatcher struct{ called bool }

func (d *fakeDispatcher) Inspect(context.Context, string) error         { d.called = true; return nil }
func (d *fakeDispatcher) Process(context.Context, string, string) error { d.called = true; return nil }

func TestSubmissionRequiresAuthorisationAndASupportedPostBeforeAnyWork(t *testing.T) {
	for _, test := range []struct {
		url        string
		authorised bool
	}{{"https://x.com/example/status/123", false}, {"https://127.0.0.1/private", true}} {
		queue := &fakeDispatcher{}
		service := &Service{Queue: queue}
		if _, err := service.Submit(t.Context(), "owner", test.url, test.authorised); err == nil {
			t.Fatal("accepted an unauthorised or unsupported request")
		}
		if queue.called {
			t.Fatal("dispatched work for an invalid request")
		}
	}
}
