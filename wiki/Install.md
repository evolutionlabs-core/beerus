## 1. Install Postgres

Beerus keeps its data in Postgres 17.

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

## 2. Install Beerus

```bash
brew install evolutionlabs-core/tap/beerus
```

Or download it from [Releases](https://github.com/evolutionlabs-core/beerus/releases).

## 3. Start it

```bash
beerus init
beerus up
```

`beerus init` creates a `.beerus` folder in the current folder. Run every `beerus` command from that folder. `beerus up` keeps running, so use a second terminal for the rest.

```bash
beerus info
```

prints the addresses of everything Beerus is running.

Next: [Your first transfer](Your-first-transfer).

## Check or remove it

```bash
beerus doctor
beerus reset beerus
```

`doctor` checks your install. `reset` deletes every database this Beerus created and clears `.beerus`. It can't be undone.
