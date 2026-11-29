package receipt

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Printer struct {
	Device   string
	Delay    time.Duration
	LogoPath string
}

type PrinterDevice struct {
	Path        string
	IsAvailable bool
}

type Receipt struct {
	StoreAddress1  string
	StoreAddress2  string
	StorePhone     string
	StoreVAT       string
	StoreSocial    string
	StoreWebsite   string
	Items          []ReceiptItem
	Payments       []string
	Barcode        string
	CreatedAt      time.Time
	Subtotal       string
	Total          string
	DiscountLabel  string
	DiscountAmount string
	// BarcodeSymbology is the payload "barcode_symbology" ("CODE128" or empty: CODE128).
	BarcodeSymbology string
	// IsGiftReceipt / IsReturnReceipt hide every price and the total (chapitreneuf #874).
	IsGiftReceipt   bool
	IsReturnReceipt bool

	// chapitreneuf#1001 payload contract. Every field is optional: an empty field prints
	// nothing. Amounts are printed as sent, the agent never computes with them.
	Type            string // payload "type": "", "sale", "gift", "priceless", "buyback", "buyback_proposal", "return"
	Title           string // printed as is, centered and bold
	IsDuplicate     bool   // reprint: DUPLICATA under the title
	IsProposal      bool   // buyback proposal
	OperationDate   string // RFC 3339; empty or unparsable: CreatedAt is printed
	OriginalBarcode string // return: barcode of the original sale
	CashierName     string
	CustomerName    string // customer, or seller on buyback tickets
	BuybackItems    []CreditLine
	ReturnCredits   []CreditLine
	Bonus           string
	BonusLabel      string
	TotalPayment    string
	PaymentLines    []PaymentLine
	GiftCardBarcode string
	GiftCardAmount  string

	// VAT block (chapitreneuf#1001, block 8), printed only when the payload carries it.
	VatLines         []VatLine
	VatMarginMention string // margin scheme mention: the application provides the wording
}

// VatLine is the VAT of one rate. The application computes the three values.
type VatLine struct {
	Rate string // percent, as sent: "6.00"
	Base string // amount excluding VAT
	Vat  string // VAT amount
}

// CreditLine is a credit deducted from a sale (buyback credit, return credit).
type CreditLine struct {
	Name    string
	Barcode string
	Amount  string // sent positive, printed with a minus sign
}

// PaymentLine is one payment with its amount and details.
type PaymentLine struct {
	Label           string
	Amount          string
	AmountGiven     string // cash received
	ChangeGiven     string // change given back
	GiftCardLast4   string
	GiftCardBalance string // balance of the gift card after the operation
	Reference       string // transfer / cheque reference
}

type ReceiptItem struct {
	Name              string
	Quantity          int
	UnitPrice         string
	DiscountPercent   string
	OriginalUnitPrice string
}

// PutAside represents a "mise de cote" (put aside) ticket for reserved products.
type PutAside struct {
	CustomerName   string
	CustomerPhone  string // optional
	ProductName    string
	ProductBarcode string // optional
	Quantity       int
	OrderBarcode   string // e.g. CMD-2024-001234
	OrderDate      string // e.g. 15/01/2024
}

func NewPrinter(device string) *Printer {
	if device == "" {
		if envDevice := os.Getenv("RECEIPT_PRINTER_DEVICE"); envDevice != "" {
			device = envDevice
		} else if detected, err := AutoDetectPrinter(); err == nil {
			device = detected.Path
		} else {
			device = defaultDevice()
		}
	}

	printer := &Printer{Device: device, Delay: 0}
	if logoPath := os.Getenv("RECEIPT_LOGO_PATH"); logoPath != "" {
		printer.LogoPath = logoPath
	}
	return printer
}

func defaultDevice() string {
	switch runtime.GOOS {
	case "windows":
		return "\\\\.\\COM1"
	case "darwin":
		return "/dev/tty.usbserial"
	default:
		return "/dev/usb/epson_tmt20iii"
	}
}

func DetectPrinters() ([]PrinterDevice, error) {
	candidates := []string{
		"/dev/usb/epson_tmt20iii",
		"/dev/usb/brother_ql800",
	}
	candidates = append(candidates, globDevices("/dev/usb/lp*")...)
	candidates = append(candidates, globDevices("/dev/lp*")...)
	candidates = append(candidates, globDevices("/dev/ttyUSB*")...)
	candidates = append(candidates, globDevices("/dev/ttyACM*")...)

	seen := map[string]bool{}
	var devices []PrinterDevice
	for _, path := range candidates {
		if seen[path] {
			continue
		}
		seen[path] = true
		devices = append(devices, PrinterDevice{
			Path:        path,
			IsAvailable: isDeviceWritable(path),
		})
	}
	return devices, nil
}

func AutoDetectPrinter() (*PrinterDevice, error) {
	devices, _ := DetectPrinters()
	for _, dev := range devices {
		if dev.IsAvailable {
			return &dev, nil
		}
	}
	return nil, fmt.Errorf("aucune imprimante disponible detectee")
}

func (p *Printer) OpenDrawer() error {
	f, err := os.OpenFile(p.Device, os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("impossible d'ouvrir %s: %w", p.Device, err)
	}
	defer f.Close()

	cmd := []byte{0x1b, 0x70, 0x00, 0x19, 0xfa}
	if _, err := f.Write(cmd); err != nil {
		return fmt.Errorf("impossible d'ecrire sur %s: %w", p.Device, err)
	}
	return nil
}

func (p *Printer) PrintReceipt(r Receipt) error {
	f, err := os.OpenFile(p.Device, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Sync()
		_ = f.Close()
	}()

	return p.writeReceipt(f, r)
}

// sleep is replaced in tests so rendering a receipt does not wait for the printer.
var sleep = time.Sleep

// writeReceipt renders the receipt as ESC/POS bytes.
//
// Layout (chapitreneuf#1001), the same blocks in the same order on every ticket, a block
// without data is not printed: store identity, title and DUPLICATA, date / reference /
// cashier / customer, lines, subtotal and deductions, TOTAL, payments, VAT, footer, barcode.
//
// Priceless tickets (gift slip, priceless copy: is_gift_receipt / is_return_receipt,
// chapitreneuf #874) never show a price, a discount, a subtotal, a total or the payments.
// Every receipt ends with the sale barcode (CODE128, see writeSaleBarcode).
//
// Texts from the payload are printed as data: control characters are stripped first
// (see clean), so a name or a label can never carry an ESC/POS command.
func (p *Printer) writeReceipt(w io.Writer, r Receipt) error {
	r = r.sanitized()
	sendLine := func(data string) error {
		data = removeAccents(data)
		_, err := w.Write([]byte(data))
		return err
	}
	sendRaw := func(data []byte) error {
		_, err := w.Write(data)
		return err
	}
	nl := "\n"
	v := r.variant()
	priceless := v == variantPriceless

	if err := sendRaw([]byte{0x1b, '@'}); err != nil {
		return err
	}
	sleep(200 * time.Millisecond)

	if p.LogoPath != "" {
		_ = printImageGraphicsMode(w, p.LogoPath)
		_ = sendRaw([]byte{0x0A})
	}

	if err := sendRaw([]byte{0x1b, 't', 0x13}); err != nil {
		return err
	}
	if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
		return err
	}

	storeAddress1 := clean(getEnvOrDefault("STORE_ADDRESS_LINE1", r.StoreAddress1))
	storeAddress2 := clean(getEnvOrDefault("STORE_ADDRESS_LINE2", r.StoreAddress2))
	storePhone := clean(getEnvOrDefault("STORE_PHONE", r.StorePhone))
	storeVAT := clean(getEnvOrDefault("STORE_VAT_NUMBER", r.StoreVAT))

	if storeAddress1 != "" {
		if err := sendLine(storeAddress1 + nl); err != nil {
			return err
		}
	}
	if storeAddress2 != "" {
		if err := sendLine(storeAddress2 + nl); err != nil {
			return err
		}
	}
	if storePhone != "" {
		if err := sendLine("Tel: " + storePhone + nl); err != nil {
			return err
		}
	}
	if storeVAT != "" {
		if err := sendLine("TVA: " + storeVAT + nl); err != nil {
			return err
		}
	}
	if err := sendLine(nl); err != nil {
		return err
	}

	// Title and DUPLICATA marker, centered and bold.
	if title := r.title(); title != "" || r.IsDuplicate {
		if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
			return err
		}
		if title != "" {
			if err := sendLine(title + nl); err != nil {
				return err
			}
		}
		if r.IsDuplicate {
			if err := sendLine("DUPLICATA" + nl); err != nil {
				return err
			}
		}
		if err := sendLine(nl); err != nil {
			return err
		}
		if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
			return err
		}
	}

	if err := sendRaw([]byte{0x1b, 'a', 0}); err != nil {
		return err
	}

	// Date of the operation, reference, cashier, customer: one per line.
	if err := sendLine(fmt.Sprintf("Date: %s%s", r.dateText(), nl)); err != nil {
		return err
	}
	if err := sendLine(fmt.Sprintf("Ticket: %s%s", r.Barcode, nl)); err != nil {
		return err
	}
	customerLabel := "Client: "
	if v == variantBuyback || v == variantProposal {
		customerLabel = "Vendeur: "
	}
	for _, info := range []struct{ label, value string }{
		{"Ticket d'origine: ", r.OriginalBarcode},
		{"Caissier: ", r.CashierName},
		{customerLabel, r.CustomerName},
	} {
		if info.value == "" {
			continue
		}
		if err := sendLine(truncate(info.label+info.value, lineWidth) + nl); err != nil {
			return err
		}
	}
	if err := sendLine(nl); err != nil {
		return err
	}

	if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
		return err
	}

	col2 := 23
	col3 := 35
	header := "ARTICLE"
	if priceless {
		header += spaces(lineWidth-len(header)-len("QTE")) + "QTE"
	} else {
		header += spaces(col2-len(header)) + "QTE"
		header += spaces(col3-(col2+len("QTE"))) + "PRIX"
	}

	if err := sendLine(header + nl); err != nil {
		return err
	}

	if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
		return err
	}
	if err := sendLine(strings.Repeat("-", lineWidth) + nl); err != nil {
		return err
	}

	for _, it := range r.Items {
		if priceless {
			if err := sendLine(pricelessItemLine(it) + nl); err != nil {
				return err
			}
			continue
		}
		line := truncate(it.Name, 22)
		line += spaces(col2 - width(line))
		line += fmt.Sprintf("%3d", it.Quantity)
		line += spaces(col3 - width(line))
		line += fmt.Sprintf("%6s", it.UnitPrice)
		if err := sendLine(line + nl); err != nil {
			return err
		}
		// Display discount detail line if present
		if it.DiscountPercent != "" && it.DiscountPercent != "0" {
			origPrice := it.OriginalUnitPrice
			if origPrice == "" {
				origPrice = it.UnitPrice
			}
			detail := fmt.Sprintf("  %d x %s  -%s%%", it.Quantity, origPrice, it.DiscountPercent)
			detail += spaces(lineWidth - width(detail) - width(it.UnitPrice))
			detail += it.UnitPrice
			if err := sendLine(detail + nl); err != nil {
				return err
			}
		}
	}

	if err := sendLine(strings.Repeat("-", lineWidth) + nl); err != nil {
		return err
	}

	if !priceless {
		if err := p.writeTotals(sendLine, sendRaw, r, v); err != nil {
			return err
		}
	}
	if err := sendLine(nl); err != nil {
		return err
	}

	// Left-aligned block under the total: the two options of a proposal, or the payments
	// with their amounts. Never on a priceless ticket.
	var heading string
	var block []string
	switch v {
	case variantPriceless:
	case variantProposal:
		if r.TotalPayment != "" {
			heading = "AU CHOIX"
			block = []string{
				lr("En especes ou virement", r.totalText(v)),
				lr("En avoir ou carte cadeau (bonus inclus)", r.TotalPayment),
			}
		}
	default:
		if block = r.paymentBlock(v); len(block) > 0 {
			heading = "PAIEMENT"
			if v == variantReturn {
				heading = "COMPENSATION"
			}
		}
	}
	if len(block) > 0 {
		if err := sendRaw([]byte{0x1b, 'a', 0, 0x1b, 'E', 1}); err != nil {
			return err
		}
		if err := sendLine(heading + nl); err != nil {
			return err
		}
		if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
			return err
		}
		if err := sendLine(strings.Join(block, nl) + nl + nl); err != nil {
			return err
		}
	}

	if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
		return err
	}
	// Payloads without payment_lines: payment labels on one centered line, then the gift
	// card credited by a buyback.
	if len(block) == 0 && (v == variantSale || v == variantReturn || v == variantBuyback) {
		if len(r.Payments) > 0 {
			if err := sendLine("PAIEMENT: " + strings.Join(r.Payments, ", ") + nl); err != nil {
				return err
			}
		}
		if card := r.giftCardFallback(); len(card) > 0 {
			if err := sendRaw([]byte{0x1b, 'a', 0}); err != nil {
				return err
			}
			if err := sendLine(strings.Join(card, nl) + nl + nl); err != nil {
				return err
			}
			if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
				return err
			}
		} else if len(r.Payments) > 0 {
			if err := sendLine(nl); err != nil {
				return err
			}
		}
	}
	// VAT block: only what the payload carries, left-aligned under a bold heading.
	if vat := r.vatBlock(v); len(vat) > 0 {
		if err := sendRaw([]byte{0x1b, 'a', 0, 0x1b, 'E', 1}); err != nil {
			return err
		}
		if err := sendLine("TVA" + nl); err != nil {
			return err
		}
		if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
			return err
		}
		if err := sendLine(strings.Join(vat, nl) + nl + nl); err != nil {
			return err
		}
		if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
			return err
		}
	}
	if err := sendLine("Merci de votre visite!" + nl); err != nil {
		return err
	}

	storeSocial := clean(getEnvOrDefault("STORE_SOCIAL_HANDLE", r.StoreSocial))
	storeWebsite := clean(getEnvOrDefault("STORE_WEBSITE", r.StoreWebsite))
	if storeSocial != "" {
		if err := sendLine(storeSocial + nl); err != nil {
			return err
		}
	}
	if storeWebsite != "" {
		if err := sendLine(storeWebsite + nl + nl); err != nil {
			return err
		}
	}

	// Sale barcode: scanned at the till to open the sale in the return flow (#874).
	if r.Barcode != "" {
		sleep(100 * time.Millisecond) // Extra delay before barcode
		if err := writeSaleBarcode(w, r.Barcode, r.BarcodeSymbology, printableDots()); err != nil {
			return err
		}
		sleep(200 * time.Millisecond) // Wait for barcode to print
	}
	if err := sendLine(nl + nl + nl); err != nil {
		return err
	}

	if err := sendRaw([]byte{0x1d, 'V', 1}); err != nil {
		_ = sendRaw([]byte{0x1d, 'V', 0x41})
	}

	return nil
}

// lineWidth is the number of font A characters per line on 80 mm paper.
const lineWidth = 48

// pricelessItemLine prints the item name (up to 43 characters) and the quantity, never a price.
func pricelessItemLine(it ReceiptItem) string {
	name := truncate(it.Name, lineWidth-5)
	qty := fmt.Sprintf("%3d", it.Quantity)
	return name + spaces(lineWidth-width(name)-len(qty)) + qty
}

// writeTotals prints the subtotal and the deductions when there are any, then the total
// (priced receipts only). Every amount comes from the payload.
func (p *Printer) writeTotals(sendLine func(string) error, sendRaw func([]byte) error, r Receipt, v variant) error {
	nl := "\n"
	if err := sendRaw([]byte{0x1b, 'a', 2}); err != nil {
		return err
	}

	// Subtotal as soon as a deduction or a bonus follows. These lines fill the line width,
	// so they read "label on the left, amount on the right" under right alignment.
	if deductions := r.deductionLines(v); len(deductions) > 0 {
		if subtotal := r.subtotalText(v); subtotal != "" {
			if err := sendLine(lr("Sous-total", subtotal) + nl); err != nil {
				return err
			}
		}
		if err := sendLine(strings.Join(deductions, nl) + nl); err != nil {
			return err
		}
	}

	if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
		return err
	}
	format := "TOTAL:      %s EUR%s"
	if v == variantReturn {
		format = "TOTAL RENDU: %s EUR%s"
	}
	if err := sendLine(fmt.Sprintf(format, r.totalText(v), nl)); err != nil {
		return err
	}
	return sendRaw([]byte{0x1b, 'E', 0})
}

// PrintPutAsideTicket prints a "mise de cote" ticket for reserved products.
func (p *Printer) PrintPutAsideTicket(pa PutAside) error {
	// Payload texts are data: no control character reaches the printer.
	pa.CustomerName = stripControl(pa.CustomerName)
	pa.CustomerPhone = stripControl(pa.CustomerPhone)
	pa.ProductName = stripControl(pa.ProductName)
	pa.ProductBarcode = stripControl(pa.ProductBarcode)
	pa.OrderBarcode = stripControl(pa.OrderBarcode)
	pa.OrderDate = stripControl(pa.OrderDate)

	f, err := os.OpenFile(p.Device, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Sync()
		_ = f.Close()
	}()

	sendLine := func(data string) error {
		data = removeAccents(data)
		_, err := f.Write([]byte(data))
		return err
	}
	sendRaw := func(data []byte) error {
		_, err := f.Write(data)
		return err
	}
	nl := "\n"
	separator := strings.Repeat("=", 32)
	thinSeparator := strings.Repeat("-", 32)

	// Initialize printer
	if err := sendRaw([]byte{0x1b, '@'}); err != nil {
		return err
	}
	sleep(200 * time.Millisecond)

	// Set character table
	if err := sendRaw([]byte{0x1b, 't', 0x13}); err != nil {
		return err
	}

	// === HEADER ===
	// Center align
	if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
		return err
	}
	// Bold on
	if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
		return err
	}
	if err := sendLine(separator + nl); err != nil {
		return err
	}
	if err := sendLine("** MISE DE COTE **" + nl); err != nil {
		return err
	}
	if err := sendLine(separator + nl + nl); err != nil {
		return err
	}
	// Bold off
	if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
		return err
	}

	// === CUSTOMER INFO ===
	// Left align
	if err := sendRaw([]byte{0x1b, 'a', 0}); err != nil {
		return err
	}
	// Bold on for customer name
	if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
		return err
	}
	if err := sendLine("Client: " + pa.CustomerName + nl); err != nil {
		return err
	}
	// Bold off
	if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
		return err
	}
	// Phone (optional)
	if pa.CustomerPhone != "" {
		if err := sendLine("Tel: " + pa.CustomerPhone + nl); err != nil {
			return err
		}
	}
	if err := sendLine(nl); err != nil {
		return err
	}

	// === PRODUCT INFO ===
	if err := sendLine(thinSeparator + nl); err != nil {
		return err
	}
	if err := sendLine("Produit:" + nl); err != nil {
		return err
	}
	// Word wrap product name at ~30 chars
	productName := pa.ProductName
	for len(productName) > 0 {
		lineLen := 30
		if len(productName) <= lineLen {
			if err := sendLine(productName + nl); err != nil {
				return err
			}
			break
		}
		// Find last space before lineLen
		cutPoint := lineLen
		for i := lineLen; i > 0; i-- {
			if productName[i] == ' ' {
				cutPoint = i
				break
			}
		}
		if err := sendLine(productName[:cutPoint] + nl); err != nil {
			return err
		}
		productName = strings.TrimLeft(productName[cutPoint:], " ")
	}
	if err := sendLine(nl); err != nil {
		return err
	}
	if err := sendLine(fmt.Sprintf("Quantite: %d", pa.Quantity) + nl); err != nil {
		return err
	}
	if err := sendLine(thinSeparator + nl + nl); err != nil {
		return err
	}

	// === ORDER INFO ===
	if err := sendLine("Commande du: " + pa.OrderDate + nl); err != nil {
		return err
	}
	if err := sendLine("Ref: " + pa.OrderBarcode + nl + nl); err != nil {
		return err
	}

	// === PRODUCT BARCODE (if provided) ===
	if pa.ProductBarcode != "" {
		// Center align for barcode
		if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
			return err
		}
		// Set barcode height
		if err := sendRaw([]byte{0x1d, 'h', 50}); err != nil {
			return err
		}
		// Set barcode width
		if err := sendRaw([]byte{0x1d, 'w', 2}); err != nil {
			return err
		}
		// Print HRI below barcode
		if err := sendRaw([]byte{0x1d, 'H', 2}); err != nil {
			return err
		}
		// Print CODE128 barcode
		if err := sendRaw([]byte{0x1d, 'k', 4}); err != nil {
			return err
		}
		if err := sendRaw([]byte(pa.ProductBarcode)); err != nil {
			return err
		}
		if err := sendRaw([]byte{0x00}); err != nil {
			return err
		}
		if err := sendLine(nl + nl); err != nil {
			return err
		}
	}

	// === FOOTER ===
	// Center align
	if err := sendRaw([]byte{0x1b, 'a', 1}); err != nil {
		return err
	}
	// Bold on
	if err := sendRaw([]byte{0x1b, 'E', 1}); err != nil {
		return err
	}
	if err := sendLine(separator + nl); err != nil {
		return err
	}
	if err := sendLine("RESERVE - NE PAS VENDRE" + nl); err != nil {
		return err
	}
	if err := sendLine(separator + nl); err != nil {
		return err
	}
	// Bold off
	if err := sendRaw([]byte{0x1b, 'E', 0}); err != nil {
		return err
	}
	if err := sendLine(nl + nl + nl); err != nil {
		return err
	}

	// Cut paper
	if err := sendRaw([]byte{0x1d, 'V', 1}); err != nil {
		_ = sendRaw([]byte{0x1d, 'V', 0x41})
	}

	return nil
}

func computeTotal(items []ReceiptItem) string {
	var totalCents int
	for _, it := range items {
		var euros int
		var cents int
		_, _ = fmt.Sscanf(it.UnitPrice, "%d.%d", &euros, &cents)
		totalCents += (euros*100 + cents) * it.Quantity
	}
	return fmt.Sprintf("%0.2f", float64(totalCents)/100.0)
}

func getEnvOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func globDevices(pattern string) []string {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	return matches
}

func isDeviceWritable(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return fmt.Sprintf("%*s", n, "")
}

func removeAccents(s string) string {
	replacer := strings.NewReplacer(
		"à", "a", "â", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"î", "i", "ï", "i",
		"ô", "o", "ö", "o",
		"ù", "u", "û", "u", "ü", "u",
		"ç", "c",
		"À", "A", "Â", "A", "Ä", "A",
		"É", "E", "È", "E", "Ê", "E", "Ë", "E",
		"Î", "I", "Ï", "I",
		"Ô", "O", "Ö", "O",
		"Ù", "U", "Û", "U", "Ü", "U",
		"Ç", "C",
	)
	return replacer.Replace(s)
}

func printImageGraphicsMode(f io.Writer, path string) error {
	imgFile, err := os.Open(path)
	if err != nil {
		return err
	}
	defer imgFile.Close()

	img, _, err := image.Decode(imgFile)
	if err != nil {
		return err
	}

	bounds := img.Bounds()
	originalWidth := bounds.Dx()
	originalHeight := bounds.Dy()

	maxWidth := 512
	maxHeight := 512
	width := originalWidth
	height := originalHeight

	if width > maxWidth {
		height = (height * maxWidth) / width
		width = maxWidth
	}
	if height > maxHeight {
		width = (width * maxHeight) / height
		height = maxHeight
	}

	width = (width / 8) * 8
	if width == 0 {
		width = 8
	}

	f.Write([]byte{0x1b, 'a', 1})
	widthBytes := width / 8
	imageData := make([]byte, widthBytes*height)

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			origX := (x * originalWidth) / width
			origY := (y * originalHeight) / height

			if origX < originalWidth && origY < originalHeight {
				r, g, b, a := img.At(origX, origY).RGBA()
				if a >= 0x8000 {
					luminance := (r*2126 + g*7152 + b*722) / 10000
					if luminance < 0x8000 {
						byteIndex := y*widthBytes + x/8
						bitIndex := 7 - (x % 8)
						if byteIndex < len(imageData) {
							imageData[byteIndex] |= 1 << uint(bitIndex)
						}
					}
				}
			}
		}
	}

	cmd := []byte{
		0x1d, 'v', '0',
		0x00,
		byte(widthBytes & 0xFF),
		byte((widthBytes >> 8) & 0xFF),
		byte(height & 0xFF),
		byte((height >> 8) & 0xFF),
	}

	_, _ = f.Write(cmd)
	_, _ = f.Write(imageData)
	time.Sleep(300 * time.Millisecond)
	_, _ = f.Write([]byte{0x1b, 'a', 0})
	return nil
}

func DumpReceiptPreview(r Receipt) string {
	var b bytes.Buffer
	b.WriteString("=== RECEIPT PREVIEW ===\n")
	b.WriteString(r.StoreAddress1 + "\n")
	b.WriteString(r.StoreAddress2 + "\n")
	b.WriteString("Tel: " + r.StorePhone + "\n")
	b.WriteString("TVA: " + r.StoreVAT + "\n")
	b.WriteString("Ticket: " + r.Barcode + "\n")
	return b.String()
}
