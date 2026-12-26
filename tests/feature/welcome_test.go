package feature_test

import (
	"testing"

	"app/tests"
)

func TestTheDownloaderPageRenders(t *testing.T) {
	client := tests.New(t)

	client.Get("/").AssertOK().AssertInertia("Downloads/Create").AssertProp("download", nil)
}
