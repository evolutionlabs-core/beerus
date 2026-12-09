# Troubleshooting and codes

Find the message you see. Fix the cause; reset is the last step and needs the user's yes.

## Messages

| Message | What it means | What to do |
|---|---|---|
| `Beerus is not running. Start it with beerus up.` | `.beerus` exists here, nothing answers | Start `beerus up` in the background from this folder, wait for `Press Ctrl+C to stop.` |
| `.beerus holds no Beerus setup; run beerus init to make one` | Wrong folder, or never set up | Look for the folder the user set up in. Only run `beerus init` if this is meant to be a new Beerus |
| `cannot reach Postgres at HOST:PORT` | Postgres isn't running, or is elsewhere | Start Postgres, or set `BEERUS_DATABASE_URL`, then `beerus init` / `beerus up` again |
| `the CBN exited before it was ready` | Postgres went away after init | As above, then `beerus up` |
| A bank stuck in `provisioning` or `repairing`; `*.localhost` addresses don't load | The machine doesn't resolve `*.localhost`, common on Linux with only public DNS in `/etc/resolv.conf` | Check with `curl -I http://bank-a.localhost:PORT`. If the host isn't found, tell the user to add `127.0.0.1 cbn.localhost`, `connect.localhost` and one line per bank (`bank-a.localhost` ...) to `/etc/hosts`, then restart `beerus up`. Beerus doesn't edit `/etc/hosts` |
| `Bank X is repairing, so it cannot do this now.` | The bank is being rebuilt after a check failed | Wait and retry for a minute; if it persists, see the `*.localhost` row |
| `No such endpoint.` or `kind "drop-response" must be down or timeout` after an upgrade | `beerus up` is still the old version | Stop `beerus up` (with the user's OK), check `beerus version`, start it again from the same folder. Data is kept |
| `beerus up is running; stop it before using --fix` | `doctor --fix` and `reset` need Beerus stopped | Stop it first, only if the user agreed to the fix |
| `Account ... has used ₦X of its ₦Y daily limit` | Tier daily limit | Send less today, or ask to raise the tier |
| `Account ... holds ₦X and its tier allows ₦Y` | Tier balance cap | Ask to raise the tier, or deposit less |
| `Account balance is not zero` on close | Accounts close only when empty | Move the money out first, to where the user says |
| `needs a money decision` on bank close | The bank holds customer money | Ask: `--money transfer --to BANK`, `payout` or `leave` |
| `Find bank "x": not in the NIBSS directory` | Only banks in this setup exist | `beerus get banks` / `beerus nip participants` for real IDs and codes |
| `X is not available right now, so nothing was debited` | Bank down, suspended or faulted | `beerus fault list`, `beerus get banks` |

`beerus doctor` lists leftover databases; `beerus doctor --fix` drops them (stop Beerus first, and ask). `beerus reset SETUP_NAME` (the name is `metadata.name` in `.beerus/setup.yaml`, usually `beerus`) deletes everything and can't be undone.

## NIP response codes

| Code | Meaning | Typical cause |
|---|---|---|
| `00` | Success | Credited, or name enquiry found the account |
| `07` | Invalid account | Bad or closed account number |
| `25` | No record | No such account; a status check where the receiver never credited |
| `51` | Insufficient funds | Balance can't cover amount plus charges |
| `57` | Restricted | Sender closed, frozen or post-no-debit; receiver frozen |
| `61` | Over limit | Sender's daily limit, receiver's tier cap, or the bank's net debit cap |
| `91` | Unavailable | Bank or NIBSS unreachable, suspended, closed or down |
| `96` | System error | Anything else, including a reused idempotency key or NIBSS refusing |

## Transfer results

| Result | Meaning |
|---|---|
| `success` | The money arrived |
| `pending` | No answer yet. NIBSS checks after `tsq_after` (2m default); `beerus nip status SESSION_ID` checks now |
| `failed with code CODE` / `reversed` | The receiving bank refused; debit and charges were put back |
| An error, nothing debited | Refused before any money moved |

## Faults

| Command | Effect |
|---|---|
| `beerus fault down --bank B [--for 10m]` | Transfers to B refused (`91`) until cleared or expired |
| `beerus fault timeout --bank B --outcome credited\|failed\|unknown [--count N]` | The next transfer to B goes `pending`; the check finds the outcome |
| `beerus fault drop-response --bank A` | The next send from A goes through but the answer is lost |
| `beerus fault settlement-delay --bank B --for 2h` | B's transfers stay out of settlement |
| `beerus fault list` / `beerus fault clear --bank B` | See and end faults |

To see a `pending` transfer finish sooner, lower `tsq_after` with export → edit → diff → apply.
