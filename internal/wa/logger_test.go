package wa

import (
	"bytes"
	"strings"
	"testing"

	waLog "go.mau.fi/whatsmeow/util/log"
)

func TestWhatsmeowLoggerWritesToConfiguredWriter(t *testing.T) {
	var stderr bytes.Buffer
	logger := newWhatsmeowLogger("Client", "ERROR", &stderr)

	logger.Warnf("hidden warning")
	if stderr.Len() != 0 {
		t.Fatalf("WARN was written for ERROR logger: %q", stderr.String())
	}

	logger.Errorf("Failed to issue privacy token for %s: %v", "123@s.whatsapp.net", "bad-request")
	got := stderr.String()
	if !strings.Contains(got, "[Client ERROR] Failed to issue privacy token for 123@s.whatsapp.net: bad-request") {
		t.Fatalf("unexpected log line: %q", got)
	}
}

func TestWhatsmeowLoggerSubmoduleSharesWriter(t *testing.T) {
	var stderr bytes.Buffer
	logger := newWhatsmeowLogger("Client", "ERROR", &stderr)

	logger.Sub("Socket").Errorf("boom")
	got := stderr.String()
	if !strings.Contains(got, "[Client/Socket ERROR] boom") {
		t.Fatalf("unexpected submodule log line: %q", got)
	}
}

func TestWhatsmeowLoggerWarnLevel(t *testing.T) {
	var stderr bytes.Buffer
	client := newWhatsmeowLogger("Client", "WARN", &stderr)

	for _, tc := range []struct {
		module string
		logger waLog.Logger
	}{
		{"Client", client},
		{"Client/Socket", client.Sub("Socket")},
	} {
		t.Run(tc.module, func(t *testing.T) {
			stderr.Reset()
			tc.logger.Debugf("hidden debug")
			tc.logger.Infof("hidden info")
			if stderr.Len() != 0 {
				t.Fatalf("DEBUG or INFO was written for WARN logger: %q", stderr.String())
			}

			tc.logger.Warnf("dropped: %s", "reason")
			tc.logger.Errorf("boom")
			got := stderr.String()
			for _, want := range []string{
				"[" + tc.module + " WARN] dropped: reason\n",
				"[" + tc.module + " ERROR] boom\n",
			} {
				if !strings.Contains(got, want) {
					t.Fatalf("log output %q missing %q", got, want)
				}
			}
		})
	}
}
