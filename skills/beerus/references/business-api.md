# Business API and webhooks

For code that acts as a fintech on a sponsor bank: a pool account, virtual accounts for customers, sends from the pool and webhooks when money moves. The full reference is the wiki's Business API, Webhooks and Webhook events pages.

## Contents

- Set up a business
- Calling the API
- Calls
- Sending money safely
- Webhooks: receive and verify
- Errors

## Set up a business

```bash
beerus business add --bank bank-a --name "My App" --webhook-url http://localhost:3000/webhooks/beerus
```

It prints the business ID, the pool account, the business API URL (such as `http://bank-a.localhost:PORT/business/v1`) and the key. **The key is shown once.** Save it to `.env` straight away, as for example `BEERUS_BUSINESS_KEY` and `BEERUS_BUSINESS_API_URL`, and check `.env` is in `.gitignore`. A lost key needs `beerus business rekey`, which stops the old one.

Other commands: `beerus business list|rekey|remove --bank BANK`, `beerus business webhooks --bank BANK` (deliveries and the signing public key), `beerus business webhooks replay WEBHOOK_ID --bank BANK`.

## Calling the API

- Every call sends `Authorization: Bearer BUSINESS_KEY`.
- Bodies are JSON; unknown fields are refused.
- Money is in kobo, in fields ending `_minor`.
- Banks are named by NIP code, such as `000002`. `GET /banks` lists them. In responses, `from_bank` / `to_bank` are Beerus bank IDs like `bank-b`.
- Times are RFC 3339 in Lagos time.
- Errors are `{"error":{"code","message","request_id"}}`. Branch on `code`, never on `message`.

## Calls

| Call | What it does |
|---|---|
| `GET /business` | The business and its `pool_nuban` |
| `GET /accounts` | `data[0]` is the pool account with `balance_minor` |
| `GET /banks` | Every bank's code and name |
| `GET /name-enquiry?bank_code=&account_number=` | The name on an account at any bank |
| `POST /transfers/quote` | Charges and total for a send. Nothing moves |
| `POST /transfers` | Send from the pool. Needs `Idempotency-Key` |
| `GET /transfers/REFERENCE` | A send's status by its `Idempotency-Key` |
| `POST /virtual-accounts` | `{"customer_ref","name"}` → an account number for that customer. Same `customer_ref`, same number |
| `POST /virtual-accounts/CUSTOMER_REF/close` | Close it. A closed `customer_ref` can't be reused |
| `GET /statement?limit=&cursor=` | Pool lines, oldest first, paged with `next_cursor` |
| `GET /credits/SESSION_ID` | One credit, in the `transfer.credited` shape. Use it to confirm a webhook |

Quote and send take the same body:

```json
{"bank_code":"000002","account_number":"0000000019","amount_minor":100000,"narration":"Refund 1042"}
```

The answer has `kind` (`nip` or `internal`), `to_name`, `amount_minor`, `fee_minor`, `vat_minor`, `stamp_duty_minor`, `total_debit_minor`, `sender_balance_after_minor`, and for a send `session_id`, `status` and `response_code`.

## Sending money safely

`POST /transfers` with header `Idempotency-Key: KEY` (1–64 letters, digits, `-`, `_`). The key is also the transfer's reference.

- **One key per intended payment.** Make the key when you decide to pay: a new payout record, a new run of a pay command or a new user request each get a new key. Keep it for the retries of that payment, and store it with the payout record if one exists. Don't cache it in a file keyed on the arguments, so a second run reuses it. Don't derive it from the amount and account: two real payments of ₦2,500 to the same account are two payments and need two keys. The same key with the same body returns the first answer and never sends twice. The same key with a different body is `422 idempotency_key_reused`.
- **Retry with the same key** after a timeout, a dropped connection or a 5xx. With a `drop-response` fault the bank sends the money and cuts the connection after 30 seconds; a retry with the same key, or `GET /transfers/REFERENCE`, gives the real answer. A new key would send a second transfer.
- **Status:** `success`, `pending` or `reversed` (failed and debit put back). `pending` finishes later: wait for the `transfer.succeeded` / `transfer.failed` webhook or poll `GET /transfers/REFERENCE` (`success`, `pending`, `failed`). Don't treat `pending` as failed and don't resend.
- A send refused before any debit is an error response with `response_code` and no webhook.
- Use `POST /transfers/quote` to show the user the charges first.

## Webhooks: receive and verify

The bank POSTs JSON to the business's `--webhook-url`:

| Event | When |
|---|---|
| `transfer.credited` | A NIP transfer from another bank reached the pool or a virtual account. Has `session_id`, `account_number`, `customer_ref` (virtual accounts only), `amount_minor`, `narration`, `from{name,account_number,bank_code,bank_name}`, `credited_at` |
| `transfer.succeeded` | A NIP send from the pool went through. Has `reference`, `session_id`, `response_code` `00`, `finished_at` |
| `transfer.failed` | A NIP send failed after the debit, which was reversed. Same fields, with the failing `response_code` |

Same-bank transfers send no webhook.

Headers: `webhook-id` (the same on every retry), `webhook-timestamp` (Unix seconds), `webhook-signature` (`v1a,` + base64 Ed25519 signature of `webhook-id.webhook-timestamp.body`). The public key starts `whpk_` and comes from `beerus business webhooks --bank BANK`. Store it in `.env` too.

Verify against the **raw body bytes**. Field order and spacing aren't fixed, so `JSON.stringify(JSON.parse(body))` will not match. In Express use `express.raw({ type: "application/json" })` on that route, or read the request stream yourself.

```js
import { createPublicKey, verify } from "node:crypto";

function verifyWebhook(publicKey, headers, body) {
  const id = headers["webhook-id"];
  const timestamp = headers["webhook-timestamp"];
  const signature = headers["webhook-signature"];
  if (!id || !timestamp || !signature?.startsWith("v1a,")) return false;
  const raw = Buffer.from(publicKey.replace(/^whpk_/, ""), "base64");
  const key = createPublicKey({
    key: Buffer.concat([Buffer.from("302a300506032b6570032100", "hex"), raw]),
    format: "der",
    type: "spki",
  });
  const message = Buffer.concat([Buffer.from(`${id}.${timestamp}.`), body]);
  return verify(null, message, key, Buffer.from(signature.slice(4), "base64"));
}
```

A receiver that works:

1. Reject missing headers or a bad signature with `401`, and write nothing.
2. Dedupe on `webhook-id`: if you have seen it, answer `200` and do nothing.
3. For `transfer.credited`, you may confirm with `GET /credits/SESSION_ID` before crediting your customer. Credit once per `session_id`.
4. Store the result, then answer `2xx`. Anything else is retried with backoff for about 3 days. The bank waits 10 seconds.

`beerus business webhooks replay WEBHOOK_ID --bank BANK` resends one, which is a good test of your dedupe.

## Errors

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | Bad JSON, bad or missing `Idempotency-Key` or `customer_ref`, `account_number` not 10 digits, `amount_minor` not above zero |
| 401 | `unauthenticated` | Missing or wrong key, or replaced by `rekey` |
| 404 | `not_found` | Unknown path, reference, virtual account or credit |
| 409 | `bank_closed` / `bank_not_active` | Your bank is closed or not active |
| 422 | `unknown_bank` | No bank has that `bank_code` |
| 422 | `invalid_account` (`07`) / `no_record` (`25`) | The account isn't valid or doesn't exist |
| 422 | `insufficient_funds` (`51`) | The pool can't cover amount plus charges |
| 422 | `account_restricted` (`57`) | The pool can't be debited |
| 422 | `balance_cap` | The receiving account would pass its tier's cap |
| 422 | `idempotency_key_reused` | The key was used with a different body |
| 422 | `customer_ref_taken` | That `customer_ref` belongs to another name |
| 503 | `unavailable`, `bank_unavailable`, `nibss_unavailable` | Something is down. `Retry-After` says when to try again |
