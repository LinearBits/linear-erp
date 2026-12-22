// Package possession implements device-bound, PIN-based cashier authentication
// for the LinearBits POS shell.
//
//  1. An authenticated admin binds a terminal to a register with
//     POST /api/v1/pos/device/bind or generates a one-time code with
//     POST /api/v1/auth/device-link/generate. The terminal uses that code at
//     POST /api/v1/public/auth/device-link/claim. The server mints a
//     long-lived device JWT (role "pos_device") and sets it as the HttpOnly
//     lb_pos_device cookie; it never appears in a response body. The terminal
//     re-verifies it on cold start with POST /api/v1/public/pos/device/verify,
//     which rotates it.
//
//  2. The terminal posts a user id or scanned badge plus a PIN to
//     POST /api/v1/public/pos/sessions/cashier-login with the device cookie. The server
//     validates the device JWT, authenticates the cashier by PIN (a badge only
//     selects the cashier) and mints a short-lived session JWT carrying the
//     cashier's role tier. Logout revokes that session token; the terminal
//     stays paired. Unbinding the terminal (POST /api/v1/pos/device/unbind)
//     revokes its device tokens and every cashier session signed in at it.
//
//  3. POST /api/v1/public/pos/sessions/clock takes the same credentials with
//     an action ("in" or "out") and records the person's attendance through hr
//     (hr.till_clock). It issues no token: the terminal stays locked.
//
// PIN attempts, to sign in or to clock in, are rate-limited per user across every device; repeated
// lockouts lock for longer (15 minutes, an hour, then a day); lockout state is
// tenant-scoped. Tenant security settings (pairing mode, device TTL, allowed
// networks, fingerprint requirement) gate pairing, verification and the
// cashier bundle; only a workspace owner changes them.
package possession
