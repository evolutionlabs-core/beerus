Make a bank go down, a transfer time out, an answer go missing or settlement wait. Each fault applies to one bank. `beerus fault list` shows what's active and `beerus fault clear --bank BANK` ends it.

## Time out a transfer

```bash
beerus fault timeout --bank bank-b --outcome failed
```

The next transfer to Bank B times out. `--outcome` says what really happened: `credited`, `failed` or `unknown`. `--count` times out more than one.

### Find out sooner

After a timeout, NIBSS checks what happened after `tsq_after`, 2 minutes by default. To test faster, lower it in your setup file:

```bash
beerus export -o setup.yaml
```

Set `tsq_after: 20s` under `spec.nip`, then:

```bash
beerus apply -f setup.yaml
```
