# Beerus control API

The local API that runs a Beerus. The `beerus` CLI calls it, and your scripts can too. Spec: [openapi.yaml](openapi.yaml).

## Connect

- Base URL: `http://127.0.0.1:7480`, or `connect.control_port` in your setup file.
- Send the control token from `.beerus/control-token` as `Authorization: Bearer CONTROL_TOKEN`.
- Only local connections are accepted. Requests with an `Origin` header are refused, so a browser cannot call it.

```bash
TOKEN=$(cat .beerus/control-token)
curl -s -H "Authorization: Bearer $TOKEN" http://127.0.0.1:7480/banks
```

## Errors

Every error is `{"error":{"code","message","request_id"}}`. Branch on `code`, never on `message`.

| Status | Code | Means |
|---|---|---|
| 400 | `invalid_request` | The body or a parameter is malformed. The message shows the right shape. |
| 401 | `unauthenticated` | No control token, or the wrong one. |
| 403 | `forbidden` | Not a local connection, or a browser request. |
| 404 | `not_found` | No such bank, resource or endpoint. |
| 409 | `bank_closed`, `bank_not_active` | The bank is closed, or not active (starting or suspended). |
| 422 | various | A rule refused it. The message says what to do, with the numbers. |

## Idempotency

Writes forwarded to a bank (customers, accounts, deposits, withdrawals, transfers, businesses and business webhook replays) need an `Idempotency-Key` header of 1 to 255 characters. The spec marks each one. A repeat with the same key and body returns the first result. The same key with another body returns `422 idempotency_key_reused`.

## Pages

Lists take `limit` and `cursor`, and answer `{"data":[...],"next_cursor":"..."}`. Pass `next_cursor` as `cursor` for the next page. An empty `next_cursor` is the last page.

## Endpoints

| Area | Endpoints |
|---|---|
| Banks | `GET/POST /banks`, `POST /banks/{id}/net-debit-cap`, `POST /banks/{id}/suspend`, `POST /banks/{id}/resume`, `GET/POST /banks/{id}/close`, `GET/POST /banks/{id}/purge`, `GET /closures/{id}` |
| Books | `GET/POST /banks/{id}/customers`, `POST /banks/{id}/customers/{customer_id}/close`, `GET/POST /banks/{id}/accounts`, `POST /banks/{id}/accounts/{nuban}/close`, `GET /banks/{id}/accounts/{nuban}/statement`, `POST /banks/{id}/deposits`, `POST /banks/{id}/withdrawals` |
| Transfers | `POST /banks/{id}/transfers/quote`, `POST /banks/{id}/transfers` |
| Businesses | `GET/POST /banks/{id}/businesses`, `POST /banks/{id}/businesses/{business_id}/rekey`, `POST /banks/{id}/businesses/{business_id}/remove`, `GET /banks/{id}/webhooks`, `POST /banks/{id}/webhooks/{webhook_id}/replay` |
| NIP | `GET /nip/participants`, `GET /nip/name-enquiry`, `GET /nip/positions`, `GET /nip/settlement`, `POST /nip/settle-now`, `GET /nip/sessions/{id}`, `POST /nip/sessions/{id}/status` |
| Faults | `GET/POST/DELETE /faults` |
| Setup | `POST /plan`, `POST /apply`, `GET /resources`, `GET /resources/{kind}/{id}` |
| Connect | `POST /sync`, `GET /connections`, `POST /connections/{id}/revoke`, `POST /partners`, `POST /partners/{id}/rotate-key`, `DELETE /partners/{id}`, `GET/POST /registry/clients`, `GET /registry/consents`, `GET /webhooks/deliveries`, `POST /webhooks/deliveries/{id}/replay` |
| System | `GET /health` |

Amounts sent to a bank (`amount`, `cap`) are naira strings such as `"5000.00"`. Amounts in answers are kobo and end in `_minor`.

## Example

Open an account at BANK_ID, fund it, and send ₦1,000 to another bank.

```bash
H="Authorization: Bearer $(cat .beerus/control-token)"
URL=http://127.0.0.1:7480/banks/BANK_ID
curl -s -H "$H" -H "Idempotency-Key: cus-1" -d '{"name":"ADA OBI","phone":"08031234567","dob":"1990-04-21"}' $URL/customers
curl -s -H "$H" -H "Idempotency-Key: acc-1" -d '{"customer":"CUSTOMER_ID","type":"savings"}' $URL/accounts
curl -s -H "$H" -H "Idempotency-Key: dep-1" -d '{"account":"NUBAN","amount":"5000.00"}' $URL/deposits
curl -s -H "$H" -H "Idempotency-Key: trf-1" -d '{"from":"NUBAN","to_bank":"OTHER_BANK_ID","to":"OTHER_NUBAN","amount":"1000.00","narration":"rent"}' $URL/transfers
```
