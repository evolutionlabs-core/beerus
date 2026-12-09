Two banks, a customer at each, and ₦10,000 from one to the other. Start Beerus first: see [Install](Install).

## 1. Create two banks

```bash
beerus bank create --name "Bank A"
beerus bank create --name "Bank B"
```

## 2. Create a customer at each bank

```bash
beerus customer create --bank bank-a --name "Ada Obi" --phone 08031234567 --dob 1990-05-14
beerus customer create --bank bank-b --name "Tunde Bello" --phone 08039876543 --dob 1988-11-02
```

Each prints the customer's ID.

## 3. Open an account for each

```bash
beerus account open --bank bank-a --customer ADA_ID --type savings
beerus account open --bank bank-b --customer TUNDE_ID --type current
```

Each prints a 10-digit account number.

## 4. Give Ada some money

```bash
beerus deposit ADA_ACCOUNT --bank bank-a --amount 50000
```

## 5. Send ₦10,000 to Tunde

```bash
beerus transfer --from ADA_ACCOUNT --from-bank bank-a --to TUNDE_ACCOUNT --to-bank bank-b --amount 10000 --narration "Rent"
```

It goes through NIBSS like a real NIP transfer. Ada pays the NIP fee, VAT and stamp duty.

## 6. See it arrive

```bash
beerus statement TUNDE_ACCOUNT --bank bank-b
```

## Next

- Send to many banks, check a transfer or look up a name: [Transfers](Transfers)
- Connect your own app as a fintech: [Businesses](Businesses)
- Make a bank go down or a transfer time out: [Faults](Faults)
