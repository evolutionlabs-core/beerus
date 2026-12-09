A business is a fintech that banks through a sponsor bank. Registering one gives it a pool account at that bank, which holds all its customers' money, and a key for the business API.

**Since 0.4.0**

## Add a business

```bash
beerus business add --bank bank-a --name "My App" --webhook-url http://localhost:3000/webhooks/beerus
```

| Flag            | What it is                                                            |
| --------------- | --------------------------------------------------------------------- |
| `--bank`        | The sponsor bank                                                      |
| `--name`        | Your app's name. Payers see it when they look up one of your accounts |
| `--webhook-url` | Where the bank sends [webhooks](Webhooks). Optional                   |

It prints the business ID, the pool account, the business API URL and the key. **The key is shown once.**

## Manage businesses

| Command                                             | What it does                                                 |
| --------------------------------------------------- | ------------------------------------------------------------ |
| `beerus business list --bank bank-a`                | A bank's businesses                                          |
| `beerus business rekey BUSINESS_ID --bank bank-a`   | A new key. The old one stops working                         |
| `beerus business remove BUSINESS_ID --bank bank-a`  | Removes it. The pool must be empty and every virtual account closed |

A bank with active businesses can't be closed.

## Call the business API

Send the key as a bearer token. Banks are named by their NIP code, and money is in kobo.

```bash
curl -H "Authorization: Bearer BUSINESS_KEY" BUSINESS_API_URL/accounts
```

| Call                                         | What it does                                                    |
| -------------------------------------------- | --------------------------------------------------------------- |
| `GET /business`                              | The business and its pool account                               |
| `GET /accounts`                              | The pool account and its balance                                |
| `GET /banks`                                 | Every bank's code and name                                      |
| `GET /name-enquiry?bank_code=&account_number=` | The name on an account at any bank                            |
| `POST /transfers/quote`                      | Fee, stamp duty and total for a send                            |
| `POST /transfers`                            | Send from the pool                                              |
| `GET /transfers/REFERENCE`                   | A send's status                                                 |
| `POST /virtual-accounts`                     | An account number for one of your customers                     |
| `POST /virtual-accounts/CUSTOMER_REF/close`  | Close a virtual account                                         |
| `GET /statement`                             | The pool account's lines, paged with `limit` and `cursor`       |
| `GET /credits/SESSION_ID`                    | One credit, to check a webhook before you credit your customer  |

Full request and response shapes are in [Business API](Business-API).

## Give each customer an account number

```bash
curl -X POST -H "Authorization: Bearer BUSINESS_KEY" BUSINESS_API_URL/virtual-accounts \
  -d '{"customer_ref":"cus_123","name":"Ada Obi"}'
```

Money sent to that number from any bank lands in your pool, and the bank sends you a `transfer.credited` webhook with the `customer_ref`. Name enquiry shows `My App/Ada Obi`. The same `customer_ref` always returns the same number.

- Virtual accounts take no BVN. Real partner banks require one.
- A closed account refuses transfers with code `07`. A closed `customer_ref` can't get a new number, so use a new one.
- Transfers to a virtual account from the same bank aren't supported yet.

## Send money

```bash
curl -X POST -H "Authorization: Bearer BUSINESS_KEY" -H "Idempotency-Key: send_001" BUSINESS_API_URL/transfers \
  -d '{"bank_code":"000002","account_number":"0000000011","amount_minor":1000000}'
```

- The `Idempotency-Key` is required: 1 to 64 letters, digits, `-` or `_`. It's also the transfer's reference, and sending it again never sends twice.
- The answer is `success`, `pending` or `failed`. A pending send finishes later with a `transfer.succeeded` or `transfer.failed` [webhook](Webhooks), or check it with `GET /transfers/REFERENCE`.
- The pool account has no daily limit.

## See it in an app

[Beerus Fintech](https://github.com/evolutionlabs-core/beerus-fintech) is a full app built on the business API.
