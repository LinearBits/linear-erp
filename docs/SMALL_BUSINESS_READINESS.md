# Small-business readiness

The checklist for selling Linear ERP to a shop: create a store, run it, and keep
selling when the connection drops. `[x]` is done and checked, `[ ]` is open.

## New store

- [ ] 1. A signed-in owner creates a store and lands in a working workspace
- [ ] 2. The store starts with currency, time zone, accounts, tax, units, a warehouse, a register
- [ ] 3. Country is chosen from a list, not typed as free text
- [ ] 4. A country that is not known says so instead of silently using another one's settings
- [ ] 5. The page shows a link that works when the shop runs on an IP address
- [ ] 6. A second store with the same address is refused in plain words
- [ ] 7. The new store tells the owner what to do next (products, staff PIN, first sale)
- [ ] 8. Leave types exist from the start, so staff can ask for leave
- [ ] 9. One store cannot read, change or delete another store's records
- [ ] 10. The workspace list reports the apps that are really on

## Apps on and off

- [ ] 11. A self-hosted owner can turn on every app in the edition
- [ ] 12. An app included in the store's plan can be turned back on after it was turned off
- [ ] 13. A refused app says who can allow it
- [ ] 14. Every app turns on and off without breaking another
- [ ] 15. Every list screen's data loads for the owner
- [ ] 16. Every report answers for a new store

## Products and stock

- [ ] 17. Create a product, a variant and opening stock
- [ ] 18. Import products from a file, with stock, into a store that has one warehouse
- [ ] 19. After an import, categories and stock refresh as well as products
- [ ] 20. Scanning finds a product and a variant by barcode
- [ ] 21. Transfer stock between two locations
- [ ] 22. Order from a supplier, approve, receive, and bill
- [ ] 23. The receive screen, transfer and count screens pass type checks

## Selling

- [ ] 24. Open the till, take cash and card, print a receipt
- [ ] 25. Two dozen sales at once get their own numbers and the right stock
- [ ] 26. The till warns when an order needs more than is in stock
- [ ] 27. Removing a line that needs a manager opens a working approval
- [ ] 28. A new cashier at the till sees fresh till data, not the last cashier's
- [ ] 29. Refund a sale and return the goods to stock
- [ ] 30. Redeem loyalty points at checkout
- [ ] 31. Quotation to order to invoice
- [ ] 32. Every sale posts a balanced journal and reaches profit and loss

## Selling offline

- [ ] 33. The whole till catalogue is on the device, not only what was browsed
- [ ] 34. Two lists loading together never lose each other's rows
- [ ] 35. Variants scan by barcode offline
- [ ] 36. Extra barcodes on a product scan offline
- [ ] 37. Weight and price barcodes from a scale work offline
- [ ] 38. Products taken off sale leave the device at the next refresh
- [ ] 39. The till's saved staff list has names
- [ ] 40. A till that was just paired saves what it needs at once
- [ ] 41. A till that restarts with no connection opens with the cashier's PIN
- [ ] 42. Wrong PINs offline lock the till, and offline sign-in runs out after three days
- [ ] 43. The open session, register and tax rates load offline
- [ ] 44. Sales saved offline are sent when the cashier signs in online
- [ ] 45. A sale made offline at the old price is booked after the price changed
- [ ] 46. A price nobody ever set is still refused
- [ ] 47. A manager clears a refused sale with a PIN; nothing asks for a hidden token
- [ ] 48. The offline copy prints as a receipt
- [ ] 49. The app files are on the device, so a reload without a connection works
- [ ] 50. Unpairing removes the saved catalogue from the device

## Other modules

- [ ] 51. Each module creates its main record
- [ ] 52. The type checker covers every ERP screen, and passes
- [ ] 53. The web test suite is green
- [ ] 54. The Go and database test suites are green

## Install and run

- [ ] 55. One command starts a shop server, with the ERP, on a clean machine
- [ ] 56. The install guide matches what the installer does
- [ ] 57. Backup and restore return the same data
- [ ] 58. A shop server update keeps data and settings
- [ ] 59. A bad request from a user is not logged as a server error
- [ ] 60. A brand-new store runs its first day, online and offline, in a browser
