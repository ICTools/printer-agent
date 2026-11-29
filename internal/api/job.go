package api

import (
	"bytes"
	"encoding/json"
	"time"
)

// JobType represents the type of print job.
type JobType string

const (
	JobTypeReceipt      JobType = "receipt"
	JobTypeLabel        JobType = "label"
	JobTypeStickerImage JobType = "sticker_image"
	JobTypeOpenDrawer   JobType = "open_drawer"
)

// JobPrinter contains printer info associated with a job.
type JobPrinter struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// Job represents a print job fetched from the remote API.
type Job struct {
	ID         string          `json:"job_id"`
	LeaseID    string          `json:"lease_id"`
	LeaseUntil string          `json:"lease_until"`
	Type       JobType         `json:"type"`
	Payload    json.RawMessage `json:"payload"`
	RetryCount int             `json:"retry_count"`
	Printer    JobPrinter      `json:"printer"`
	CreatedAt  time.Time       `json:"created_at,omitempty"`
}

// PrinterCode returns the printer code for this job.
func (j *Job) PrinterCode() string {
	return j.Printer.Code
}

// NextJobResponse is the response from GET /jobs/next.
type NextJobResponse struct {
	Success bool `json:"success"`
	Data    *Job `json:"data"` // nil if no job available
}

// FetchNextJobParams contains optional parameters for fetching next job.
type FetchNextJobParams struct {
	Type          string // Filter by job type (receipt, label, sticker_image)
	PrinterCode   string // Filter by specific printer
	LeaseDuration int    // Lease duration in seconds (default 60, min 10, max 300)
}

// ReceiptPayload is the payload for a receipt print job.
//
// Contract: chapitreneuf#1001. Every field is optional. Fields the agent read before #1001
// keep their JSON type for ever (a type mismatch on one of them fails the whole payload and
// the ticket is not printed): payments is a list of strings, amounts are strings,
// items[].quantity is an integer. Fields added by #1001 use the Lenient* types: a wrongly
// typed value is read as "absent" and the rest of the ticket still prints. Unknown keys are
// ignored.
type ReceiptPayload struct {
	// Type selects the ticket variant: "" / "sale", "gift", "priceless", "buyback",
	// "buyback_proposal", "return", "put_aside". An unknown value prints as a sale.
	Type           string        `json:"type,omitempty"`
	StoreAddress1  string        `json:"store_address_1,omitempty"`
	StoreAddress2  string        `json:"store_address_2,omitempty"`
	StorePhone     string        `json:"store_phone,omitempty"`
	StoreVAT       string        `json:"store_vat,omitempty"`
	StoreSocial    string        `json:"store_social,omitempty"`
	StoreWebsite   string        `json:"store_website,omitempty"`
	Barcode        string        `json:"barcode,omitempty"`
	Items          []ReceiptItem `json:"items"`
	Payments       []string      `json:"payments,omitempty"`
	Subtotal       string        `json:"subtotal,omitempty"`
	Total          string        `json:"total,omitempty"`
	DiscountLabel  string        `json:"discount_label,omitempty"`
	DiscountAmount string        `json:"discount_amount,omitempty"`
	// BarcodeSymbology is how Barcode is printed: "CODE128" (chapitreneuf #874). Servers
	// that predate the field omit it, and the agent then prints CODE128 as well.
	BarcodeSymbology string `json:"barcode_symbology,omitempty"`
	// IsGiftReceipt / IsReturnReceipt: gift slip or priceless copy, printed without any price or total.
	IsGiftReceipt   bool `json:"is_gift_receipt,omitempty"`
	IsReturnReceipt bool `json:"is_return_receipt,omitempty"`

	// --- chapitreneuf#1001 ---

	// Title is printed as is, centered and bold ("RACHAT LIVRES", "RETOUR", ...).
	Title LenientString `json:"title,omitempty"`
	// IsDuplicate marks a reprint: a DUPLICATA line under the title.
	IsDuplicate LenientBool `json:"is_duplicate,omitempty"`
	// IsProposal: buyback proposal (same as type "buyback_proposal").
	IsProposal LenientBool `json:"is_proposal,omitempty"`
	// OperationDate is the date of the sale / return / buyback, RFC 3339 with offset. It is
	// printed as the wall clock time it carries. Absent or unparsable: the agent clock.
	OperationDate   LenientString `json:"operation_date,omitempty"`
	OriginalBarcode LenientString `json:"original_barcode,omitempty"`
	CashierName     LenientString `json:"cashier_name,omitempty"`
	// CustomerName is the customer, or the seller on buyback tickets.
	CustomerName LenientString `json:"customer_name,omitempty"`
	// BuybackItems / ReturnCredits: credits deducted from a sale, amounts sent positive.
	BuybackItems  CreditLines `json:"buyback_items,omitempty"`
	ReturnCredits CreditLines `json:"return_credits,omitempty"`
	// Bonus is added on a buyback paid as store credit; BonusLabel is its label.
	Bonus      LenientString `json:"bonus,omitempty"`
	BonusLabel LenientString `json:"bonus_label,omitempty"`
	// TotalPayment is the amount actually paid on a buyback (bonus included), or the
	// store-credit option of a proposal.
	TotalPayment LenientString `json:"total_payment,omitempty"`
	// PaymentLines details the payments. Payments (labels only) is still sent for agents
	// that predate #1001 and is only printed when PaymentLines is empty.
	PaymentLines PaymentLines `json:"payment_lines,omitempty"`
	// GiftCardBarcode / GiftCardAmount: gift card credited by a buyback and its balance
	// after the credit (payloads without payment_lines).
	GiftCardBarcode LenientString `json:"gift_card_barcode,omitempty"`
	GiftCardAmount  LenientString `json:"gift_card_amount,omitempty"`
	// VatLines is the VAT breakdown of the sale, one entry per rate, computed by the
	// application. VatMarginMention is the margin scheme mention, printed as received.
	VatLines         VatLines      `json:"vat_lines,omitempty"`
	VatMarginMention LenientString `json:"vat_margin_mention,omitempty"`
}

// VatLine is an entry of vat_lines: a rate in percent ("6.00"), the base excluding VAT and
// the VAT amount. The three are printed as sent.
type VatLine struct {
	Rate LenientString `json:"rate,omitempty"`
	Base LenientString `json:"base,omitempty"`
	Vat  LenientString `json:"vat,omitempty"`
}

// CreditLine is an entry of buyback_items / return_credits.
type CreditLine struct {
	Name    LenientString `json:"name,omitempty"`
	Barcode LenientString `json:"barcode,omitempty"`
	Amount  LenientString `json:"amount,omitempty"`
}

// PaymentLine is an entry of payment_lines.
type PaymentLine struct {
	Method          LenientString `json:"method,omitempty"` // reserved, not printed
	Label           LenientString `json:"label,omitempty"`
	Amount          LenientString `json:"amount,omitempty"`
	AmountGiven     LenientString `json:"amount_given,omitempty"`
	ChangeGiven     LenientString `json:"change_given,omitempty"`
	GiftCardLast4   LenientString `json:"gift_card_last4,omitempty"`
	GiftCardBalance LenientString `json:"gift_card_balance,omitempty"`
	Reference       LenientString `json:"reference,omitempty"`
}

// LenientString reads a JSON string. A JSON number is kept as the literal that was sent
// (an amount sent as 12.5 prints "12.5": the agent never reformats an amount). Anything
// else (null, boolean, object, array) reads as "". It never fails the payload.
type LenientString string

func (s *LenientString) UnmarshalJSON(b []byte) error {
	*s = ""
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return nil
	}
	switch c := b[0]; {
	case c == '"':
		var v string
		if err := json.Unmarshal(b, &v); err == nil {
			*s = LenientString(v)
		}
	case c == '-' || (c >= '0' && c <= '9'):
		*s = LenientString(b)
	}
	return nil
}

// LenientBool is true only for the JSON boolean true. It never fails the payload.
type LenientBool bool

func (v *LenientBool) UnmarshalJSON(b []byte) error {
	*v = LenientBool(string(bytes.TrimSpace(b)) == "true")
	return nil
}

// CreditLines reads an array of objects; a value that is not an array reads as empty and
// an entry that is not an object is skipped. It never fails the payload.
type CreditLines []CreditLine

func (l *CreditLines) UnmarshalJSON(b []byte) error {
	*l = lenientList[CreditLine](b)
	return nil
}

// PaymentLines reads an array of objects, with the same tolerance as CreditLines.
type PaymentLines []PaymentLine

func (l *PaymentLines) UnmarshalJSON(b []byte) error {
	*l = lenientList[PaymentLine](b)
	return nil
}

// VatLines reads an array of objects, with the same tolerance as CreditLines.
type VatLines []VatLine

func (l *VatLines) UnmarshalJSON(b []byte) error {
	*l = lenientList[VatLine](b)
	return nil
}

func lenientList[T any](b []byte) []T {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil
	}
	var out []T
	for _, entry := range raw {
		if e := bytes.TrimSpace(entry); len(e) == 0 || e[0] != '{' {
			continue
		}
		var v T
		if err := json.Unmarshal(entry, &v); err != nil {
			continue
		}
		out = append(out, v)
	}
	return out
}

// PutAsidePayload is the payload for a "put aside" ticket.
type PutAsidePayload struct {
	Type           string `json:"type"`                      // should be "put_aside"
	CustomerName   string `json:"customer_name"`             // Client name
	CustomerPhone  string `json:"customer_phone,omitempty"`  // Client phone (optional)
	ProductName    string `json:"product_name"`              // Product description
	ProductBarcode string `json:"product_barcode,omitempty"` // Product barcode (optional)
	Quantity       int    `json:"quantity,omitempty"`        // Quantity (default 1)
	OrderID        string `json:"order_id,omitempty"`        // Order ID
	OrderBarcode   string `json:"order_barcode"`             // Order reference (e.g. CMD-2024-001234)
	OrderDate      string `json:"order_date"`                // Order date (e.g. 15/01/2024)
}

// ReceiptItem is a line item on a receipt.
type ReceiptItem struct {
	Name              string `json:"name"`
	Quantity          int    `json:"quantity"`
	UnitPrice         string `json:"unit_price"`
	DiscountPercent   string `json:"discount_percent,omitempty"`
	OriginalUnitPrice string `json:"original_unit_price,omitempty"`
}

// LabelPayload is the payload for a label print job.
type LabelPayload struct {
	Name      string `json:"name"`
	PriceText string `json:"price_text"`
	Barcode   string `json:"barcode"`
	Footer    string `json:"footer,omitempty"`
}

// StickerImagePayload is the payload for a sticker image print job.
type StickerImagePayload struct {
	ImageURL  string `json:"image_url,omitempty"`
	ImageData string `json:"image_data,omitempty"` // base64 encoded
}

// OpenDrawerPayload is the payload for an open drawer job (usually empty).
type OpenDrawerPayload struct{}

// ParseReceiptPayload parses the job payload as a ReceiptPayload.
func (j *Job) ParseReceiptPayload() (*ReceiptPayload, error) {
	var p ReceiptPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParseLabelPayload parses the job payload as a LabelPayload.
func (j *Job) ParseLabelPayload() (*LabelPayload, error) {
	var p LabelPayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParseStickerImagePayload parses the job payload as a StickerImagePayload.
func (j *Job) ParseStickerImagePayload() (*StickerImagePayload, error) {
	var p StickerImagePayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ParsePutAsidePayload parses the job payload as a PutAsidePayload.
func (j *Job) ParsePutAsidePayload() (*PutAsidePayload, error) {
	var p PutAsidePayload
	if err := json.Unmarshal(j.Payload, &p); err != nil {
		return nil, err
	}
	// Default quantity to 1 if not specified
	if p.Quantity <= 0 {
		p.Quantity = 1
	}
	return &p, nil
}
