# Receipt test data

Each `*.json` is a job payload; `*.golden` is what the agent sends to the printer for it,
with every non-printable byte written `<XX>` (hexadecimal). Regenerate with
`go test ./internal/receipt -update` and review the diff.

## `legacy/`

Payloads as chapitreneuf sends them **before** #1001, first rendered by agent v1.0.0. They
guard the backward compatibility rule of the contract: a new agent prints an old payload
exactly as before. The goldens were created from the v1.0.0 rendering and only changed
where the contract says so:

| File | Change against v1.0.0 |
|---|---|
| `sale_plain`, `gift`, `priceless`, `put_aside`, `put_aside_minimal` | none, byte for byte |
| `sale_member_discount` | minus sign in front of the member discount |
| `sale_accents`, `gift_accents` | names measured and cut after removing accents: columns aligned, one more character of a cut name |
| `buyback_gift_card`, `buyback_cash`, `buyback_proposal` | fields the application already sent are now printed: title, seller, bonus, total paid, gift card |
| `sale_buyback_credit` | `buyback_items`, already sent, is now printed with the subtotal |

## `contract/`

The JSON examples of section 4 of the #1001 contract. `*.txt` is the ticket as the contract
draws it (48 columns, up to the barcode): the test applies the ESC/POS alignment to the
rendered bytes and compares line for line.

`sale_vat` is the `sale` example with the VAT block (`vat_lines`, `vat_margin_mention`).
The mention in it is a placeholder: the real wording comes from the application and is not
decided yet.
