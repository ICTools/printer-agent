package receipt

import (
	"strings"
	"time"
	"unicode/utf8"
)

// maxFieldRunes bounds every text taken from a payload.
const maxFieldRunes = 200

// variant is the ticket layout, resolved from the payload "type" and flags
// (chapitreneuf#1001, in this order: priceless, proposal, return, buyback, sale).
type variant int

const (
	variantSale variant = iota
	variantPriceless
	variantProposal
	variantReturn
	variantBuyback
)

func (r Receipt) variant() variant {
	switch {
	case r.IsGiftReceipt || r.IsReturnReceipt || r.Type == "gift" || r.Type == "priceless":
		return variantPriceless
	case r.Type == "buyback_proposal" || r.IsProposal:
		return variantProposal
	case r.Type == "return":
		return variantReturn
	case r.Type == "buyback":
		return variantBuyback
	case r.Type == "" && r.TotalPayment != "":
		// Buyback payload that predates the "type" field: only buybacks carry total_payment.
		return variantBuyback
	default:
		return variantSale
	}
}

// title is printed centered and bold: the payload title, else the legacy gift / return flags.
func (r Receipt) title() string {
	switch {
	case r.Title != "":
		return r.Title
	case r.IsGiftReceipt:
		return "TICKET CADEAU"
	case r.IsReturnReceipt:
		return "TICKET DE RETOUR"
	default:
		return ""
	}
}

// dateText is the operation date as the wall clock time carried by the payload (no time
// zone conversion), or the agent clock when the payload has no usable date.
func (r Receipt) dateText() string {
	const layout = "02/01/2006 15:04"
	if t, err := time.Parse(time.RFC3339, strings.TrimSpace(r.OperationDate)); err == nil {
		return t.Format(layout)
	}
	return r.CreatedAt.Format(layout)
}

// stripControl makes a payload text safe to send to the printer: control characters
// (ESC, GS, DLE, NUL, DEL, C1...) are removed so a text can never carry an ESC/POS
// command, line breaks and tabs become spaces, and the length is bounded.
func stripControl(s string) string {
	var b strings.Builder
	n := 0
	for _, c := range s {
		if n == maxFieldRunes {
			break
		}
		switch {
		case c == '\n' || c == '\r' || c == '\t':
			c = ' '
		case c < 0x20 || (c >= 0x7f && c <= 0x9f):
			continue
		}
		b.WriteRune(c)
		n++
	}
	return b.String()
}

// clean is stripControl on the text as printed (accents removed), so that measuring and
// truncating work on what the printer receives.
func clean(s string) string {
	return stripControl(removeAccents(s))
}

// sanitized returns the receipt with every payload text cleaned.
func (r Receipt) sanitized() Receipt {
	for _, f := range []*string{
		&r.StoreAddress1, &r.StoreAddress2, &r.StorePhone, &r.StoreVAT, &r.StoreSocial, &r.StoreWebsite,
		&r.Barcode, &r.Subtotal, &r.Total, &r.DiscountLabel, &r.DiscountAmount,
		&r.Title, &r.OperationDate, &r.OriginalBarcode, &r.CashierName, &r.CustomerName,
		&r.Bonus, &r.BonusLabel, &r.TotalPayment, &r.GiftCardBarcode, &r.GiftCardAmount,
		&r.VatMarginMention,
	} {
		*f = clean(*f)
	}

	items := make([]ReceiptItem, len(r.Items))
	for i, it := range r.Items {
		items[i] = ReceiptItem{
			Name:              clean(it.Name),
			Quantity:          it.Quantity,
			UnitPrice:         clean(it.UnitPrice),
			DiscountPercent:   clean(it.DiscountPercent),
			OriginalUnitPrice: clean(it.OriginalUnitPrice),
		}
	}
	r.Items = items

	payments := make([]string, len(r.Payments))
	for i, p := range r.Payments {
		payments[i] = clean(p)
	}
	r.Payments = payments

	r.BuybackItems = cleanCredits(r.BuybackItems)
	r.ReturnCredits = cleanCredits(r.ReturnCredits)

	lines := make([]PaymentLine, len(r.PaymentLines))
	for i, l := range r.PaymentLines {
		lines[i] = PaymentLine{
			Label:           clean(l.Label),
			Amount:          clean(l.Amount),
			AmountGiven:     clean(l.AmountGiven),
			ChangeGiven:     clean(l.ChangeGiven),
			GiftCardLast4:   clean(l.GiftCardLast4),
			GiftCardBalance: clean(l.GiftCardBalance),
			Reference:       clean(l.Reference),
		}
	}
	r.PaymentLines = lines

	vat := make([]VatLine, len(r.VatLines))
	for i, l := range r.VatLines {
		vat[i] = VatLine{Rate: clean(l.Rate), Base: clean(l.Base), Vat: clean(l.Vat)}
	}
	r.VatLines = vat
	return r
}

func cleanCredits(in []CreditLine) []CreditLine {
	out := make([]CreditLine, len(in))
	for i, c := range in {
		out[i] = CreditLine{Name: clean(c.Name), Barcode: clean(c.Barcode), Amount: clean(c.Amount)}
	}
	return out
}

func width(s string) int {
	return utf8.RuneCountInString(s)
}

// truncate keeps the first n characters of s.
func truncate(s string, n int) string {
	if width(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// lastChars keeps the last n characters of s.
func lastChars(s string, n int) string {
	if width(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[len(r)-n:])
}

// lr lays out "left ... right" on the full line width. When both do not fit with a space
// between them, left is printed alone (cut at the line width) and right goes right-aligned
// on the next line: the result then holds two lines.
func lr(left, right string) string {
	right = truncate(right, lineWidth)
	if width(left)+1+width(right) > lineWidth {
		return truncate(left, lineWidth) + "\n" + spaces(lineWidth-width(right)) + right
	}
	return left + spaces(lineWidth-width(left)-width(right)) + right
}

// isZeroAmount is the only test the agent runs on an amount: absent, "0" or "0.00".
// Amounts are never parsed, added or compared (the application computes, the agent prints).
func isZeroAmount(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || s == "0" || s == "0.00"
}

// signed prefixes an amount with its sign, unless the payload already sent one.
func signed(sign, amount string) string {
	if strings.HasPrefix(amount, "-") || strings.HasPrefix(amount, "+") {
		return amount
	}
	return sign + amount
}

// hasDiscount tells whether the member discount line is printed (label and amount both sent).
func (r Receipt) hasDiscount() bool {
	return r.DiscountLabel != "" && r.DiscountAmount != ""
}

// deductionLines are the lines printed between the subtotal and the total, in the fixed
// order of the contract: member discount, buyback credits, return credits, bonus.
func (r Receipt) deductionLines(v variant) []string {
	var lines []string
	if r.hasDiscount() {
		lines = append(lines, lr(r.DiscountLabel, signed("-", r.DiscountAmount)))
	}
	lines = append(lines, creditLines(r.BuybackItems, "Avoir rachat")...)
	lines = append(lines, creditLines(r.ReturnCredits, "Avoir retour")...)
	if v != variantProposal && !isZeroAmount(r.Bonus) {
		label := r.BonusLabel
		if label == "" {
			label = "Bonus avoir"
		}
		lines = append(lines, lr(label, signed("+", r.Bonus)))
	}
	return lines
}

func creditLines(credits []CreditLine, defaultName string) []string {
	var lines []string
	for _, c := range credits {
		if c.Amount == "" {
			continue
		}
		label := c.Name
		if label == "" {
			label = defaultName
		}
		if c.Barcode != "" {
			label += " " + c.Barcode
		}
		lines = append(lines, lr(label, signed("-", c.Amount)))
	}
	return lines
}

// subtotalText is the amount of the "Sous-total" line, "" when there is nothing to print.
func (r Receipt) subtotalText(v variant) string {
	switch {
	case r.Subtotal != "":
		return r.Subtotal
	case v != variantProposal && r.TotalPayment != "" && r.Total != "":
		// Buyback: total is the amount before the bonus, total_payment the amount paid.
		return r.Total
	case r.hasDiscount():
		return computeTotal(r.Items) // payloads that predate "subtotal"
	default:
		return ""
	}
}

// totalText is the amount of the TOTAL line.
func (r Receipt) totalText(v variant) string {
	switch {
	case v != variantProposal && r.TotalPayment != "":
		return r.TotalPayment
	case r.Total != "":
		return r.Total
	default:
		return computeTotal(r.Items) // payloads that predate "total"
	}
}

// paymentBlock renders payment_lines: one line per payment followed by its detail lines.
func (r Receipt) paymentBlock(v variant) []string {
	balanceLabel := "  Solde restant"
	if v == variantBuyback || v == variantReturn {
		balanceLabel = "  Nouveau solde"
	}

	var lines []string
	for _, p := range r.PaymentLines {
		if p.Label == "" && p.Amount == "" {
			continue
		}
		label := p.Label
		if p.GiftCardLast4 != "" {
			label += " ..." + p.GiftCardLast4
		}
		lines = append(lines, lr(label, p.Amount))
		if p.AmountGiven != "" {
			lines = append(lines, lr("  Recu", p.AmountGiven))
		}
		if !isZeroAmount(p.ChangeGiven) {
			lines = append(lines, lr("  Rendu", p.ChangeGiven))
		}
		if p.GiftCardBalance != "" {
			lines = append(lines, lr(balanceLabel, p.GiftCardBalance))
		}
		if p.Reference != "" {
			lines = append(lines, truncate("  Ref. "+p.Reference, lineWidth))
		}
	}
	return lines
}

// giftCardFallback renders gift_card_barcode / gift_card_amount of a buyback payload that
// has no payment_lines: the last 4 characters of the card and its balance after the credit.
func (r Receipt) giftCardFallback() []string {
	if r.GiftCardBarcode == "" {
		return nil
	}
	lines := []string{"Carte cadeau ..." + lastChars(r.GiftCardBarcode, 4)}
	if r.GiftCardAmount != "" {
		lines = append(lines, lr("  Nouveau solde", r.GiftCardAmount))
	}
	return lines
}

// vatBlock renders the VAT block of a sale or a return: one line per entry of vat_lines,
// then the margin scheme mention. Rates, amounts and the mention are printed as received:
// nothing is computed and no wording of the mention lives in the agent. Other tickets
// (buyback, proposal, priceless) never print it.
func (r Receipt) vatBlock(v variant) []string {
	if v != variantSale && v != variantReturn {
		return nil
	}
	var lines []string
	for _, l := range r.VatLines {
		if l.Rate == "" || l.Vat == "" {
			continue
		}
		label := "TVA " + l.Rate
		if !strings.HasSuffix(l.Rate, "%") {
			label += "%"
		}
		if l.Base != "" {
			label += " sur " + l.Base
		}
		lines = append(lines, lr(label, l.Vat))
	}
	return append(lines, wrap(r.VatMarginMention, lineWidth)...)
}

// wrap folds a text on its spaces into lines of at most n characters. A word longer than a
// line is cut. A blank text gives no line.
func wrap(s string, n int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		for width(word) > n {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			lines = append(lines, truncate(word, n))
			word = string([]rune(word)[n:])
		}
		switch {
		case line == "":
			line = word
		case width(line)+1+width(word) <= n:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
