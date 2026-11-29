package receipt

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// visibleText turns the ESC/POS bytes of a receipt into what is read on the 48-column
// paper, up to the barcode: commands are dropped and the alignment (ESC a n) is applied.
func visibleText(t *testing.T, raw []byte) string {
	t.Helper()
	var out strings.Builder
	align := byte(0)
	var line []byte
	flush := func() {
		text := string(line)
		line = line[:0]
		pad := 0
		switch align {
		case 1:
			pad = (lineWidth - len(text)) / 2
		case 2:
			pad = lineWidth - len(text)
		}
		if text == "" || pad < 0 {
			pad = 0
		}
		out.WriteString(strings.Repeat(" ", pad) + text + "\n")
	}
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == 0x1b && i+1 < len(raw) && raw[i+1] == '@':
			i++
		case c == 0x1b && i+2 < len(raw) && (raw[i+1] == 't' || raw[i+1] == 'E'):
			i += 2
		case c == 0x1b && i+2 < len(raw) && raw[i+1] == 'a':
			align = raw[i+2]
			i += 2
		case c == 0x1d:
			if len(line) != 0 {
				t.Fatalf("barcode starts in the middle of a line: %q", line)
			}
			return out.String()
		case c == '\n':
			flush()
		case c < 0x20 || c > 0x7e:
			t.Fatalf("unexpected byte 0x%02x at offset %d", c, i)
		default:
			line = append(line, c)
		}
	}
	return out.String()
}

func renderJSON(t *testing.T, payload string) string {
	t.Helper()
	return visibleText(t, renderPayload(t, []byte(payload)))
}

// The JSON examples of the chapitreneuf#1001 contract (section 4) render line for line as
// the contract specifies. The .txt files are the expected tickets, copied from the contract.
func TestContractExamplesRenderAsSpecified(t *testing.T) {
	expected, err := filepath.Glob(filepath.Join("testdata", "contract", "*.txt"))
	if err != nil || len(expected) < 7 {
		t.Fatalf("expected tickets missing (%d, %v)", len(expected), err)
	}
	for _, path := range expected {
		name := strings.TrimSuffix(filepath.Base(path), ".txt")
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			payload, err := os.ReadFile(strings.TrimSuffix(path, ".txt") + ".json")
			if err != nil {
				t.Fatal(err)
			}
			raw := renderPayload(t, payload)
			if got := visibleText(t, raw); got != string(want) {
				t.Errorf("ticket differs from the contract\n--- want\n%s--- got\n%s", want, got)
			}
			for _, line := range strings.Split(visibleText(t, raw), "\n") {
				if len(line) > lineWidth {
					t.Errorf("line wider than %d columns: %q", lineWidth, line)
				}
			}
			if !bytes.Contains(raw, []byte{0x1d, 'k', 73}) {
				t.Error("the ticket must end with its CODE128 barcode")
			}
		})
	}
}

// Same examples, frozen byte for byte (ESC/POS commands included).
func TestContractExamplesGolden(t *testing.T) {
	assertGolden(t, "contract")
}

const store = `"store_address_1": "Librairie Exemple"`

func mustContain(t *testing.T, out string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(out, want+"\n") {
			t.Errorf("missing line %q in\n%s", want, out)
		}
	}
}

func mustNotContain(t *testing.T, out string, forbidden ...string) {
	t.Helper()
	for _, f := range forbidden {
		if strings.Contains(out, f) {
			t.Errorf("unexpected %q in\n%s", f, out)
		}
	}
}

// --- Block 2: title and duplicate marker ---

func TestTitleComesFromThePayloadAndOverridesTheLegacyFlags(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", "is_return_receipt": true, "title": "TICKET SANS PRIX", "items": []}`)
	mustContain(t, out, "                TICKET SANS PRIX")
	mustNotContain(t, out, "TICKET DE RETOUR")
}

func TestWithoutTitleTheLegacyFlagsStillGiveOne(t *testing.T) {
	mustContain(t, renderJSON(t, `{"barcode": "POS-1", "is_return_receipt": true, "items": []}`), "                TICKET DE RETOUR")
	mustContain(t, renderJSON(t, `{"barcode": "POS-1", "is_gift_receipt": true, "items": []}`), "                 TICKET CADEAU")
}

func TestSaleWithoutTitleNorDuplicateHasNoTitleBlock(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+store+`, "items": [], "total": "0.00"}`)
	if !strings.HasPrefix(out, "               Librairie Exemple\n\nDate: ") {
		t.Errorf("unexpected header:\n%s", out)
	}
}

func TestDuplicateMarker(t *testing.T) {
	alone := renderJSON(t, `{"barcode": "POS-1", `+store+`, "is_duplicate": true, "items": [], "total": "0.00"}`)
	if !strings.Contains(alone, "Librairie Exemple\n\n                   DUPLICATA\n\nDate: ") {
		t.Errorf("DUPLICATA alone:\n%s", alone)
	}
	titled := renderJSON(t, `{"barcode": "POS-1", `+store+`, "is_gift_receipt": true, "is_duplicate": true, "items": []}`)
	if !strings.Contains(titled, "                 TICKET CADEAU\n                   DUPLICATA\n\nDate: ") {
		t.Errorf("DUPLICATA under the title:\n%s", titled)
	}
	for _, absent := range []string{`"is_duplicate": false,`, ``} {
		mustNotContain(t, renderJSON(t, `{"barcode": "POS-1", `+absent+` "items": [], "total": "0.00"}`), "DUPLICATA")
	}
}

func TestTitleAndDuplicateAreBold(t *testing.T) {
	raw := renderPayload(t, []byte(`{"barcode": "POS-1", "title": "RETOUR", "is_duplicate": true, "items": [], "total": "1.00"}`))
	if !bytes.Contains(raw, []byte("\x1bE\x01RETOUR\nDUPLICATA\n\n\x1bE\x00")) {
		t.Errorf("title block not bold: %s", escape(raw))
	}
}

// --- Block 3: date, reference, cashier, customer ---

func TestOperationDateIsPrintedAsCarriedByThePayload(t *testing.T) {
	for date, want := range map[string]string{
		"2026-11-27T15:42:10+01:00":     "Date: 27/11/2026 15:42",
		"2026-07-01T23:59:00+02:00":     "Date: 01/07/2026 23:59",
		"2026-11-27T14:42:10Z":          "Date: 27/11/2026 14:42", // no conversion to the shop time zone
		"2026-11-27T09:42:10-05:00":     "Date: 27/11/2026 09:42",
		"2026-11-27T15:42:10.123+01:00": "Date: 27/11/2026 15:42",
	} {
		mustContain(t, renderJSON(t, `{"barcode": "POS-1", "operation_date": "`+date+`", "items": [], "total": "0.00"}`), want)
	}
}

func TestOperationDateDoesNotDependOnTheAgentTimeZone(t *testing.T) {
	saved := time.Local
	t.Cleanup(func() { time.Local = saved })
	for _, zone := range []*time.Location{time.UTC, time.FixedZone("far", -11*3600), time.FixedZone("shop", 3600)} {
		time.Local = zone
		out := renderJSON(t, `{"barcode": "POS-1", "operation_date": "2026-11-27T15:42:10+01:00", "items": [], "total": "0.00"}`)
		mustContain(t, out, "Date: 27/11/2026 15:42")
	}
}

func TestWithoutUsableOperationDateTheAgentClockIsPrinted(t *testing.T) {
	// agentClock is 29/11/2026 09:05.
	for _, field := range []string{
		``,
		`"operation_date": "",`,
		`"operation_date": null,`,
		`"operation_date": "27/11/2026 15:42",`,
		`"operation_date": "2026-11-27 15:42:10",`,
		`"operation_date": 1795790530,`,
		`"operation_date": {"date": "2026-11-27"},`,
	} {
		out := renderJSON(t, `{"barcode": "POS-1", `+field+` "items": [], "total": "0.00"}`)
		mustContain(t, out, "Date: 29/11/2026 09:05")
	}
}

func TestHeaderLinesPresentAndAbsent(t *testing.T) {
	full := renderJSON(t, `{"barcode": "POS-2", "original_barcode": "POS-1", "cashier_name": "Camille", "customer_name": "Jeanne Exemple", "items": [], "total": "0.00"}`)
	if !strings.Contains(full, "Ticket: POS-2\nTicket d'origine: POS-1\nCaissier: Camille\nClient: Jeanne Exemple\n\nARTICLE") {
		t.Errorf("header lines:\n%s", full)
	}
	none := renderJSON(t, `{"barcode": "POS-2", "cashier_name": "", "customer_name": null, "items": [], "total": "0.00"}`)
	if !strings.Contains(none, "Ticket: POS-2\n\nARTICLE") {
		t.Errorf("header without optional lines:\n%s", none)
	}
	mustNotContain(t, none, "Caissier", "Client", "Vendeur", "origine")
}

func TestCustomerIsTheSellerOnBuybackTickets(t *testing.T) {
	for payload, want := range map[string]string{
		`"type": "buyback"`:          "Vendeur: Paul Fictif",
		`"type": "buyback_proposal"`: "Vendeur: Paul Fictif",
		`"is_proposal": true`:        "Vendeur: Paul Fictif",
		`"total_payment": "3.74"`:    "Vendeur: Paul Fictif", // buyback payload that predates "type"
		`"type": "sale"`:             "Client: Paul Fictif",
		`"type": "return"`:           "Client: Paul Fictif",
		`"type": "something_new"`:    "Client: Paul Fictif",
	} {
		mustContain(t, renderJSON(t, `{"barcode": "X-1", `+payload+`, "customer_name": "Paul Fictif", "items": [], "total": "3.40"}`), want)
	}
}

// --- Block 5: subtotal and deductions ---

const oneItem = `"items": [{"name": "Roman fictif", "quantity": 1, "unit_price": "20.00"}]`

func TestSaleWithoutDeductionPrintsNoSubtotal(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "20.00",
		"buyback_items": [], "return_credits": null, "bonus": "0.00"}`)
	mustNotContain(t, out, "Sous-total", "Avoir", "Bonus")
	mustContain(t, out, "                           TOTAL:      20.00 EUR")
}

func TestMemberDiscountIsPrintedWithAMinusSign(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "19.00",
		"discount_label": "Remise adhérent (5%)", "discount_amount": "1.00"}`)
	mustContain(t, out,
		"Sous-total                                 20.00",
		"Remise adherent (5%)                       -1.00",
		"                           TOTAL:      19.00 EUR")
}

func TestMemberDiscountNeedsBothLabelAndAmount(t *testing.T) {
	for _, half := range []string{`"discount_label": "Remise adhérent (5%)"`, `"discount_amount": "1.00"`} {
		out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "20.00", `+half+`}`)
		mustNotContain(t, out, "Remise", "Sous-total", "1.00")
	}
}

func TestBuybackCreditUsedOnASale(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "16.26",
		"buyback_items": [{"name": "Avoir rachat", "barcode": "BUY-20261120-AB12CD34", "amount": "3.74"}]}`)
	mustContain(t, out,
		"Sous-total                                 20.00",
		"Avoir rachat BUY-20261120-AB12CD34         -3.74",
		"                           TOTAL:      16.26 EUR")
}

func TestReturnCreditUsedOnASale(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "6.70",
		"return_credits": [{"name": "Avoir retour sans ticket", "barcode": "POS-20261118-QRSTUVWXYZ", "amount": "13.30"}]}`)
	mustContain(t, out,
		"Sous-total                                 20.00",
		"Avoir retour sans ticket POS-20261118-QRSTUVWXYZ",
		"                                          -13.30",
		"                            TOTAL:      6.70 EUR")
}

func TestCreditLinesDefaultNamesAndEmptyEntries(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "20.00", "total": "15.00",
		"buyback_items": [{"barcode": "BUY-1", "amount": "2.00"}, {"name": "Sans montant", "barcode": "BUY-2"}, null],
		"return_credits": [{"amount": "3.00"}]}`)
	mustContain(t, out,
		"Avoir rachat BUY-1                         -2.00",
		"Avoir retour                               -3.00")
	mustNotContain(t, out, "Sans montant", "BUY-2")
}

func TestDeductionsKeepTheContractOrder(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`,
		"bonus": "0.50", "bonus_label": "Bonus avoir +10 %",
		"return_credits": [{"name": "Avoir retour", "barcode": "POS-0", "amount": "4.00"}, {"name": "Avoir retour", "barcode": "POS-00", "amount": "5.00"}],
		"buyback_items": [{"name": "Avoir rachat", "barcode": "BUY-1", "amount": "2.00"}, {"name": "Avoir rachat", "barcode": "BUY-2", "amount": "3.00"}],
		"discount_amount": "1.00", "discount_label": "Remise adhérent (5%)",
		"subtotal": "20.00", "total": "5.50"}`)
	order := []string{"Sous-total", "Remise adherent", "BUY-1 ", "BUY-2 ", "POS-0 ", "POS-00 ", "Bonus avoir +10 %", "TOTAL:"}
	last := -1
	for _, marker := range order {
		at := strings.Index(out, marker)
		if at <= last {
			t.Fatalf("%q out of order in\n%s", marker, out)
		}
		last = at
	}
}

func TestBonus(t *testing.T) {
	buyback := `{"type": "buyback", "barcode": "BUY-1", ` + oneItem + `, "total": "20.00", "total_payment": "22.00", `
	mustContain(t, renderJSON(t, buyback+`"bonus": "2.00", "bonus_label": "Bonus avoir +10 %"}`),
		"Sous-total                                 20.00",
		"Bonus avoir +10 %                          +2.00",
		"                           TOTAL:      22.00 EUR")
	mustContain(t, renderJSON(t, buyback+`"bonus": "2.00"}`), "Bonus avoir                                +2.00")

	for _, none := range []string{`"bonus": "0.00"`, `"bonus": "0"`, `"bonus": ""`, `"bonus": null`, `"bonus_label": "Bonus avoir +10 %"`} {
		out := renderJSON(t, `{"type": "buyback", "barcode": "BUY-1", `+oneItem+`, "total": "20.00", "total_payment": "20.00", `+none+`}`)
		mustNotContain(t, out, "Bonus", "Sous-total")
		mustContain(t, out, "                           TOTAL:      20.00 EUR")
	}
}

// --- Block 6: total ---

// R2: the agent prints the amounts of the payload and never checks or recomputes them.
func TestAmountsArePrintedAsSentEvenWhenTheyDoNotAddUp(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "subtotal": "999.99", "total": "1.23",
		"discount_label": "Remise", "discount_amount": "500.00",
		"payment_lines": [{"label": "Especes", "amount": "77.00", "amount_given": "5.00", "change_given": "80.00"}]}`)
	mustContain(t, out,
		"Sous-total                                999.99",
		"Remise                                   -500.00",
		"                            TOTAL:      1.23 EUR",
		"Especes                                    77.00",
		"  Recu                                      5.00",
		"  Rendu                                    80.00")
}

func TestTotalPaymentIsTheTotalOfABuyback(t *testing.T) {
	out := renderJSON(t, `{"type": "buyback", "barcode": "BUY-1", `+oneItem+`, "total": "20.00", "total_payment": "22.00", "bonus": "2.00"}`)
	mustContain(t, out, "                           TOTAL:      22.00 EUR")
	without := renderJSON(t, `{"type": "buyback", "barcode": "BUY-1", `+oneItem+`, "total": "20.00"}`)
	mustContain(t, without, "                           TOTAL:      20.00 EUR")
}

func TestPayloadWithoutTotalKeepsTheLegacyComputedTotal(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", "items": [{"name": "Roman fictif", "quantity": 2, "unit_price": "4.50"}]}`)
	mustContain(t, out, "                            TOTAL:      9.00 EUR")
}

func TestPricelessTicketsNeverShowAmounts(t *testing.T) {
	for _, kind := range []string{`"type": "gift"`, `"type": "priceless"`, `"is_gift_receipt": true`, `"is_return_receipt": true`} {
		out := renderJSON(t, `{"barcode": "POS-1", `+kind+`, `+oneItem+`, "subtotal": "20.00", "total": "19.00",
			"discount_label": "Remise", "discount_amount": "1.00", "bonus": "2.00", "total_payment": "21.00",
			"buyback_items": [{"name": "Avoir rachat", "barcode": "BUY-1", "amount": "3.00"}],
			"payments": ["Especes"], "payment_lines": [{"label": "Especes", "amount": "19.00"}],
			"gift_card_barcode": "GC-TEST-00004821", "gift_card_amount": "18.74"}`)
		mustNotContain(t, out, "PRIX", "20.00", "19.00", "TOTAL", "EUR", "Sous-total", "PAIEMENT", "Remise", "Avoir", "Bonus", "Especes", "Carte cadeau ...")
		mustContain(t, out, "Roman fictif                                   1")
	}
}

// --- Block 6 bis: proposal ---

func TestProposalOptions(t *testing.T) {
	out := renderJSON(t, `{"type": "buyback_proposal", "is_proposal": true, "barcode": "BUY-1", `+oneItem+`,
		"total": "20.00", "bonus": "2.00", "total_payment": "22.00", "payments": ["Especes"],
		"payment_lines": [{"label": "Especes", "amount": "20.00"}]}`)
	if !strings.Contains(out, "                           TOTAL:      20.00 EUR\n\nAU CHOIX\n"+
		"En especes ou virement                     20.00\n"+
		"En avoir ou carte cadeau (bonus inclus)    22.00\n\n") {
		t.Errorf("proposal options:\n%s", out)
	}
	mustNotContain(t, out, "PAIEMENT", "Bonus", "Sous-total", "Especes ")
}

func TestProposalWithoutTotalPaymentPrintsTheTotalOnly(t *testing.T) {
	out := renderJSON(t, `{"is_proposal": true, "barcode": "BUY-1", "total": "20.00"}`)
	mustContain(t, out, "                           TOTAL:      20.00 EUR")
	mustNotContain(t, out, "AU CHOIX", "PAIEMENT")
}

// --- Block 7: payments ---

func TestPaymentLinesWithEveryDetail(t *testing.T) {
	out := renderJSON(t, `{"type": "sale", "barcode": "POS-1", `+oneItem+`, "total": "20.00", "payments": ["Carte cadeau", "Espèces", "Virement"],
		"payment_lines": [
			{"method": "gift_card", "label": "Carte cadeau", "amount": "5.00", "gift_card_last4": "4821", "gift_card_balance": "15.00"},
			{"method": "cash", "label": "Espèces", "amount": "10.00", "amount_given": "20.00", "change_given": "10.00"},
			{"method": "cash", "label": "Espèces", "amount": "2.00", "amount_given": "2.00", "change_given": "0.00"},
			{"method": "transfer", "label": "Virement", "amount": "3.00", "reference": "RACHAT-0001"}
		]}`)
	want := "                           TOTAL:      20.00 EUR\n\nPAIEMENT\n" +
		"Carte cadeau ...4821                        5.00\n" +
		"  Solde restant                            15.00\n" +
		"Especes                                    10.00\n" +
		"  Recu                                     20.00\n" +
		"  Rendu                                    10.00\n" +
		"Especes                                     2.00\n" +
		"  Recu                                      2.00\n" +
		"Virement                                    3.00\n" +
		"  Ref. RACHAT-0001\n\n" +
		"             Merci de votre visite!\n"
	if !strings.Contains(out, want) {
		t.Errorf("payment block:\n%s", out)
	}
	mustNotContain(t, out, "PAIEMENT:", "gift_card", "cash", "transfer")
}

func TestPaymentLineWithoutDetailsPrintsOneLine(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", `+oneItem+`, "total": "20.00",
		"payment_lines": [{"method": "card", "label": "Carte bancaire", "amount": "20.00"}, {}, null]}`)
	if !strings.Contains(out, "PAIEMENT\nCarte bancaire                             20.00\n\n             Merci") {
		t.Errorf("payment block:\n%s", out)
	}
	mustNotContain(t, out, "Recu", "Rendu", "Solde", "Ref.")
}

func TestPaymentHeadingIsBoldAndLeftAligned(t *testing.T) {
	raw := renderPayload(t, []byte(`{"barcode": "POS-1", "total": "1.00", "payment_lines": [{"label": "Especes", "amount": "1.00"}]}`))
	if !bytes.Contains(raw, []byte("\x1ba\x00\x1bE\x01PAIEMENT\n\x1bE\x00Especes")) {
		t.Errorf("payment heading: %s", escape(raw))
	}
}

func TestWithoutPaymentLinesTheLegacyPaymentLineIsPrinted(t *testing.T) {
	for _, lines := range []string{``, `"payment_lines": [],`, `"payment_lines": null,`} {
		out := renderJSON(t, `{"barcode": "POS-1", `+lines+` "total": "20.00", "payments": ["Carte bancaire", "Espèces"]}`)
		mustContain(t, out, "       PAIEMENT: Carte bancaire, Especes")
	}
}

func TestPaymentLinesReplaceTheLegacyPaymentLineAndGiftCardFallback(t *testing.T) {
	out := renderJSON(t, `{"type": "buyback", "barcode": "BUY-1", "total": "20.00", "payments": ["Bon d'achat"],
		"gift_card_barcode": "GC-TEST-00009999", "gift_card_amount": "40.00",
		"payment_lines": [{"label": "Carte cadeau", "amount": "20.00", "gift_card_last4": "4821", "gift_card_balance": "38.00"}]}`)
	mustContain(t, out, "Carte cadeau ...4821                       20.00", "  Nouveau solde                            38.00")
	mustNotContain(t, out, "PAIEMENT:", "Bon d'achat", "9999", "40.00")
}

func TestGiftCardFallbackOfABuybackWithoutPaymentLines(t *testing.T) {
	out := renderJSON(t, `{"barcode": "BUY-1", "total": "3.40", "total_payment": "3.74", "payments": ["Bon d'achat"],
		"gift_card_barcode": "GC-TEST-00004821", "gift_card_amount": "18.74"}`)
	if !strings.Contains(out, "             PAIEMENT: Bon d'achat\nCarte cadeau ...4821\n  Nouveau solde                            18.74\n\n             Merci") {
		t.Errorf("gift card fallback:\n%s", out)
	}
	short := renderJSON(t, `{"barcode": "BUY-1", "total": "3.40", "gift_card_barcode": "G1"}`)
	mustContain(t, short, "Carte cadeau ...G1")
	mustNotContain(t, short, "Nouveau solde")
}

func TestBalanceLabelDependsOnTheTicket(t *testing.T) {
	line := `"payment_lines": [{"label": "Carte cadeau", "amount": "5.00", "gift_card_last4": "4821", "gift_card_balance": "28.30"}]`
	for kind, want := range map[string]string{
		`"type": "sale"`:    "  Solde restant                            28.30",
		`"barcode": "X"`:    "  Solde restant                            28.30",
		`"type": "buyback"`: "  Nouveau solde                            28.30",
		`"type": "return"`:  "  Nouveau solde                            28.30",
	} {
		mustContain(t, renderJSON(t, `{`+kind+`, "total": "5.00", `+line+`}`), want)
	}
}

// --- Return ticket ---

func TestReturnTicket(t *testing.T) {
	out := renderJSON(t, `{"type": "return", "title": "RETOUR", "barcode": "POS-2", "original_barcode": "POS-1", `+oneItem+`,
		"total": "20.00", "payments": ["Carte cadeau"],
		"payment_lines": [{"method": "gift_card", "label": "Carte cadeau", "amount": "20.00", "gift_card_last4": "4821", "gift_card_balance": "28.30"}]}`)
	if !strings.Contains(out, "                          TOTAL RENDU: 20.00 EUR\n\nCOMPENSATION\n"+
		"Carte cadeau ...4821                       20.00\n"+
		"  Nouveau solde                            28.30\n\n") {
		t.Errorf("return ticket:\n%s", out)
	}
	mustContain(t, out, "                     RETOUR", "Ticket d'origine: POS-1")
	mustNotContain(t, out, "Sous-total", "PAIEMENT", "TICKET DE RETOUR")
}

func TestReturnWithoutOriginalTicket(t *testing.T) {
	out := renderJSON(t, `{"type": "return", "title": "RETOUR", "barcode": "POS-2", `+oneItem+`, "total": "20.00",
		"payment_lines": [{"method": "cash", "label": "Espèces", "amount": "20.00"}]}`)
	mustNotContain(t, out, "origine")
	mustContain(t, out, "COMPENSATION", "Especes                                    20.00")
}

// --- Layout helpers ---

func TestLRPutsTheAmountOnTheNextLineWhenItDoesNotFit(t *testing.T) {
	if got := lr("Sous-total", "41.00"); got != "Sous-total"+strings.Repeat(" ", 33)+"41.00" {
		t.Errorf("lr = %q", got)
	}
	exact := strings.Repeat("a", 42)
	if got := lr(exact, "41.00"); got != exact+" 41.00" {
		t.Errorf("exact fit = %q", got)
	}
	long := strings.Repeat("a", 60)
	if got := lr(long, "41.00"); got != strings.Repeat("a", 48)+"\n"+strings.Repeat(" ", 43)+"41.00" {
		t.Errorf("overflow = %q", got)
	}
}

// Accents are removed before measuring, and names are cut on characters, not bytes.
func TestAccentedNamesKeepTheColumnsAligned(t *testing.T) {
	out := renderJSON(t, `{"barcode": "POS-1", "total": "32.00", "items": [
		{"name": "Été à la mer", "quantity": 1, "unit_price": "14.00"},
		{"name": "Éééééééééééééééééééééééé", "quantity": 1, "unit_price": "18.00"}]}`)
	mustContain(t, out,
		"Ete a la mer             1          14.00",
		"Eeeeeeeeeeeeeeeeeeeeee   1          18.00")
}
