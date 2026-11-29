package receipt

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"print-agent/internal/api"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files with the current rendering")

// agentClock is the agent time in golden tests: the date printed when the payload carries none.
var agentClock = time.Date(2026, 11, 29, 9, 5, 0, 0, time.UTC)

// escape makes ESC/POS bytes readable and diffable. It is injective: two different byte
// streams never share an escaped form, so comparing escaped text compares bytes.
// Printable ASCII and line feeds are kept, every other byte (and '<') becomes <XX>.
func escape(raw []byte) string {
	var b strings.Builder
	for _, c := range raw {
		if c == '\n' || (c >= 0x20 && c <= 0x7e && c != '<') {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "<%02X>", c)
	}
	return b.String()
}

// renderPayload prints a job payload the way the dispatcher does and returns the bytes
// sent to the printer.
func renderPayload(t *testing.T, payload []byte) []byte {
	t.Helper()
	sleep = func(time.Duration) {}
	t.Cleanup(func() { sleep = time.Sleep })
	for _, key := range []string{"STORE_ADDRESS_LINE1", "STORE_ADDRESS_LINE2", "STORE_PHONE", "STORE_VAT_NUMBER", "STORE_SOCIAL_HANDLE", "STORE_WEBSITE", "RECEIPT_PRINTABLE_DOTS", "RECEIPT_LOGO_PATH"} {
		t.Setenv(key, "")
	}

	job := api.Job{Payload: json.RawMessage(payload)}
	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatalf("parsing receipt payload: %v", err)
	}

	device := filepath.Join(t.TempDir(), "printer")
	if err := os.WriteFile(device, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	printer := &Printer{Device: device}

	if p.Type == "put_aside" {
		pa, err := job.ParsePutAsidePayload()
		if err != nil {
			t.Fatalf("parsing put_aside payload: %v", err)
		}
		err = printer.PrintPutAsideTicket(PutAsideFromPayload(pa))
		if err != nil {
			t.Fatal(err)
		}
	} else if err := printer.PrintReceipt(FromPayload(p, agentClock)); err != nil {
		t.Fatal(err)
	}

	out, err := os.ReadFile(device)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// assertGolden compares the rendering of every testdata/<dir>/*.json payload with its
// .golden file (go test ./internal/receipt -update rewrites them).
func assertGolden(t *testing.T, dir string) {
	t.Helper()
	payloads, err := filepath.Glob(filepath.Join("testdata", dir, "*.json"))
	if err != nil || len(payloads) == 0 {
		t.Fatalf("no payload in testdata/%s (%v)", dir, err)
	}
	for _, path := range payloads {
		name := strings.TrimSuffix(filepath.Base(path), ".json")
		t.Run(name, func(t *testing.T) {
			payload, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got := escape(renderPayload(t, payload))
			goldenPath := strings.TrimSuffix(path, ".json") + ".golden"
			if *updateGolden {
				if err := os.WriteFile(goldenPath, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(want, []byte(got)) {
				t.Errorf("rendering differs from %s\n--- want\n%s\n--- got\n%s", goldenPath, want, got)
			}
		})
	}
}

// Payloads as chapitreneuf develop sends them before #1001. Their rendering is frozen:
// it only changes where the #1001 contract says so (see testdata/legacy/README.md).
func TestLegacyPayloadsKeepTheirRendering(t *testing.T) {
	assertGolden(t, "legacy")
}

func TestEscapeIsInjectiveOnControlBytes(t *testing.T) {
	if got := escape([]byte{0x1b, 'a', 1, '<', '\n', 0xc3}); got != "<1B>a<01><3C>\n<C3>" {
		t.Fatalf("escape = %q", got)
	}
}
