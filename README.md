<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/brand/mark-dark.svg">
    <img src="web/brand/mark-light.svg" alt="Beerus" width="88">
  </picture>
</p>

# Beerus

Beerus is a local sandbox of Nigeria's banking system. It runs banks, the NIBSS payment switch and CBN settlement, plus an open banking aggregator your app can connect to and read customer data. Build and test financial apps without real money.

<p align="center"><img src="docs/demo.gif" alt="Create banks, send money, take a bank down and link an account with Connect" width="720"></p>

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Start](#start)
- [Usage](#usage)
  - [Banks](#banks)
  - [Customers and accounts](#customers-and-accounts)
  - [Businesses](#businesses)
  - [Cash](#cash)
  - [Transfers](#transfers)
  - [Settlement](#settlement)
  - [Faults](#faults)
  - [Close a bank](#close-a-bank)
  - [Setup file](#setup-file)
  - [Clean up](#clean-up)
  - [Walkthrough](#walkthrough)
- [Connect](#connect)
  - [How it works](#how-it-works)
  - [Before you start](#before-you-start)
  - [1. Create a link token (server)](#1-create-a-link-token-server)
  - [2. Open Connect (frontend)](#2-open-connect-frontend)
  - [3. Exchange the public token (server)](#3-exchange-the-public-token-server)
  - [4. Read the data (server)](#4-read-the-data-server)
  - [Manage connections](#manage-connections)
- [License](#license)

## Requirements

Beerus stores its data in Postgres. Install it and start it if you don't have it.

macOS:

```bash
brew install postgresql@17
brew services start postgresql@17
```

Ubuntu or Debian:

```bash
sudo apt install postgresql
sudo systemctl start postgresql
sudo -u postgres createuser --superuser $USER
```

Beerus connects to `postgres:///postgres`. If your database is elsewhere, set `BEERUS_DATABASE_URL`:

```bash
export BEERUS_DATABASE_URL=postgres://USER:PASSWORD@HOST:5432/postgres
```

## Install

```bash
brew install evolutionlabs-core/tap/beerus
```

Or download it from [Releases](https://github.com/evolutionlabs-core/beerus/releases).

## Start

Create a Beerus, start it, then print its addresses from a second terminal.

```bash
beerus init
beerus up
beerus info
```

## Usage

`beerus help` lists every command. `beerus <command> --help` shows its flags.

### Banks

Create, list, inspect, suspend and resume banks, and pick a default bank so later commands can skip `--bank`.

```bash
beerus bank create --name "Bank A"
beerus bank create --name "Bank B" --type digital
beerus bank create --name "Lapo MFB" --type microfinance --settles-through bank-a
beerus get banks
beerus describe bank bank-a
beerus bank suspend bank-b
beerus bank resume bank-b
beerus use bank-a
```

### Customers and accounts

Create customers and open accounts for them.

```bash
beerus customer create --bank bank-a --name "Ada Obi" --phone 08031234567 --dob 1990-05-14 --username ada --password ada123
beerus account open --bank bank-a --customer CUSTOMER_ID --type current --tier 2
beerus account tier NUBAN --bank bank-a --tier 3
beerus customers --bank bank-a
beerus accounts --bank bank-a
```

Every account has a CBN KYC tier, 1 by default. Tier 1 holds at most ₦300,000 and sends ₦50,000 a day, tier 2 holds ₦500,000 and sends ₦200,000, and tier 3 has no balance cap and sends ₦5,000,000. A credit past the cap is refused, and a NIP credit gets response code 61. Moving down is refused while the balance is above the new cap.

### Businesses

Add a fintech that banks through a sponsor bank. It gets a pool account at the bank and a key for the business API. A bank with active businesses can't be closed.

```bash
beerus business add --bank bank-a --name APP_NAME --webhook-url WEBHOOK_URL
beerus business list --bank bank-a
beerus business rekey BUSINESS_ID --bank bank-a
beerus business remove BUSINESS_ID --bank bank-a
beerus business webhooks --bank bank-a
beerus business webhooks replay WEBHOOK_ID --bank bank-a
curl -H "Authorization: Bearer BUSINESS_KEY" http://bank-a.localhost:PORT/business/v1/business
```

The key is shown once. A pool account has no daily limit. Remove works only when the pool account is empty and every virtual account is closed. Transfers from the same bank to a virtual account aren't supported yet.

The business API takes the key as `Authorization: Bearer BUSINESS_KEY`. Banks are named by their NIP code, and money is in kobo.

| Call | What it does |
|---|---|
| `GET /business/v1/business` | The business and its pool account |
| `GET /business/v1/accounts` | The pool account and its balance |
| `GET /business/v1/banks` | Every bank's code and name |
| `GET /business/v1/name-enquiry?bank_code=BANK_CODE&account_number=ACCOUNT_NUMBER` | The name on an account at any bank |
| `POST /business/v1/transfers/quote` | Fee, stamp duty and total for `{"bank_code","account_number","amount_minor"}` |
| `POST /business/v1/transfers` | Send from the pool. Needs an `Idempotency-Key` of 1 to 64 letters, digits, `-` or `_`, which is also the transfer's reference |
| `GET /business/v1/transfers/REFERENCE` | The transfer's status: success, pending or failed. Success and failed carry the NIP response code |
| `POST /business/v1/virtual-accounts` | An account number for one of your customers, for `{"customer_ref","name"}`. Money sent to it from any bank lands in your pool account. Name enquiry shows `APP_NAME/CUSTOMER_NAME`. The same `customer_ref` returns the same number |
| `POST /business/v1/virtual-accounts/CUSTOMER_REF/close` | Closes it. Later transfers to it are refused with code `07` |
| `GET /business/v1/statement` | The pool account's lines, newest last, paged with `limit` and `cursor`. A credit shows the number it was sent to and, for a virtual account, its `customer_ref` |
| `GET /business/v1/credits/SESSION_ID` | One credit to your pool or virtual accounts, in the same shape as the `transfer.credited` webhook, so you can check it before crediting your customer. Refused or unknown sessions get 404 |

Virtual accounts take no BVN; real partner banks require one. A closed `customer_ref` can't be given a new number, so use a new `customer_ref`.

With a webhook URL, the bank sends `transfer.credited` when money arrives in the pool or a virtual account, and `transfer.succeeded` or `transfer.failed` when a NIP send from the pool finishes. Each one is signed with the bank's key using the `webhook-id`, `webhook-timestamp` and `webhook-signature` headers. `beerus business webhooks` prints the public key to check them with. A webhook is retried with backoff for about 3 days, then marked failed; `replay` sends it again. Delivered webhooks are kept 7 days and failed ones 30 days. A removed business gets no more webhooks. Same-bank sends and sends refused before any debit get their answer at once and send no webhook.

### Cash

Deposit and withdraw cash, and see an account's statement.

```bash
beerus deposit NUBAN --bank bank-a --amount 50000
beerus withdraw NUBAN --bank bank-a --amount 1500.50
beerus statement NUBAN --bank bank-a
```

### Transfers

Send money to another account, at the same bank or another, and check a transfer or an account name.

```bash
beerus transfer --from NUBAN --from-bank bank-a --to NUBAN --to-bank bank-b --amount 10000 --dry-run
beerus transfer --from NUBAN --from-bank bank-a --to NUBAN --to-bank bank-b --amount 10000 --narration "Rent"
beerus nip status SESSION_ID
beerus nip name-enquiry 000002 NUBAN
```

### Settlement

See what banks owe each other, and settle it now.

```bash
beerus nip positions
beerus nip settle-now
beerus nip settlement
```

> [!NOTE]
> Net debit caps, daily limits and CBN opening balances are invented placeholder figures, not real CBN or NIBSS values.

### Faults

Make a bank go down, time out or drop the answer to a transfer, to test how your app handles it.

`settlement-delay` holds a bank's CBN settlement: its customers are still credited, but every transfer to or from it stays out of settlement until the hold ends, then settles at the next cutoff. `beerus nip settlement` lists held banks under `delayed`. `nip settle-now` skips them too. The hold lives in NIBSS's memory, so restarting NIBSS ends it, and a bank that is closing can't be held.

```bash
beerus fault down --bank bank-b --for 10m
beerus fault timeout --bank bank-b --outcome credited
beerus fault drop-response --bank bank-a
beerus fault settlement-delay --bank bank-b --for 2h
beerus fault list
beerus fault clear --bank bank-b
```

### Close a bank

Close a bank, move its customers' money to another bank, then delete it.

```bash
beerus bank close bank-b --money transfer --to bank-a --yes
beerus bank purge bank-b --yes
```

> [!CAUTION]
> `bank purge` deletes the bank's database, with all its customers, accounts and history. It cannot be undone.

### Setup file

Save your setup to a file, edit it, and apply the changes.

```bash
beerus export -o my-setup.yaml
beerus diff -f my-setup.yaml
beerus apply -f my-setup.yaml
beerus init -f my-setup.yaml
```

```yaml
apiVersion: beerus.dev/v1
kind: Setup
metadata:
  name: beerus
spec:
  nip:
    sessions: 4
    tsq_after: 2m
  banks:
    - id: bank-a
      name: Bank A
      type: commercial
```

### Clean up

Check your install, and delete everything this Beerus created.

```bash
beerus doctor
beerus reset beerus
```

> [!CAUTION]
> `reset` deletes all of this setup's databases and clears the `.beerus` folder. It cannot be undone.

### Walkthrough

Two banks, one customer each, and a transfer between them.

**1. Create two banks**

```bash
beerus bank create --name "Bank A"
beerus bank create --name "Bank B" --type digital
```

**2. Create a customer at each bank**

```bash
beerus customer create --bank bank-a --name "Ada Obi" --phone 08031234567 --dob 1990-05-14
beerus customer create --bank bank-b --name "Tunde Bello" --phone 08039876543 --dob 1988-11-02
```

**3. Open an account for each customer**

```bash
beerus account open --bank bank-a --customer ADA_ID --type savings
beerus account open --bank bank-b --customer TUNDE_ID --type current
```

**4. Deposit money into Ada's account**

```bash
beerus deposit ADA_NUBAN --bank bank-a --amount 50000
```

**5. Send ₦10,000 from Ada to Tunde**

```bash
beerus transfer --from ADA_NUBAN --from-bank bank-a --to TUNDE_NUBAN --to-bank bank-b --amount 10000 --narration "Rent"
```

**6. View Tunde's statement**

```bash
beerus statement TUNDE_NUBAN --bank bank-b
```

## Connect

Beerus Connect is an open banking aggregator, like Mono or Plaid. It connects every Beerus bank in one place, so your app can link a customer's bank and read their accounts, balances and transactions.

### How it works

1. Your server creates a `link_token` and passes it to your page.
2. Your page opens Connect with the `link_token`. When the customer has linked their bank, Connect gives you a `public_token`.
3. Your server exchanges the `public_token` for an `access_token`.
4. Your server uses the `access_token` to read the customer's data.

### Before you start

Register your app. Its secret is saved in `.beerus/partners/myapp/secret`.

```bash
beerus partner add myapp --redirect-uri http://localhost:3000/callback --webhook-url http://localhost:3000/webhooks
```

### 1. Create a link token (server)

```bash
curl -X POST http://connect.localhost:7443/v1/link/token/create \
  -H "Beerus-Client-ID: myapp" \
  -H "Beerus-Secret: YOUR_SECRET" \
  -H "Idempotency-Key: UNIQUE_KEY" \
  -H "Content-Type: application/json" \
  -d '{"user_id": "user_1", "redirect_uri": "http://localhost:3000/callback"}'
```

### 2. Open Connect (frontend)

```html
<script src="http://connect.localhost:7444/connect.js"></script>
<script>
  BeerusConnect.open("LINK_TOKEN", {
    onSuccess: (publicToken, metadata) => {
      // send publicToken to your server
    },
    onExit: (error) => {},
  });
</script>
```

### 3. Exchange the public token (server)

```bash
curl -X POST http://connect.localhost:7443/v1/public_token/exchange \
  -H "Beerus-Client-ID: myapp" \
  -H "Beerus-Secret: YOUR_SECRET" \
  -H "Idempotency-Key: UNIQUE_KEY" \
  -H "Content-Type: application/json" \
  -d '{"public_token": "PUBLIC_TOKEN"}'
```

Save the `access_token` from the response. Connect shows it only once.

### 4. Read the data (server)

```bash
curl http://connect.localhost:7443/v1/accounts \
  -H "Beerus-Client-ID: myapp" \
  -H "Beerus-Secret: YOUR_SECRET" \
  -H "Beerus-Access-Token: ACCESS_TOKEN"
```

Balances: `GET /v1/accounts/ACCOUNT_ID/balance`. Transactions: `GET /v1/accounts/ACCOUNT_ID/transactions/sync`.

### Manage connections

```bash
beerus connections
beerus webhooks
beerus revoke CONNECTION_ID
beerus partner rotate-key myapp
```

Full API: [Beerus Connect API](api/partner/README.md).

## License

AGPL-3.0. See [LICENSE](LICENSE).
