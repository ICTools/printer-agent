package api

import (
	"encoding/json"
	"reflect"
	"testing"
)

// chapitreneuf #874: contract fields of the receipt payload.
func TestParseReceiptPayloadReadsBarcodeContract(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{
		"barcode": "POS-20261106-ABCDEFGHJK",
		"barcode_symbology": "CODE128",
		"is_gift_receipt": true,
		"items": [{"name": "Roman fictif", "quantity": 1}]
	}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	if p.Barcode != "POS-20261106-ABCDEFGHJK" || p.BarcodeSymbology != "CODE128" {
		t.Fatalf("barcode contract not parsed: %+v", p)
	}
	if !p.IsGiftReceipt || p.IsReturnReceipt {
		t.Fatalf("flags not parsed: %+v", p)
	}
}

// A server that predates #874 sends neither barcode_symbology nor the flags.
func TestParseReceiptPayloadFromOlderServer(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{"barcode": "POS-20260310-ABCD1234", "items": [], "total": "0.00"}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	if p.BarcodeSymbology != "" || p.IsGiftReceipt || p.IsReturnReceipt {
		t.Fatalf("unexpected defaults: %+v", p)
	}
}

func TestParseReceiptPayloadReturnFlag(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{"barcode": "POS-20261106-ABCDEFGHJK", "is_return_receipt": true, "items": []}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	if !p.IsReturnReceipt {
		t.Fatal("is_return_receipt not parsed")
	}
}

// chapitreneuf#1001: every field of the consistent-ticket contract.
func TestParseReceiptPayloadReadsTheConsistentTicketContract(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{
		"type": "buyback", "title": "RACHAT LIVRES", "is_duplicate": true, "is_proposal": true,
		"operation_date": "2026-11-20T11:05:00+01:00", "original_barcode": "POS-1",
		"cashier_name": "Camille", "customer_name": "Paul Fictif",
		"buyback_items": [{"name": "Avoir rachat", "barcode": "BUY-1", "amount": "3.74"}],
		"return_credits": [{"name": "Avoir retour", "barcode": "POS-0", "amount": "13.30"}],
		"bonus": "0.34", "bonus_label": "Bonus avoir +10 %", "total_payment": "3.74",
		"payments": ["Carte cadeau"],
		"payment_lines": [{"method": "gift_card", "label": "Carte cadeau", "amount": "3.74", "amount_given": "5.00",
			"change_given": "1.26", "gift_card_last4": "4821", "gift_card_balance": "18.74", "reference": "REF-1"}],
		"gift_card_barcode": "GC-TEST-00004821", "gift_card_amount": "18.74"
	}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	want := ReceiptPayload{
		Type: "buyback", Title: "RACHAT LIVRES", IsDuplicate: true, IsProposal: true,
		OperationDate: "2026-11-20T11:05:00+01:00", OriginalBarcode: "POS-1",
		CashierName: "Camille", CustomerName: "Paul Fictif",
		BuybackItems:  CreditLines{{Name: "Avoir rachat", Barcode: "BUY-1", Amount: "3.74"}},
		ReturnCredits: CreditLines{{Name: "Avoir retour", Barcode: "POS-0", Amount: "13.30"}},
		Bonus:         "0.34", BonusLabel: "Bonus avoir +10 %", TotalPayment: "3.74",
		Payments: []string{"Carte cadeau"},
		PaymentLines: PaymentLines{{Method: "gift_card", Label: "Carte cadeau", Amount: "3.74", AmountGiven: "5.00",
			ChangeGiven: "1.26", GiftCardLast4: "4821", GiftCardBalance: "18.74", Reference: "REF-1"}},
		GiftCardBarcode: "GC-TEST-00004821", GiftCardAmount: "18.74",
	}
	if !reflect.DeepEqual(*p, want) {
		t.Fatalf("got  %+v\nwant %+v", *p, want)
	}
}

// Unknown keys are ignored whatever their type.
func TestParseReceiptPayloadIgnoresUnknownFields(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{
		"barcode": "POS-1", "items": [], "total": "1.00",
		"item_count": 2, "customer_name_size": "quadruple", "paper_feed_lines": 50,
		"some_future_field": {"nested": [1, 2, {"x": null}]}
	}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	if p.Barcode != "POS-1" || p.Total != "1.00" {
		t.Fatalf("known fields lost: %+v", p)
	}
}

func TestParseReceiptPayloadReadsTheVatBlock(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{
		"barcode": "POS-1", "items": [], "total": "1.00",
		"vat_lines": [{"rate": "6.00", "base": "20.67", "vat": "1.24"}, {"rate": "21.00", "base": "4.13", "vat": "0.87"}],
		"vat_margin_mention": "Texte fourni par l'application"
	}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	want := VatLines{{Rate: "6.00", Base: "20.67", Vat: "1.24"}, {Rate: "21.00", Base: "4.13", Vat: "0.87"}}
	if !reflect.DeepEqual(p.VatLines, want) {
		t.Errorf("vat_lines = %+v, want %+v", p.VatLines, want)
	}
	if p.VatMarginMention != "Texte fourni par l'application" {
		t.Errorf("vat_margin_mention = %q", p.VatMarginMention)
	}
}

// A wrongly typed VAT field reads as absent and never fails the payload.
func TestParseReceiptPayloadToleratesAWronglyTypedVatBlock(t *testing.T) {
	for name, fields := range map[string]string{
		"null":             `"vat_lines": null, "vat_margin_mention": null`,
		"empty":            `"vat_lines": [], "vat_margin_mention": ""`,
		"string / array":   `"vat_lines": "6.00", "vat_margin_mention": ["x"]`,
		"object / object":  `"vat_lines": {"rate": "6.00", "base": "1.00", "vat": "0.06"}, "vat_margin_mention": {"text": "x"}`,
		"number / boolean": `"vat_lines": 6, "vat_margin_mention": true`,
		"boolean / empty":  `"vat_lines": false, "vat_margin_mention": []`,
	} {
		job := Job{Payload: json.RawMessage(`{"barcode": "POS-1", "items": [], "total": "1.00", ` + fields + `}`)}
		p, err := job.ParseReceiptPayload()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(p.VatLines) != 0 || p.VatMarginMention != "" || p.Total != "1.00" {
			t.Errorf("%s: read as %+v / %q", name, p.VatLines, p.VatMarginMention)
		}
	}

	// Entries that are not objects are skipped, wrongly typed values of an entry read as "",
	// a JSON number is kept as the literal that was sent.
	job := Job{Payload: json.RawMessage(`{"barcode": "POS-1", "items": [], "vat_margin_mention": 12,
		"vat_lines": ["6.00", 7, null, [], {"rate": 6, "base": 20.5, "vat": "1.23"}, {"rate": ["21"], "base": {}, "vat": true}]}`)}
	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatal(err)
	}
	want := VatLines{{Rate: "6", Base: "20.5", Vat: "1.23"}, {}}
	if !reflect.DeepEqual(p.VatLines, want) || p.VatMarginMention != "12" {
		t.Errorf("vat_lines = %+v, mention = %q", p.VatLines, p.VatMarginMention)
	}
}

// A #1001 field with the wrong JSON type reads as absent: the ticket still prints.
func TestParseReceiptPayloadToleratesWronglyTypedNewFields(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{
		"barcode": "POS-1", "items": [], "total": "1.00",
		"title": ["RETOUR"], "is_duplicate": "1", "is_proposal": 1,
		"operation_date": {"date": "2026-11-27"}, "original_barcode": true,
		"cashier_name": 42, "customer_name": null,
		"buyback_items": "none", "return_credits": {"name": "Avoir retour"},
		"bonus": 0.34, "bonus_label": false, "total_payment": -3,
		"payment_lines": [
			"Carte bancaire",
			{"label": "Especes", "amount": 12.5, "amount_given": null, "change_given": [], "reference": {}},
			7,
			{"label": ["x"], "amount": "1.00"}
		],
		"gift_card_barcode": [], "gift_card_amount": {}
	}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil {
		t.Fatalf("a wrongly typed optional field must not fail the payload: %v", err)
	}
	if p.Title != "" || p.IsDuplicate || p.IsProposal || p.OperationDate != "" || p.OriginalBarcode != "" || p.CustomerName != "" {
		t.Errorf("wrongly typed fields must read as absent: %+v", p)
	}
	if p.BuybackItems != nil || p.ReturnCredits != nil || p.GiftCardBarcode != "" || p.GiftCardAmount != "" || p.BonusLabel != "" {
		t.Errorf("wrongly typed fields must read as absent: %+v", p)
	}
	// A JSON number is kept as the literal that was sent, never reformatted.
	if p.CashierName != "42" || p.Bonus != "0.34" || p.TotalPayment != "-3" {
		t.Errorf("numbers: %+v", p)
	}
	want := PaymentLines{{Label: "Especes", Amount: "12.5"}, {Amount: "1.00"}}
	if !reflect.DeepEqual(p.PaymentLines, want) {
		t.Errorf("payment_lines = %+v, want %+v", p.PaymentLines, want)
	}
}

// Documented limit: a field the agent read before #1001 keeps a strict JSON type. Changing
// it on the server side makes the whole payload unreadable and the ticket is not printed,
// which is why the payment details live in payment_lines and payments stays a list of strings.
func TestParseReceiptPayloadRejectsATypeChangeOfALegacyField(t *testing.T) {
	for name, payload := range map[string]string{
		"payments as objects": `{"barcode": "POS-1", "payments": [{"label": "Especes", "amount": "1.00"}]}`,
		"total as number":     `{"barcode": "POS-1", "total": 12.5}`,
		"quantity as string":  `{"barcode": "POS-1", "items": [{"name": "Roman fictif", "quantity": "1"}]}`,
		"flag as integer":     `{"barcode": "POS-1", "is_gift_receipt": 1}`,
	} {
		job := Job{Payload: json.RawMessage(payload)}
		if _, err := job.ParseReceiptPayload(); err == nil {
			t.Errorf("%s: expected a parse error", name)
		}
	}
}

// A put-aside payload is first read as a receipt payload (to get its type): its own fields,
// null included, must not break that first read.
func TestPutAsidePayloadStillParsesAsAReceiptPayload(t *testing.T) {
	job := Job{Payload: json.RawMessage(`{"type": "put_aside", "customer_name": "Jeanne Exemple", "customer_phone": null,
		"product_name": "Roman fictif", "product_barcode": null, "quantity": 2, "order_barcode": "POS-1", "order_date": "18/11/2026"}`)}

	p, err := job.ParseReceiptPayload()
	if err != nil || p.Type != "put_aside" {
		t.Fatalf("type = %q, err = %v", p.Type, err)
	}
	pa, err := job.ParsePutAsidePayload()
	if err != nil || pa.CustomerName != "Jeanne Exemple" || pa.Quantity != 2 {
		t.Fatalf("put aside = %+v, err = %v", pa, err)
	}
}

func TestReceiptPayloadMarshalsWithoutTheEmptyNewFields(t *testing.T) {
	out, err := json.Marshal(ReceiptPayload{Barcode: "POS-1"})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"barcode":"POS-1","items":null}` {
		t.Fatalf("marshal = %s", out)
	}
}
