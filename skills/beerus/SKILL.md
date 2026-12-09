---
name: beerus
description: Do banking tasks on Beerus, the local Nigerian banking system in this project. Use it for any request to deposit, withdraw, transfer or send money, pay someone, check a balance or statement, add a customer, open, close or upgrade an account, or create or close a bank, when the project has a `.beerus` folder or a `beerus` command: those banks (Bank A, Bank B and so on) are Beerus banks the user controls, so act on them with `beerus` and never tell the user to use a real bank's app. Also use it whenever the user mentions Beerus, NIP transfers, NIBSS, CBN settlement, kobo amounts, a pool account, virtual accounts, Beerus webhooks or Connect, or writes code for a fintech, payout, wallet or open banking flow against a local bank.
---

# Beerus

Beerus runs Nigerian banks, NIBSS, the CBN and an open banking aggregator (Connect) on this machine. No real money moves, but state is real: what you change stays changed, so treat it like a production system the user owns.

## Gotchas

- **Run every command from the folder that holds `.beerus`** (or pass `--dir`). `beerus init` or `beerus up` in another folder makes a second, empty Beerus.
- **`beerus up` is a server that must keep running.** A foreground `beerus up` that your tool kills, or one in a shell that exits, stops every bank. Start it exactly like this, then run `beerus get banks` until every bank is `active`, and leave it running:

  ```bash
  nohup beerus up > beerus-up.log 2>&1 &
  ```
- **The CLI takes naira; the APIs and webhooks take kobo** in fields ending `_minor` (`amount_minor: 1000000` is ₦10,000). Convert once and say which unit you used.
- **Nothing moves on its own and there is no clock to skip.** A `pending` transfer is settled by NIBSS after `tsq_after` (2 minutes by default); `beerus nip status SESSION_ID` checks it now. Pending is not failure: never send it again.
- **A lost answer means the money may have moved.** `... sent no answer ... The key is idk_...`: rerun the same command with `--idempotency-key` set to that key to get the real result.
- **Banks have an ID and a NIP code.** `--bank`, `--from-bank` and `--to-bank` take the ID (`bank-b`); `beerus nip name-enquiry` and the business API take the 6-digit NIP code. `beerus nip participants` maps one to the other.
- **Use `--json` when you need an ID, a balance or `next_cursor`** from the output. The text output is for people.
- **Lists are paged.** `customers`, `accounts` and `statement` show one page; follow `next_cursor` (`--json`) before saying something is missing.
- **Use `beerus`, never the banks' databases or the files in `.beerus`.** Reading or editing them directly gives wrong answers and breaks state. To change the setup, export it to a file outside `.beerus` (see Common tasks).
- **`beerus use BANK` opens an interactive shell a tool call can't drive.** Pass `--bank` on every command.
- **The installed binary wins.** If a flag here fails, read `beerus COMMAND --help` and `beerus version`.

## Start by looking

```bash
beerus get banks      # running? which banks? all active?
beerus info           # addresses, partner apps, the Connect webhook key
```

- `Beerus is not running. Start it with beerus up.`: set up but stopped. Start it as in Gotchas, then check every bank is `active`.
- `.beerus holds no Beerus setup; run beerus init`: nothing here yet. `beerus init` once, then `beerus up`.
- A bank stuck in `provisioning` or `repairing`: read `references/troubleshooting.md`.

When a command errors with a message you don't understand, or a transfer ends `failed` or `reversed` with a code, read `references/troubleshooting.md` before guessing.

## Money rules

- **A transfer between two banks (NIP) charges the sender on top of the amount** (fee, VAT, stamp duty), so an account can't send its whole balance. Get the charges from `beerus transfer ... --dry-run`; never compute them. Same-bank transfers are free.
- **Account tiers:** tier 1 sends or withdraws ₦50,000 a day and holds at most ₦300,000; tier 2 ₦200,000 and ₦500,000; tier 3 ₦5,000,000 a day, no cap. Charges don't count toward the daily limit. A business's pool account has no limit.

## When a limit or rule blocks the task

Beerus errors name the fix with numbers (`send ₦10,000.00 or less today`, `move it to a higher tier first`). Then:

- If the fix is plainly within what the user asked, do it and say so.
- If it changes something they didn't ask to change (a tier, which account pays, what happens to a closing bank's money), ask, with the exact fix in the question: "Account 0000000012 is tier 1 and holds at most ₦300,000. Move it to tier 2 so the ₦400,000 deposit fits?"
- Never work around it quietly by splitting amounts or picking other accounts, and never stop without saying why.

## Commands that destroy state

Ask once and wait for a yes before any of these, naming what will be lost ("This drops every bank, customer and balance in this Beerus. Go ahead?"). Ask even when the request implies it ("start over", "wipe it"); skip the question only if they already said yes to that step.

- `beerus reset SETUP_NAME`: drops every database and clears `.beerus`
- `beerus bank purge BANK`: deletes a bank with its customers and statements
- `beerus bank close BANK --money ...`: moves or freezes every customer's money
- `beerus apply --prune`: removes banks and partners missing from the file
- `beerus doctor --fix`: drops databases it thinks are leftovers
- `beerus business rekey`, `beerus partner rotate-key`: the old key stops working at once

A broken Beerus is rarely a reason to reset: check `beerus get banks`, `beerus doctor` and `references/troubleshooting.md` first.

## Common tasks

```bash
beerus bank create --name "Bank A"                          # id bank-a
beerus customer create --bank bank-a --name "Ada Obi" --phone 08031234567 --dob 1990-05-14
beerus account open --bank bank-a --customer CUS_ID --type savings [--tier 2]
beerus deposit ACCOUNT --bank bank-a --amount 50000
beerus transfer --from ACCOUNT --from-bank bank-a --to ACCOUNT --to-bank bank-b --amount 10000 --narration "Rent"
beerus accounts --bank bank-a --customer CUS_ID            # balances
beerus statement ACCOUNT --bank bank-a
beerus export -o setup.yaml && beerus diff -f setup.yaml && beerus apply -f setup.yaml   # change banks, partners, tsq_after
```

- **Closing:** an account closes only at zero balance, and a customer only with no open accounts. Move the money out first (where the user says), then close the account, then the customer.
- **Faults** (`beerus fault down|timeout|drop-response|settlement-delay`) are for testing failures. Clear them with `beerus fault clear --bank BANK` afterwards unless the user wants them kept.
- For any command or flag not shown here, read `references/cli.md`: it has every command's exact usage and options.

**After every change, verify it:** read the result back (`beerus accounts`, `beerus statement`, `beerus get banks`) and fix anything that doesn't match before you answer. For money movements, report Beerus's own figures: amount, each charge, total debit, new balance and session ID.

## Writing code against Beerus

Before writing code that calls a business API or Connect, or receives webhooks, read `references/business-api.md`. The mistakes it prevents:

- **Secrets:** `beerus business add` and `beerus partner add` print the key or secret once. Put it in `.env`, make sure `.env` is in `.gitignore`, and read it from the environment. Never hard-code or commit it.
- **URLs:** use the URLs `beerus business add` and `beerus info` print; ports differ per machine.
- **Webhooks:** verify the Ed25519 signature over the raw request bytes before parsing JSON, answer 2xx only after storing the event, and dedupe on `webhook-id`.
- **Payouts:** every `POST /transfers` needs an `Idempotency-Key`: one key per intended payment, reused only when retrying that same payment. Never derive it from the amount or account, or a real second payment is swallowed.
- **Funding:** a new pool account is empty. Send money in with `beerus transfer` from another bank; only an interbank (NIP) transfer sends a `transfer.credited` webhook.

Then run what you wrote against the live Beerus and show the result.
