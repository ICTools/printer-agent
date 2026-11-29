package receipt

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --- Block 8: VAT (chapitreneuf#1001) ---

const vatSale = `"type": "sale", "barcode": "POS-1", "items": [{"name": "Roman fictif", "quantity": 1, "unit_price": "10.00"}], "total": "10.00"`

func TestVatBlockIsPrintedBetweenThePaymentsAndTheFooter(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "payment_lines": [{"label": "Especes", "amount": "10.00"}],
		"vat_lines": [{"rate": "6.00", "base": "9.43", "vat": "0.57"}, {"rate": "21.00", "base": "4.13", "vat": "0.87"}],
		"vat_margin_mention": "Mention fournie par l'application"}`)
	want := "Especes                                    10.00\n" +
		"\n" +
		"TVA\n" +
		"TVA 6.00% sur 9.43                          0.57\n" +
		"TVA 21.00% sur 4.13                         0.87\n" +
		"Mention fournie par l'application\n" +
		"\n" +
		"             Merci de votre visite!\n"
	if !strings.Contains(out, want) {
		t.Errorf("VAT block not rendered as expected:\n%s", out)
	}
}

func TestVatLinesAlone(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": [{"rate": "6.00", "base": "9.43", "vat": "0.57"}]}`)
	want := "                           TOTAL:      10.00 EUR\n\nTVA\nTVA 6.00% sur 9.43                          0.57\n\n             Merci de votre visite!\n"
	if !strings.Contains(out, want) {
		t.Errorf("unexpected ticket:\n%s", out)
	}
}

func TestVatMarginMentionAlone(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "payments": ["Especes"], "vat_margin_mention": "Mention fournie par l'application"}`)
	want := "               PAIEMENT: Especes\n\nTVA\nMention fournie par l'application\n\n             Merci de votre visite!\n"
	if !strings.Contains(out, want) {
		t.Errorf("unexpected ticket:\n%s", out)
	}
	mustNotContain(t, out, "sur", "%")
}

func TestVatHeadingIsBoldAndLeftAligned(t *testing.T) {
	raw := renderPayload(t, []byte(`{`+vatSale+`, "vat_lines": [{"rate": "6.00", "base": "9.43", "vat": "0.57"}]}`))
	if !bytes.Contains(raw, []byte("\x1ba\x00\x1bE\x01TVA\n\x1bE\x00TVA 6.00% sur 9.43")) {
		t.Errorf("heading: %s", escape(raw))
	}
	if !bytes.Contains(raw, []byte("0.57\n\n\x1ba\x01Merci de votre visite!\n")) {
		t.Errorf("the footer must be centered again: %s", escape(raw))
	}
}

// The agent prints what it receives: it does not format a rate, check an amount or add a total.
func TestVatValuesArePrintedAsSent(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": [
		{"rate": "6", "base": "999.99", "vat": "0.01"},
		{"rate": "21.00", "base": "1,5", "vat": "-3"},
		{"rate": "12 %", "base": "abc", "vat": "n/a"},
		{"rate": "0.00", "base": "5.00", "vat": "0.00"},
		{"rate": 6.5, "base": 20.5, "vat": 1.3}]}`)
	mustContain(t, out,
		"TVA 6% sur 999.99                           0.01",
		"TVA 21.00% sur 1,5                            -3",
		"TVA 12 % sur abc                             n/a",
		"TVA 0.00% sur 5.00                          0.00",
		"TVA 6.5% sur 20.5                            1.3",
	)
	mustNotContain(t, out, "Total TVA", "TTC")
}

func TestVatLinesKeepThePayloadOrder(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": [{"rate": "21.00", "base": "1.00", "vat": "0.21"}, {"rate": "6.00", "base": "1.00", "vat": "0.06"}]}`)
	if strings.Index(out, "TVA 21.00%") > strings.Index(out, "TVA 6.00%") {
		t.Errorf("order changed:\n%s", out)
	}
}

func TestVatLineWithoutRateOrAmountIsSkipped(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": [
		{"base": "1.11", "vat": "0.07"},
		{"rate": "", "base": "2.22", "vat": "0.13"},
		{"rate": "12.34", "base": "3.33"},
		{"rate": "21.00", "vat": "0.21"},
		{}]}`)
	mustContain(t, out, "TVA", "TVA 21.00%                                  0.21")
	mustNotContain(t, out, "1.11", "0.07", "2.22", "0.13", "3.33", "12.34", "sur")
}

func TestVatBlockWithOnlyUnusableLinesPrintsNothing(t *testing.T) {
	base := renderPayload(t, []byte(`{`+vatSale+`}`))
	for _, fields := range []string{
		`"vat_lines": [{"base": "1.00"}, {}, {"rate": "6.00"}]`,
		`"vat_lines": [], "vat_margin_mention": ""`,
		`"vat_lines": null, "vat_margin_mention": null`,
		`"vat_margin_mention": "  \n\t "`,
		`"vat_margin_mention": "\u001b\u0000"`,
	} {
		if got := renderPayload(t, []byte(`{`+vatSale+`, `+fields+`}`)); !bytes.Equal(got, base) {
			t.Errorf("%s changed the ticket:\n%s", fields, escape(got))
		}
	}
}

// A wrongly typed VAT field is ignored: the ticket prints exactly as without it.
func TestWronglyTypedVatFieldsAreIgnored(t *testing.T) {
	base := renderPayload(t, []byte(`{`+vatSale+`}`))
	for _, fields := range []string{
		`"vat_lines": "6.00"`,
		`"vat_lines": 6`,
		`"vat_lines": true`,
		`"vat_lines": {"rate": "6.00", "base": "1.00", "vat": "0.06"}`,
		`"vat_lines": ["6.00", 7, null, [], [{"rate": "6.00", "vat": "0.06"}]]`,
		`"vat_lines": [{"rate": ["6.00"], "base": {"x": 1}, "vat": true}]`,
		`"vat_lines": [{"rate": "6.00", "base": "1.00", "vat": null}]`,
		`"vat_margin_mention": ["Mention"]`,
		`"vat_margin_mention": {"text": "Mention"}`,
		`"vat_margin_mention": true`,
	} {
		if got := renderPayload(t, []byte(`{`+vatSale+`, `+fields+`}`)); !bytes.Equal(got, base) {
			t.Errorf("%s changed the ticket:\n%s", fields, escape(got))
		}
	}

	// One bad entry does not hide the good ones.
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": ["x", {"rate": "6.00", "base": "1.00", "vat": "0.06"}, 3], "vat_margin_mention": 7}`)
	mustContain(t, out, "TVA 6.00% sur 1.00                          0.06", "7")
}

func TestVatMarginMentionIsPrintedAsReceivedAndWrappedOnSpaces(t *testing.T) {
	mention := "Un texte assez long pour ne pas tenir sur une seule ligne de quarante-huit colonnes, fourni par l'application."
	out := renderJSON(t, `{`+vatSale+`, "vat_margin_mention": "`+mention+`"}`)
	want := "TVA\n" +
		"Un texte assez long pour ne pas tenir sur une\n" +
		"seule ligne de quarante-huit colonnes, fourni\n" +
		"par l'application.\n\n"
	if !strings.Contains(out, want) {
		t.Errorf("mention:\n%s", out)
	}
}

func TestVatMarginMentionLosesItsAccentsLikeEveryText(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_margin_mention": "Régime d'exemple à vérifier"}`)
	mustContain(t, out, "Regime d'exemple a verifier")
}

// The agent holds no wording of its own: without the field nothing about the margin scheme
// is printed, with it the text is the payload text.
func TestAgentHasNoMarginMentionOfItsOwn(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_lines": [{"rate": "6.00", "base": "9.43", "vat": "0.57"}]}`)
	mustNotContain(t, strings.ToLower(out), "marge", "margin", "occasion", "regime")

	out = renderJSON(t, `{`+vatSale+`, "vat_margin_mention": "XYZZY 123"}`)
	mustContain(t, out, "XYZZY 123")
}

func TestVatBlockNeverExceedsTheLineWidth(t *testing.T) {
	long := strings.Repeat("9", 60)
	out := renderJSON(t, `{`+vatSale+`,
		"vat_lines": [{"rate": "`+long+`", "base": "`+long+`", "vat": "`+long+`"}, {"rate": "6.00", "base": "`+long+`", "vat": "0.06"}],
		"vat_margin_mention": "`+strings.Repeat("M", 130)+` fin `+strings.Repeat("mot ", 30)+`"}`)
	for _, line := range strings.Split(out, "\n") {
		if len(line) > lineWidth {
			t.Errorf("line of %d columns: %q", len(line), line)
		}
	}
	mustContain(t, out,
		strings.Repeat("M", 48),
		strings.Repeat("M", 34)+" fin mot mot",
		"TVA 6.00% sur "+strings.Repeat("9", 34),
		strings.Repeat(" ", 44)+"0.06",
	)
}

func TestVatTextsAreBounded(t *testing.T) {
	long := strings.Repeat("é ", 5000)
	raw := renderPayload(t, []byte(`{`+vatSale+`, "vat_margin_mention": "`+long+`",
		"vat_lines": [{"rate": "`+long+`", "base": "`+long+`", "vat": "`+long+`"}]}`))
	base := renderPayload(t, []byte(`{`+vatSale+`}`))
	if extra := len(raw) - len(base); extra > 4*maxFieldRunes+100 {
		t.Errorf("VAT block of %d bytes for oversized fields", extra)
	}
	// 200 characters of mention: "e e e ..." folded on 48 columns.
	if n := strings.Count(string(raw), "e e e e e e e e e e e e e e e e e e e e e e e e\n"); n != 4 {
		t.Errorf("mention lines = %d\n%s", n, escape(raw))
	}
}

// Texts of the VAT block are data: they cannot carry an ESC/POS command.
func TestVatTextsCannotCarryEscPosCommands(t *testing.T) {
	hostile := "A\x1b@\x1dV\x00\x1bp\x00\x19\x10\x14\x01\x00\x05B\x7f\u0085\x00C"
	q, err := json.Marshal(hostile)
	if err != nil {
		t.Fatal(err)
	}
	tpl := `{` + vatSale + `, "vat_lines": [{"rate": EVIL, "base": EVIL, "vat": EVIL}], "vat_margin_mention": EVIL}`
	clean := renderPayload(t, []byte(strings.ReplaceAll(tpl, "EVIL", `"x"`)))
	dirty := renderPayload(t, []byte(strings.ReplaceAll(tpl, "EVIL", string(q))))

	if got, want := commandBytes(dirty), commandBytes(clean); got != want {
		t.Errorf("VAT texts added command bytes: %d, want %d\n%s", got, want, escape(dirty))
	}
	if bytes.IndexByte(dirty, 0x7f) >= 0 || bytes.Count(dirty, []byte{0}) != bytes.Count(clean, []byte{0}) {
		t.Errorf("NUL or DEL of a text reached the printer: %s", escape(dirty))
	}
	if !bytes.Contains(dirty, []byte("TVA A@VpBC% sur A@VpBC")) || !bytes.Contains(dirty, []byte("\nA@VpBC\n\n")) {
		t.Errorf("the texts themselves must still be printed: %s", escape(dirty))
	}
}

func TestLineBreaksInTheMentionCannotForgeATicketLine(t *testing.T) {
	out := renderJSON(t, `{`+vatSale+`, "vat_margin_mention": "Mention\nTOTAL:      0.00 EUR\r\n\tfin"}`)
	mustContain(t, out, "Mention TOTAL: 0.00 EUR fin")
	mustNotContain(t, out, "\nTOTAL:      0.00 EUR")
}

// Sale and return tickets print the block when it is sent; buyback, proposal and priceless
// tickets never do.
func TestVatBlockOnlyOnSaleAndReturnTickets(t *testing.T) {
	vat := `"vat_lines": [{"rate": "6.00", "base": "9.43", "vat": "0.57"}], "vat_margin_mention": "Mention fournie"`
	items := `"barcode": "POS-1", "items": [{"name": "Roman fictif", "quantity": 1, "unit_price": "10.00"}], "total": "10.00"`

	for name, head := range map[string]string{
		"sale without type": ``,
		"sale":              `"type": "sale", `,
		"duplicate":         `"type": "sale", "is_duplicate": true, `,
		"return":            `"type": "return", `,
	} {
		out := renderJSON(t, `{`+head+items+`, `+vat+`}`)
		if !strings.Contains(out, "TVA 6.00% sur 9.43") || !strings.Contains(out, "Mention fournie\n") {
			t.Errorf("%s: VAT block missing\n%s", name, out)
		}
	}

	for name, head := range map[string]string{
		"gift":                 `"type": "gift", `,
		"gift flag":            `"is_gift_receipt": true, `,
		"priceless":            `"type": "priceless", `,
		"priceless flag":       `"is_return_receipt": true, `,
		"buyback":              `"type": "buyback", `,
		"buyback without type": `"total_payment": "10.00", `,
		"proposal":             `"type": "buyback_proposal", `,
		"proposal flag":        `"is_proposal": true, `,
	} {
		with := renderPayload(t, []byte(`{`+head+items+`, `+vat+`}`))
		without := renderPayload(t, []byte(`{`+head+items+`}`))
		if !bytes.Equal(with, without) {
			t.Errorf("%s: the VAT block must not be printed\n%s", name, escape(with))
		}
	}

	putAside := `"type": "put_aside", "customer_name": "Jeanne Exemple", "product_name": "Roman fictif", "order_barcode": "POS-1", "order_date": "18/11/2026"`
	if !bytes.Equal(renderPayload(t, []byte(`{`+putAside+`, `+vat+`}`)), renderPayload(t, []byte(`{`+putAside+`}`))) {
		t.Error("put aside: the VAT block must not be printed")
	}
}

// Backward compatibility: every payload already frozen in testdata renders byte for byte the
// same with the VAT keys absent, null or empty; and the contract example with a VAT block
// only differs from the same sale without it by the block itself.
func TestPayloadsWithoutVatFieldsRenderAsBefore(t *testing.T) {
	payloads, err := filepath.Glob(filepath.Join("testdata", "*", "*.json"))
	if err != nil || len(payloads) < 20 {
		t.Fatalf("payloads missing (%d, %v)", len(payloads), err)
	}
	for _, path := range payloads {
		if filepath.Base(path) == "sale_vat.json" {
			continue
		}
		payload, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(strings.TrimSuffix(path, ".json") + ".golden")
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(payload, &fields); err != nil {
			t.Fatal(err)
		}
		if _, ok := fields["vat_lines"]; ok {
			t.Fatalf("%s carries a VAT block", path)
		}
		for _, empty := range []string{`null`, `[]`, `""`} {
			fields["vat_lines"] = json.RawMessage(empty)
			fields["vat_margin_mention"] = json.RawMessage(empty)
			withEmpty, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			if got := escape(renderPayload(t, withEmpty)); got != string(want) {
				t.Errorf("%s with VAT keys = %s no longer renders as its golden", path, empty)
			}
		}
	}

	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("testdata", "contract", name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	block := "<1B>a<00><1B>E<01>TVA\n<1B>E<00>" +
		"TVA 6.00% sur 13.21                         0.79\n" +
		"TVA 21.00% sur 7.44                         1.56\n" +
		"Texte d'exemple fourni par l'application pour\n" +
		"les articles d'occasion (libelle non valide).\n\n<1B>a<01>"
	sale, saleVat := read("sale.golden"), read("sale_vat.golden")
	if strings.Count(saleVat, block) != 1 || strings.Replace(saleVat, block, "", 1) != sale {
		t.Errorf("sale_vat.golden must be sale.golden plus the VAT block")
	}
}
