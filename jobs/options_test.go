package jobs

import "testing"

func TestInspectionAndProcessingUseSeparateQueues(t *testing.T) {
	if (ProcessDownload{}).JobOptions().Queue != "inspections" {
		t.Fatal("inspection queue is not isolated")
	}
	if (ProcessMediaItem{}).JobOptions().Queue != "media" {
		t.Fatal("processing queue is not isolated")
	}
}
