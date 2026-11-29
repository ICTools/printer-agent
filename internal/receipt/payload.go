package receipt

import (
	"time"

	"print-agent/internal/api"
)

// FromPayload maps a receipt job payload to the ticket to print. now is the agent clock,
// printed as the ticket date.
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
	}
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
