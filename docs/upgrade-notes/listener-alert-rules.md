- **Built-in syslog and SNMP trap alerts are on again:** they used to stop as soon as you added a rule of your own. They are now ordinary rules, turned on for every install: syslog errors and worse, link-down traps and SNMP authentication failures.

To turn one off, use its name with an API token that has admin scope. Seed has no screen for these rules yet. This turns off link-down trap alerts:

```bash
SEED=https://localhost:8443
curl -sk -H "Authorization: Bearer $SEED_TOKEN" "$SEED/api/v1/alert-rules" |
  jq '(.rules[] | select(.name == "SNMP linkDown trap") | .enabled) = false' |
  curl -sk -X PUT -H "Authorization: Bearer $SEED_TOKEN" -H 'Content-Type: application/json' --data-binary @- "$SEED/api/v1/alert-rules"
```

The other names are `Syslog emergency`, `Syslog alert`, `Syslog critical`, `Syslog error` and `SNMP authenticationFailure trap`. To turn one back on, run the same command with `true`.
