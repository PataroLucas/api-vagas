package main

import (
	"os"
	"testing"
)

func TestSyncRequiresBoardConfiguration(t *testing.T) {
	previousBoard, hadBoard := os.LookupEnv("GH_BOARD")
	previousCompany, hadCompany := os.LookupEnv("GH_COMPANY")
	t.Cleanup(func() {
		if hadBoard {
			_ = os.Setenv("GH_BOARD", previousBoard)
		} else {
			_ = os.Unsetenv("GH_BOARD")
		}
		if hadCompany {
			_ = os.Setenv("GH_COMPANY", previousCompany)
		} else {
			_ = os.Unsetenv("GH_COMPANY")
		}
	})
	_ = os.Unsetenv("GH_BOARD")
	_ = os.Unsetenv("GH_COMPANY")
	if code := run([]string{"sync"}); code != 2 {
		t.Fatalf("sync without configuration exit = %d, want 2", code)
	}
}

func TestUnknownCommandReturnsUsageError(t *testing.T) {
	if code := run([]string{"unknown"}); code != 2 {
		t.Fatalf("unknown command exit = %d, want 2", code)
	}
}
