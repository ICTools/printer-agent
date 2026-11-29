package receipt

import (
	"time"

	"print-agent/internal/api"
)

// FromPayload maps a receipt job payload to the ticket to print. now is the agent clock:
// it is printed as the ticket date only when the payload carries no operation_date.
func FromPayload(p *api.ReceiptPayload, now time.Time) Receipt {
	items := make([]ReceiptItem, len(p.Items))
	for i, item := range p.Items {
		items[i] = ReceiptItem{
			Name:              item.Name,
			Quantity:          item.Quantity,
			UnitPrice:         item.UnitPrice,
			DiscountPercent:   item.DiscountPercent,
			OriginalUnitPrice: item.OriginalUnitPrice,
		}
	}

	return Receipt{
		StoreAddress1:  p.StoreAddress1,
		StoreAddress2:  p.StoreAddress2,
		StorePhone:     p.StorePhone,
		StoreVAT:       p.StoreVAT,
		StoreSocial:    p.StoreSocial,
		StoreWebsite:   p.StoreWebsite,
		Barcode:        p.Barcode,
		Items:          items,
		Payments:       p.Payments,
		CreatedAt:      now,
		Subtotal:       p.Subtotal,
		Total:          p.Total,
		DiscountLabel:  p.DiscountLabel,
		DiscountAmount: p.DiscountAmount,
		// chapitreneuf #874: CODE128 sale barcode, gift/return slips without prices.
		BarcodeSymbology: p.BarcodeSymbology,
		IsGiftReceipt:    p.IsGiftReceipt,
		IsReturnReceipt:  p.IsReturnReceipt,

		// chapitreneuf#1001
		Type:            p.Type,
		Title:           string(p.Title),
		IsDuplicate:     bool(p.IsDuplicate),
		IsProposal:      bool(p.IsProposal),
		OperationDate:   string(p.OperationDate),
		OriginalBarcode: string(p.OriginalBarcode),
		CashierName:     string(p.CashierName),
		CustomerName:    string(p.CustomerName),
		BuybackItems:    credits(p.BuybackItems),
		ReturnCredits:   credits(p.ReturnCredits),
		Bonus:           string(p.Bonus),
		BonusLabel:      string(p.BonusLabel),
		TotalPayment:    string(p.TotalPayment),
		PaymentLines:    paymentLines(p.PaymentLines),
		GiftCardBarcode: string(p.GiftCardBarcode),
		GiftCardAmount:  string(p.GiftCardAmount),

		VatLines:         vatLines(p.VatLines),
		VatMarginMention: string(p.VatMarginMention),
	}
}

func vatLines(in api.VatLines) []VatLine {
	out := make([]VatLine, len(in))
	for i, l := range in {
		out[i] = VatLine{Rate: string(l.Rate), Base: string(l.Base), Vat: string(l.Vat)}
	}
	return out
}

func credits(in api.CreditLines) []CreditLine {
	out := make([]CreditLine, len(in))
	for i, c := range in {
		out[i] = CreditLine{Name: string(c.Name), Barcode: string(c.Barcode), Amount: string(c.Amount)}
	}
	return out
}

func paymentLines(in api.PaymentLines) []PaymentLine {
	out := make([]PaymentLine, len(in))
	for i, l := range in {
		out[i] = PaymentLine{
			Label:           string(l.Label),
			Amount:          string(l.Amount),
			AmountGiven:     string(l.AmountGiven),
			ChangeGiven:     string(l.ChangeGiven),
			GiftCardLast4:   string(l.GiftCardLast4),
			GiftCardBalance: string(l.GiftCardBalance),
			Reference:       string(l.Reference),
		}
	}
	return out
}

// PutAsideFromPayload maps a "put_aside" job payload to the ticket to print.
func PutAsideFromPayload(p *api.PutAsidePayload) PutAside {
	return PutAside{
		CustomerName:   p.CustomerName,
		CustomerPhone:  p.CustomerPhone,
		ProductName:    p.ProductName,
		ProductBarcode: p.ProductBarcode,
		Quantity:       p.Quantity,
		OrderBarcode:   p.OrderBarcode,
		OrderDate:      p.OrderDate,
	}
}
