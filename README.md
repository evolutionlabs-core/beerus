<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/brand/mark-dark.svg">
    <img src="web/brand/mark-light.svg" alt="Beerus" width="88">
  </picture>
</p>

# Beerus

Beerus is a local sandbox of Nigeria's banking system. It runs banks, the NIBSS payment switch and CBN settlement, plus an open banking aggregator your app can connect to and read customer data. Build and test financial apps without real money.

<p align="center"><img src="docs/demo.gif" alt="Create banks, send money, take a bank down and link an account with Connect" width="720"></p>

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

### Upgrade

Stop `beerus up`, then:

```bash
brew update
brew upgrade --cask evolutionlabs-core/tap/beerus
beerus version
```

Start it again with `beerus up`.

## Start

Create a Beerus, start it, then print its addresses from a second terminal.

```bash
beerus init
beerus up
beerus info
```

## Try it

Two banks, one customer each, and a transfer between them. Run these in a second terminal while `beerus up` is running.

**1. Create two banks**

```bash
beerus bank create --name "Bank A"
beerus bank create --name "Bank B" --type digital
```

**2. Create a customer at each bank**

Each command prints the customer's ID. Use it in the next step.

```bash
beerus customer create --bank bank-a --name "Ada Obi" --phone 08031234567 --dob 1990-05-14
beerus customer create --bank bank-b --name "Tunde Bello" --phone 08039876543 --dob 1988-11-02
```

**3. Open an account for each customer**

Each command prints the 10-digit account number.

```bash
beerus account open --bank bank-a --customer ADA_ID --type savings
beerus account open --bank bank-b --customer TUNDE_ID --type current
```

**4. Put ₦50,000 in Ada's account**

```bash
beerus deposit ADA_ACCOUNT --bank bank-a --amount 50000
```

**5. Send ₦10,000 from Ada to Tunde**

```bash
beerus transfer --from ADA_ACCOUNT --from-bank bank-a --to TUNDE_ACCOUNT --to-bank bank-b --amount 10000 --narration "Rent"
```

**6. See the money arrive in Tunde's statement**

```bash
beerus statement TUNDE_ACCOUNT --bank bank-b
```

[Your first transfer](https://github.com/evolutionlabs-core/beerus/wiki/Your-first-transfer) shows the same steps with their output.

## Let your agent run it

Give your coding agent the [Beerus skill](https://github.com/evolutionlabs-core/beerus-skills) and it runs Beerus for you. Ask in plain words and it creates banks, moves money and builds your app against Beerus. It works with Claude Code, OpenCode, Codex, Cursor and other agents.

```bash
npx skills add evolutionlabs-core/beerus-skills -g
```

Then ask your agent:

```text
Create Bank A and Bank B, give Ada ₦50,000 at Bank A, and send ₦10,000 to Tunde at Bank B.
```

## What you can do

| I want to | Read |
|---|---|
| Create banks, customers and accounts | [Banks](https://github.com/evolutionlabs-core/beerus/wiki/Banks), [Customers and accounts](https://github.com/evolutionlabs-core/beerus/wiki/Customers-and-accounts) |
| Send money between banks | [Transfers](https://github.com/evolutionlabs-core/beerus/wiki/Transfers), [Settlement](https://github.com/evolutionlabs-core/beerus/wiki/Settlement) |
| Connect my application to a sponsor bank | [Businesses](https://github.com/evolutionlabs-core/beerus/wiki/Businesses), [Webhooks](https://github.com/evolutionlabs-core/beerus/wiki/Webhooks) |
| Make a bank go down or a transfer time out | [Faults](https://github.com/evolutionlabs-core/beerus/wiki/Faults) |
| Read a customer's accounts from my app | [Connect](https://github.com/evolutionlabs-core/beerus/wiki/Connect) |
| Save and share a setup | [Setup file](https://github.com/evolutionlabs-core/beerus/wiki/Setup-file) |

`beerus info` prints every address, including each bank's business API. `beerus help` lists every command, and `beerus <command> --help` shows its flags.

## Documentation

The [wiki](https://github.com/evolutionlabs-core/beerus/wiki) has the full guides and reference:

- [CLI commands](https://github.com/evolutionlabs-core/beerus/wiki/CLI-commands)
- [Business API](https://github.com/evolutionlabs-core/beerus/wiki/Business-API)
- [Webhook events](https://github.com/evolutionlabs-core/beerus/wiki/Webhook-events)
- [Error codes](https://github.com/evolutionlabs-core/beerus/wiki/Error-codes)
- [Environment variables](https://github.com/evolutionlabs-core/beerus/wiki/Environment-variables)
- [Troubleshooting](https://github.com/evolutionlabs-core/beerus/wiki/Troubleshooting)
- [Connect API](api/partner/README.md)

## See it in an app

[Beerus Fintech](https://github.com/evolutionlabs-core/beerus-fintech) is an example fintech that runs on Beerus. Use it to see how an app plugs in.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

AGPL-3.0. See [LICENSE](LICENSE).
