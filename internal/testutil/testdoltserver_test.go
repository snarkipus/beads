//go:build !windows

package testutil

import (
	"fmt"
	"strings"
	"testing"

	"github.com/testcontainers/testcontainers-go"
)

func TestDoltReadyOptionWaitsForFinalInitLog(t *testing.T) {
	req := testcontainers.GenericContainerRequest{}

	if err := doltReadyOption().Customize(&req); err != nil {
		t.Fatalf("Customize() error = %v", err)
	}
	if req.WaitingFor == nil {
		t.Fatal("expected wait strategy to be configured")
	}

	desc, ok := req.WaitingFor.(fmt.Stringer)
	if !ok {
		t.Fatalf("wait strategy does not implement fmt.Stringer: %T", req.WaitingFor)
	}

	waitDesc := desc.String()
	if !strings.Contains(waitDesc, doltReadyLog) {
		t.Fatalf("wait strategy %q does not include final readiness log %q", waitDesc, doltReadyLog)
	}
	if strings.Contains(waitDesc, "Server ready. Accepting connections.") {
		t.Fatalf("wait strategy %q still references the early readiness log", waitDesc)
	}
}
