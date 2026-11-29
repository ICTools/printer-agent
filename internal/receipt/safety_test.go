package receipt

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// commandBytes counts the bytes that start an ESC/POS command (ESC, GS, DLE, FS).
func commandBytes(raw []byte) int {
	n := 0
	for _, c := range raw {
		if c == 0x1b || c == 0x1d || c == 0x10 || c == 0x1c {
			n++
		}
	}
	return n
}

// Texts of the payload are data: a name carrying ESC/POS commands (cut, open drawer, reset)
// prints as plain text and adds no command byte to the ticket.
func TestPayloadTextsCannotCarryEscPosCommands(t *testing.T) {
	hostile := "A\x1b@\x1dV\x00\x1bp\x00\x19\x10\x14\x01\x00\x05B\x7f\u0085\x00C"
	q, err := json.Marshal(hostile)
	if err != nil {
		t.Fatal(err)
	}
	evil := string(q)

	clean := renderPayload(t, []byte(`{"type": "sale", "barcode": "POS-1", "title": "T", "is_duplicate": true,
		"operation_date": "2026-11-27T15:42:10+01:00", "original_barcode": "x", "cashier_name": "x", "customer_name": "x",
		"store_address_1": "x", "store_address_2": "x", "store_phone": "x", "store_vat": "x", "store_social": "x", "store_website": "x",
		"items": [{"name": "x", "quantity": 1, "unit_price": "1.00", "discount_percent": "5", "original_unit_price": "2.00"}],
		"subtotal": "1.00", "total": "1.00", "discount_label": "x", "discount_amount": "1.00",
		"buyback_items": [{"name": "x", "barcode": "x", "amount": "1.00"}],
		"return_credits": [{"name": "x", "barcode": "x", "amount": "1.00"}],
		"bonus": "1.00", "bonus_label": "x", "payments": ["x"],
		"payment_lines": [{"method": "x", "label": "x", "amount": "1.00", "amount_given": "1.00", "change_given": "1.00",
			"gift_card_last4": "x", "gift_card_balance": "1.00", "reference": "x"}]}`))

	dirty := renderPayload(t, []byte(strings.ReplaceAll(`{"type": "sale", "barcode": "POS-1", "title": EVIL, "is_duplicate": true,
		"operation_date": EVIL, "original_barcode": EVIL, "cashier_name": EVIL, "customer_name": EVIL,
		"store_address_1": EVIL, "store_address_2": EVIL, "store_phone": EVIL, "store_vat": EVIL, "store_social": EVIL, "store_website": EVIL,
		"items": [{"name": EVIL, "quantity": 1, "unit_price": EVIL, "discount_percent": EVIL, "original_unit_price": EVIL}],
		"subtotal": EVIL, "total": EVIL, "discount_label": EVIL, "discount_amount": EVIL,
		"buyback_items": [{"name": EVIL, "barcode": EVIL, "amount": EVIL}],
		"return_credits": [{"name": EVIL, "barcode": EVIL, "amount": EVIL}],
		"bonus": EVIL, "bonus_label": EVIL, "payments": [EVIL],
		"payment_lines": [{"method": EVIL, "label": EVIL, "amount": EVIL, "amount_given": EVIL, "change_given": EVIL,
			"gift_card_last4": EVIL, "gift_card_balance": EVIL, "reference": EVIL}]}`, "EVIL", evil)))

	if got, want := commandBytes(dirty), commandBytes(clean); got != want {
		t.Errorf("payload texts added command bytes: %d, want %d\n%s", got, want, escape(dirty))
	}
	if bytes.IndexByte(dirty, 0x7f) >= 0 || bytes.Count(dirty, []byte{0}) != bytes.Count(clean, []byte{0}) {
		t.Errorf("NUL or DEL of a text reached the printer: %s", escape(dirty))
	}
	if !bytes.Contains(dirty, []byte("Caissier: A@VpBC\n")) {
		t.Errorf("the text itself must still be printed: %s", escape(dirty))
	}
}

func TestBarcodeTextCannotCarryEscPosCommands(t *testing.T) {
	for _, symbology := range []string{"CODE128", "QR"} {
		raw := renderPayload(t, []byte(`{"barcode": "POS-1\u001b@\u001dV\u0000", "barcode_symbology": "`+symbology+`", "items": [], "total": "1.00"}`))
		if !bytes.Contains(raw, []byte("Ticket: POS-1@V\n")) {
			t.Errorf("%s: %s", symbology, escape(raw))
		}
		if bytes.Contains(raw, []byte("\x1b@\x1dV\x00")) {
			t.Errorf("%s: command sequence of the barcode reached the printer: %s", symbology, escape(raw))
		}
	}
}

func TestLineBreaksInATextBecomeSpaces(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", "cashier_name": "Camille\nTOTAL: 0.00 EUR\tx\r", "items": [], "total": "1.00"}`)
	mustContain(t, out, "Caissier: Camille TOTAL: 0.00 EUR x ")
}

func TestPayloadTextsAreBounded(t *testing.T) {
	long := strings.Repeat("é", 5000)
	raw := renderPayload(t, []byte(`{"barcode": "POS-1", "title": "`+long+`", "cashier_name": "`+long+`", "customer_name": "`+long+`",
		"store_address_1": "`+long+`", "payments": ["`+long+`"], "total": "`+long+`", "subtotal": "`+long+`",
		"discount_label": "`+long+`", "discount_amount": "`+long+`",
		"items": [{"name": "`+long+`", "quantity": 1, "unit_price": "`+long+`"}],
		"buyback_items": [{"name": "`+long+`", "barcode": "`+long+`", "amount": "`+long+`"}],
		"payment_lines": [{"label": "`+long+`", "amount": "`+long+`", "gift_card_last4": "`+long+`", "reference": "`+long+`"}]}`))
	if len(raw) > 4000 {
		t.Errorf("ticket of %d bytes for oversized fields", len(raw))
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if len(line) > maxFieldRunes+40 {
			t.Errorf("line of %d bytes", len(line))
		}
	}
	text := string(raw)
	for _, want := range []string{"Caissier: " + strings.Repeat("e", 38) + "\n", "Client: " + strings.Repeat("e", 40) + "\n", "  Ref. " + strings.Repeat("e", 41) + "\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestStripControl(t *testing.T) {
	for in, want := range map[string]string{
		"Roman fictif":            "Roman fictif",
		"L'été — œuvre":           "L'été — œuvre", // printable non-ASCII is kept as before
		"a\x1bb\x1dc\x00d\x7fe":   "abcde",
		"a\nb\tc\rd":              "a b c d",
		"a\u0080b\u009fc":         "abc",
		strings.Repeat("x", 1000): strings.Repeat("x", maxFieldRunes),
	} {
		if got := stripControl(in); got != want {
			t.Errorf("stripControl(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPutAsideTextsCannotCarryEscPosCommands(t *testing.T) {
	reference := renderPayload(t, []byte(`{"type": "put_aside", "customer_name": "AB", "customer_phone": "AB",
		"product_name": "AB", "product_barcode": "12", "order_barcode": "AB", "order_date": "AB"}`))
	raw := renderPayload(t, []byte(`{"type": "put_aside", "customer_name": "A\u001b@\u001dV\u0000B", "customer_phone": "A\u001bp\u0000B",
		"product_name": "A\u001b@B", "product_barcode": "1\u0000\u001b@2", "order_barcode": "A\u001dV\u0001B", "order_date": "A\u001b@B"}`))
	if got, want := commandBytes(raw), commandBytes(reference); got != want {
		t.Errorf("put-aside texts added command bytes: %d, want %d\n%s", got, want, escape(raw))
	}
	if !bytes.Contains(raw, []byte("Client: A@VB\n")) {
		t.Errorf("customer name: %s", escape(raw))
	}
}
