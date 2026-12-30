# Small-business readiness

The checklist for selling Linear ERP to a shop: create a store, run it, and keep
selling when the connection drops. `[x]` is done and checked, `[ ]` is open.

## New store

- [x] 1. A signed-in owner creates a store and lands in a working workspace
- [x] 2. The store starts with currency, time zone, accounts, tax, units, a warehouse, a register
- [x] 3. Country is chosen from a list, not typed as free text
- [x] 4. A country that is not known says so instead of silently using another one's settings
- [x] 5. The page shows a link that works when the shop runs on an IP address
- [x] 6. A second store with the same address is refused in plain words
- [x] 7. The new store tells the owner what to do next (products, staff PIN, first sale)
- [x] 8. Leave types exist from the start, so staff can ask for leave
- [x] 9. One store cannot read, change or delete another store's records
- [x] 10. The workspace list reports the apps that are really on

## Apps on and off

- [x] 11. A self-hosted owner can turn on every app in the edition
- [x] 12. An app included in the store's plan can be turned back on after it was turned off
- [x] 13. A refused app says who can allow it
- [x] 14. Every app turns on and off without breaking another
- [x] 15. Every list screen's data loads for the owner
- [x] 16. Every report answers for a new store

## Products and stock

- [x] 17. Create a product, a variant and opening stock
- [x] 18. Import products from a file, with stock, into a store that has one warehouse
- [x] 19. After an import, categories and stock refresh as well as products
- [x] 20. Scanning finds a product and a variant by barcode
- [x] 21. Transfer stock between two locations
- [x] 22. Order from a supplier, approve, receive, and bill
- [x] 23. The receive screen, transfer and count screens pass type checks

On a stock count, **Locate only** lets you scan a barcode to find its line without
changing the quantity. **Next blank** moves to the next uncounted item in shelf order.
Use **Issues** to find invalid quantities and resolve conflicting counts before finishing.

## Selling

In **Point of sale → Device pairing**, select **Terminal QR** to open the till on another
device. Copy the link, share it through your device, or download the QR image for a sign.
The same address works for each visit. New devices need a one-time pairing code and
cashiers sign in on the paired till. For a second device, use an address it can reach.

For a new register, select **Pair a terminal** and generate a one-time code or QR.
On the new device, scan the QR, enter the code, or paste the pairing link. Browsers
that support QR detection also accept a saved screenshot through **QR image**.
The image stays on the device. Check the pairing field and select **Pair this device**.

- [x] 24. Open the till, take cash and card, print a receipt
- [x] 25. Two dozen sales at once get their own numbers and the right stock
- [x] 26. The till warns when an order needs more than is in stock
- [x] 27. Removing a line that needs a manager opens a working approval
- [x] 28. A new cashier at the till sees fresh till data, not the last cashier's
- [x] 29. Refund a sale and return the goods to stock
- [x] 30. Redeem loyalty points at checkout
- [x] 31. Quotation to order to invoice
- [x] 32. Every sale posts a balanced journal and reaches profit and loss

## Selling offline

- [x] 33. The whole till catalogue is on the device, not only what was browsed
- [x] 34. Two lists loading together never lose each other's rows
- [x] 35. Variants scan by barcode offline
- [x] 36. Extra barcodes on a product scan offline
- [x] 37. Weight and price barcodes from a scale work offline
- [x] 38. Products taken off sale leave the device at the next refresh
- [x] 39. The till's saved staff list has names
- [x] 40. A till that was just paired saves what it needs at once
- [x] 41. A till that restarts with no connection opens with the cashier's PIN
- [x] 42. Wrong PINs offline lock the till, and offline sign-in runs out after three days
- [x] 43. The open session, register and tax rates load offline
- [x] 44. Sales saved offline are sent when the cashier signs in online
- [x] 45. A sale made offline at the old price is booked after the price changed
- [x] 46. A price nobody ever set is still refused
- [x] 47. A manager clears a refused sale with a PIN; nothing asks for a hidden token
- [x] 48. The offline copy prints as a receipt
- [x] 49. The app files are on the device, so a reload without a connection works
- [x] 50. Unpairing removes the saved catalogue from the device

## Other modules

- [x] 51. Each module creates its main record
- [x] 52. The type checker covers every ERP screen, and passes
- [x] 53. The web test suite is green
- [x] 54. The Go and database test suites are green

## Install and run

- [x] 55. One command starts a shop server, with the ERP, on a clean machine
- [x] 56. The install guide matches what the installer does
- [x] 57. Backup and restore return the same data
- [x] 58. A shop server update keeps data and settings
- [x] 59. A bad request from a user is not logged as a server error
- [x] 60. A brand-new store runs its first day, online and offline, in a browser

## Still to check

- Items 55 to 58 ran on Docker on an Apple silicon Mac: install, restart, backup, restore, update,
  going back, and recovery with only `.env` and a backup. The update tested had no database change.
  Windows (WSL 2) and Intel computers were not tested.
- The nightly backup ran on Docker on Linux (arm64) on 2026-12-23: at its set time, by hand, to another
  disk, and restored after every container and volume was deleted. Pulling a USB disk out during a copy
  was not tried.
- Printing, the cash drawer and scanning ran in a browser against a simulated USB printer, a
  simulated network printer and scanner keystrokes. No real device was used: rehearse with the
  shop's own hardware, as the install guide says.

## Known limits

- An offline till takes cash, cards, mobile wallets, bank transfers and cheques. Selling on account,
  gift cards, points and store credit need the server, which holds the balance.
- A sale made offline is booked at the price and tax rate the till last read, and with cash or a card
  even if **Settings > POS** has switched them off since. The rate must be one the shop charged at
  that time or in the week before it. The audit log notes each sale booked this way.
- Mobile wallets, bank transfers and cheques show at the till once **Settings > POS** offers them.
  The cashier types the transaction or cheque number, and it prints on the receipt.
- A product can ask for the buyer's age (**Catalog > Product > Check the buyer's age**). The till
  asks the cashier to look at an ID, with or without a connection, and the sale keeps that it was
  checked. The birth date is never typed or kept.
- Staff clock in and out at the locked till with the PIN they sell with, picked by name, badge or
  PIN alone (the HR app must be on). The attendance record keeps the register, and a time HR
  corrects says so. Clocking needs a connection: a till that lost it says so and records nothing.
- A till that serves tables (**Settings > POS > Hospitality & KDS mode**) marks each order dine in,
  takeaway or delivery, and can add a service charge (**Settings > POS > Service charge**). Both
  work without a connection from the settings the till last read; a queued order keeps the charge
  it was paid with. The charge is a line of its own on the receipt, and posts to its own account
  (**Settings > Finance > Default accounts**), which starts as the sales account.
- Each kitchen station can print its tickets (**Settings > POS > Kitchen tickets**) on the till's own
  printer or on a network printer. Sending an order to the kitchen needs a connection, so a till
  that lost it says so and prints nothing. A network printer also needs LinearBits to run on a
  computer in the shop (`POS_NETWORK_PRINTER`). A ticket that did not print is still on the kitchen
  display, where it can be printed again.
- A restaurant can take orders from a public page (**Point of Sale > Online ordering**), off until
  it is opened. Guests order without an account and pay when they collect or on delivery, or by card
  on the page once the company connects its own Stripe account (**Settings > Online payments**).
  The till shows a new order within about 20 seconds while it is open, connected
  and unlocked. The guest is emailed as the order moves on if they left an address, and texted once
  the company connects its own Twilio account and turns order texts on (**Settings > Text
  messages**).
- Offline sign-in works for a cashier who unlocked that till in the last 3 days.
- A till paired before this version must be opened once while connected.
- The back office needs the server; only the till works without it.
- Payroll needs income tax bands before its first run, including one 0% band where there is no
  income tax.
- A network printer is reached through the server, so it prints only while the server runs. A USB
  printer also prints offline.
- The standard shop install serves one computer. Other devices need a server with HTTPS.
