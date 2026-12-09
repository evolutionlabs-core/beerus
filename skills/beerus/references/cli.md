# Beerus commands

The exact usage and options of every command, from `beerus COMMAND --help` of beerus 0.1.0. If the installed version differs, its `--help` wins.

In a tool call always pass `--bank` (and `--from-bank`, `--to-bank` on transfers): "the session bank" means the one chosen in an interactive `beerus use` shell, which a tool call doesn't have. Add `--json` when you need an ID, a balance or `next_cursor` from the output.

### `beerus up [options]`

Start Beerus and apply your setup.

- `--dir DIR`: State directory (default .beerus)
- `-f FILE`: Setup FILE to start from or apply
- `--prune`: Remove banks and partners that are not in the file

### `beerus bank list [options]`

List banks and their state.

- `--state STATE`: Only banks in this state: active, suspended, provisioning, repairing or closed

### `beerus bank create --name NAME [options]`

Create a bank.

- `--id ID`: Bank ID, derived from the name when empty
- `--name NAME`: Bank name
- `--settles-through BANK`: Bank that a microfinance bank settles through
- `--type TYPE`: Bank type: commercial, digital or microfinance (default commercial)

### `beerus bank suspend <id>`

Suspend a bank.


### `beerus bank resume <id>`

Resume a suspended bank.


### `beerus bank close <id> [options]`

Close a bank and decide what happens to its money.
 --customer ID=CHOICE   Choice for one customer as ID=CHOICE, such as cus_1=payout (repeatable)
- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON
- `--money CHOICE`: Choice for customers' money: transfer, payout or leave
- `--settle-now`: Run an extra NIP settlement session
- `--to BANK`: Bank that receives transferred money
- `--wait DURATION`: How long to wait for the bank to finish; 0 does not wait (default 5m0s)
- `--yes`: Skip the typed confirmation

### `beerus bank purge <id> [options]`

Delete a bank and its database.
 --customer ID=CHOICE   Choice for one customer as ID=CHOICE, such as cus_1=payout (repeatable)
- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON
- `--money CHOICE`: Choice for customers' money: transfer, payout or leave
- `--settle-now`: Run an extra NIP settlement session
- `--to BANK`: Bank that receives transferred money
- `--wait DURATION`: How long to wait for the bank to finish; 0 does not wait (default 5m0s)
- `--yes`: Skip the typed confirmation

### `beerus customer create --name NAME --phone PHONE --dob YYYY-MM-DD [options]`

Create a customer.

- `--bank BANK`: Bank ID; the session bank when empty
- `--dob DATE`: Date of birth, as YYYY-MM-DD
- `--json`: Print the API response as JSON
- `--name NAME`: Customer's full name
- `--password PASSWORD`: Online banking password
- `--password-stdin`: Read the online banking password from stdin
- `--phone PHONE`: Phone number
- `--username USERNAME`: Online banking username

### `beerus customer close <id> [options]`

Close a customer.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus account open --customer ID --type current|savings [--tier 1|2|3] [options]`

Open a current or savings account.

- `--bank BANK`: Bank ID; the session bank when empty
- `--customer ID`: Customer ID
- `--json`: Print the API response as JSON
- `--tier TIER`: KYC tier: 1, 2 or 3 (default 1)
- `--type TYPE`: Account type: current or savings

### `beerus account close <nuban> [options]`

Close an account.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus account tier <nuban> --tier 1|2|3 [options]`

Move an account to another KYC tier.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON
- `--tier TIER`: New KYC tier: 1, 2 or 3

### `beerus business add --name NAME [--webhook-url URL] [options]`

Add a business with a pool account and an API key.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON
- `--name NAME`: Business name, shown on name enquiry
- `--webhook-url URL`: URL where transfer webhooks are sent

### `beerus business list [options]`

List a bank's businesses.

- `--bank BANK`: Bank ID; the session bank when empty
- `--cursor CURSOR`: The next_cursor from the last page
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus business rekey <id> [options]`

Issue a new API key for a business.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus business webhooks [replay <id>] [options]`

List webhooks sent to businesses, or send one again.

- `--bank BANK`: Bank ID; the session bank when empty
- `--cursor CURSOR`: The next_cursor from the last page
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus business remove <id> [options]`

Remove a business whose pool account is empty.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus transfer --from NUBAN --to NUBAN --amount NAIRA [options]`

Send money between accounts over NIP.

- `--amount NAIRA`: Amount in naira, such as 25000 or 2500.50
- `--dry-run`: Show the fee, VAT, stamp duty and total debit without sending
- `--from NUBAN`: NUBAN of the account to pay from
- `--from-bank ID`: Bank ID of the paying account; the session bank when empty
- `--idempotency-key KEY`: Key that makes a rerun safe after a timeout; a new one is made when empty
- `--json`: Print the API response as JSON
- `--narration TEXT`: Text shown on the transfer
- `--to NUBAN`: NUBAN of the account to pay into
- `--to-bank ID`: Bank ID of the receiving account; the paying bank when empty

### `beerus nip status <session_id> [options]`

Check a NIP session with NIBSS now.

- `--json`: Print the API response as JSON

### `beerus nip settle-now [options]`

Settle open NIP sessions now.

- `--json`: Print the API response as JSON

### `beerus nip name-enquiry <bank_code> <nuban> [options]`

Look up the name on an account.

- `--json`: Print the API response as JSON

### `beerus nip participants [options]`

List the banks in the NIP directory.

- `--json`: Print the API response as JSON

### `beerus nip positions [options]`

Show each bank's NIP position.

- `--json`: Print the API response as JSON

### `beerus nip settlement [options]`

Check that NIP settlement balances.

- `--json`: Print the API response as JSON

### `beerus init [options]`

Check Postgres and set up Beerus.

- `--cbn-port PORT`: CBN port (default 7446)
- `--connect-control-port PORT`: Connect control port; the first free port from 7482 when 0
- `--control-port PORT`: Control API port (default 7480)
- `--dir DIR`: State directory (default .beerus)
- `-f FILE`: Setup FILE to start from
- `--health-port PORT`: Health port of the cbn container (default 7490)
- `--nibss-port PORT`: NIBSS port (default 7481)
- `--partner-port PORT`: Partner API port; banks take the next free ports (default 7443)
- `--widget-port PORT`: Widget port (default 7444)

### `beerus apply [options]`

Apply the setup file to the running Beerus.
 --customer ID=CHOICE   Choice for one customer as ID=CHOICE, such as cus_1=payout (repeatable)
- `--dir DIR`: State directory (default .beerus)
- `-f FILE`: Setup FILE; defaults to setup.yaml in the state directory
- `--json`: Print the API response as JSON
- `--money CHOICE`: Choice for customers' money: transfer, payout or leave
- `--prune`: Remove banks and partners that are not in the file
- `--settle-now`: Run an extra NIP settlement session for banks that are closing or being removed
- `--to BANK`: Bank that receives transferred money
- `--wait DURATION`: How long to wait for the changes to finish; 0 does not wait (default 5m0s)

### `beerus diff [options]`

Show what apply would change.

- `--dir DIR`: State directory (default .beerus)
- `-f FILE`: Setup FILE; defaults to setup.yaml in the state directory
- `--json`: Print the API response as JSON

### `beerus get banks|partners [options]`

List banks or partners.

- `--cursor CURSOR`: The next_cursor from the last page
- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus describe bank|partner <id> [options]`

Show one bank or partner in detail.

- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON

### `beerus export [options]`

Write the running setup as a file.

- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON
- `-o FILE`: Write the setup to this FILE instead of printing it

### `beerus verify [options]`

Print the hash of the applied setup.

- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the API response as JSON

### `beerus reset <setup-name> [options]`

Drop the databases and clear the state directory.

- `--dir DIR`: State directory (default .beerus)
- `--json`: Print the dropped databases as JSON

### `beerus customers [options]`

List a bank's customers.

- `--bank BANK`: Bank ID; the session bank when empty
- `--cursor CURSOR`: The next_cursor from the last page
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus accounts [options]`

List a bank's accounts.

- `--bank BANK`: Bank ID; the session bank when empty
- `--cursor CURSOR`: The next_cursor from the last page
- `--customer CUSTOMER`: Only this customer's accounts, by customer ID
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus deposit <nuban> --amount NAIRA [options]`

Put cash into an account.

- `--amount NAIRA`: Amount in naira, such as 5000 or 5000.50
- `--bank BANK`: Bank ID; the session bank when empty
- `--idempotency-key KEY`: Key that makes a rerun safe after a timeout; a new one is made when empty
- `--json`: Print the API response as JSON

### `beerus withdraw <nuban> --amount NAIRA [options]`

Take cash out of an account.

- `--amount NAIRA`: Amount in naira, such as 5000 or 5000.50
- `--bank BANK`: Bank ID; the session bank when empty
- `--idempotency-key KEY`: Key that makes a rerun safe after a timeout; a new one is made when empty
- `--json`: Print the API response as JSON

### `beerus statement <nuban> [options]`

Show an account's statement.

- `--bank BANK`: Bank ID; the session bank when empty
- `--cursor CURSOR`: The next_cursor from the last page
- `--from DATE`: First date, as YYYY-MM-DD
- `--json`: Print the API response as JSON
- `--limit NUMBER`: Page size, a number from 1 to 1000
- `--to DATE`: Last date, as YYYY-MM-DD

### `beerus partner add <id> --redirect-uri URL [options]`

Register a partner app.

- `--dir DIR`: State directory (default .beerus)
- `--legal-name NAME`: Legal name shown on the consent screen
- `--name NAME`: App name shown on the consent screen
- `--purpose PURPOSE`: Purpose shown on the consent screen
- `--redirect-uri URL`: URL where the widget sends the browser back to (repeatable)
- `--webhook-url URL`: URL where webhooks are sent

### `beerus partner list [options]`

List partner apps.

- `--dir DIR`: State directory (default .beerus)

### `beerus partner rotate-key <id> [options]`

Issue a new secret for a partner app.

- `--dir DIR`: State directory (default .beerus)

### `beerus partner remove <id> [options]`

Remove a partner app.

- `--dir DIR`: State directory (default .beerus)

### `beerus registry list [options]`

List registered clients.


### `beerus registry add-client <id> --cert-cn CN --public-key FILE --redirect-uri URL [options]`

Register a client.

- `--cac CAC`: CAC number
- `--cert-cn ID`: ID the client sends in the Beerus-Caller header
- `--legal-name NAME`: Legal name
- `--name NAME`: Brand name
- `--public-key FILE`: PEM file with the client's EC P-256 public key, used to check its private_key_jwt
- `--redirect-uri URL`: URL where the bank sends the browser back to (repeatable)

### `beerus registry consents [options]`

List consent changes.

- `--bank BANK`: Only consent changes recorded by this bank

### `beerus connections`

List partner connections.


### `beerus revoke <connection-id>`

Revoke a connection at the bank.


### `beerus sync`

Sync all connections now.


### `beerus webhooks list [options]`

List recent webhook deliveries.

- `--cursor CURSOR`: The next_cursor from the last page
- `--limit NUMBER`: Page size, a number from 1 to 1000

### `beerus webhooks replay <delivery-id>`

Send a webhook delivery again.


### `beerus fault down [options]`

Take a bank down.

- `--bank BANK`: Bank ID; the session bank when empty
- `--for DURATION`: Duration of the fault, such as 1h; the bank stays down until cleared when left out
- `--json`: Print the API response as JSON

### `beerus fault timeout --outcome credited|failed|unknown [options]`

Make transfers time out.

- `--bank BANK`: Bank ID; the session bank when empty
- `--count NUMBER`: Number of transfers that time out; the next one when left out
- `--json`: Print the API response as JSON
- `--outcome OUTCOME`: What really happened to a timed-out transfer: credited, failed or unknown

### `beerus fault drop-response [options]`

Let the next transfer go through but drop its answer.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus fault settlement-delay --for DURATION [options]`

Hold a bank's settlement for a while.

- `--bank BANK`: Bank ID; the session bank when empty
- `--for DURATION`: How long to hold the bank's settlement, a duration such as 2h
- `--json`: Print the API response as JSON

### `beerus fault list [options]`

List active faults.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus fault clear [options]`

Clear active faults.

- `--bank BANK`: Bank ID; the session bank when empty
- `--json`: Print the API response as JSON

### `beerus info [options]`

Show addresses and partner apps.

- `--dir DIR`: State directory (default .beerus)

### `beerus doctor [options]`

Find and clean up leftovers.

- `--dir DIR`: State directory (default .beerus)
- `--fix`: Drop leftover databases and forget banks that no longer exist

### `beerus version`

Print the version.

