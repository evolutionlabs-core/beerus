A bank tells a [business](Businesses) when money moves by POSTing a signed webhook to its `--webhook-url`.

**Since 0.4.0**

## Events

| Event                | When                                                  |
| -------------------- | ----------------------------------------------------- |
| `transfer.credited`  | Money arrives in the pool or a virtual account        |
| `transfer.succeeded` | A pending NIP send from the pool went through         |
| `transfer.failed`    | A pending NIP send from the pool failed               |

Same-bank sends, and sends refused before any money moved, get their answer at once and send no webhook.

```json
{
  "event": "transfer.credited",
  "session_id": "000002261204111248102367365853",
  "account_number": "0000000021",
  "customer_ref": "cus_123",
  "amount_minor": 2000000,
  "narration": "Invoice 1042",
  "from": { "name": "Ada Obi", "account_number": "0000000011", "bank_code": "000002", "bank_name": "Bank B" },
  "credited_at": "2026-12-04T11:12:48+01:00"
}
```

```json
{
  "event": "transfer.succeeded",
  "reference": "send_001",
  "session_id": "000001261204111314283561271106",
  "response_code": "00",
  "finished_at": "2026-12-04T11:13:14+01:00"
}
```

`customer_ref` is there only for virtual accounts.

## Check the signature

Every webhook has three headers:

| Header              | Value                                           |
| ------------------- | ----------------------------------------------- |
| `webhook-id`        | The webhook's ID. Use it to ignore repeats      |
| `webhook-timestamp` | When it was signed, in Unix seconds             |
| `webhook-signature` | `v1a,` and a base64 Ed25519 signature           |

The signature covers `webhook-id.webhook-timestamp.body`. Get the public key, which starts with `whpk_`:

```bash
beerus business webhooks --bank bank-a
```

In Node:

```js
import { createPublicKey, verify } from "node:crypto";

const raw = Buffer.from(publicKey.replace(/^whpk_/, ""), "base64");
const key = createPublicKey({
  key: Buffer.concat([Buffer.from("302a300506032b6570032100", "hex"), raw]),
  format: "der",
  type: "spki",
});
const message = Buffer.concat([Buffer.from(`${id}.${timestamp}.`), body]);
const valid = verify(null, message, key, Buffer.from(signature.replace(/^v1a,/, ""), "base64"));
```

Reject anything that doesn't verify. Before you credit a customer, you can confirm the credit with `GET /credits/SESSION_ID`.

## Retries

- Answer with any `2xx` to accept a webhook. Anything else is retried with backoff for about 3 days, then marked failed.
- Delivered webhooks are kept 7 days, failed ones 30 days.
- A removed business gets no more webhooks.

## See and resend webhooks

```bash
beerus business webhooks --bank bank-a
beerus business webhooks replay WEBHOOK_ID --bank bank-a
```

The first lists every webhook with its status and attempts. The second sends one again.
