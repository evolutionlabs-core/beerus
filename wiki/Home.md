Beerus is a local sandbox of Nigeria's banking system. It runs banks, the NIBSS payment switch and CBN settlement, plus an open banking aggregator your app can connect to. Build and test financial apps without real money.

## Start

```bash
brew install evolutionlabs-core/tap/beerus
beerus init
beerus up
```

Then follow [Your first transfer](Your-first-transfer).

## What you can do

| I want to                                         | Read                                   |
| ------------------------------------------------- | -------------------------------------- |
| Create banks, customers and accounts              | [Banks](Banks), [Customers and accounts](Customers-and-accounts) |
| Send money between banks                          | [Transfers](Transfers)                 |
| Connect my fintech to a sponsor bank              | [Businesses](Businesses), [Webhooks](Webhooks) |
| Make a bank go down or a transfer time out        | [Faults](Faults)                       |
| Read a customer's accounts from my app            | [Connect](Connect)                     |
| Save and share a setup                            | [Setup file](Setup-file)               |

## See it in an app

[Beerus Fintech](https://github.com/evolutionlabs-core/beerus-fintech) is an example fintech that runs on Beerus. Use it to see how an app plugs in, and to try faults before you try them on your own.

## What's new

[0.4.0](Release-0.4.0): the business API, webhooks and new faults.

Pages are for the latest release. A feature added after 0.4.0 says **Since 0.x.0**.
