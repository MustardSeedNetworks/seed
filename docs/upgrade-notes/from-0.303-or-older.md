**From 0.303.0 or older** (already done if you upgraded to 0.304.0 and followed its notes):

- **Service installs with a license (Linux and other platforms):** Seed now reads its license from the system config directory (`/etc/seed` on Linux), not from the service account's home. After upgrading, enter the key once, or Seed runs as Free, with SNMP polling, topology and alerting off:
  `sudo -u seed seed license activate -k <KEY>`
- **Windows:** enter your stored secrets once more after upgrading: SNMP communities and passwords, device passwords, API keys and tokens. Versions before 0.304.0 never saved the key that protects them, so they were lost at every service restart. They are kept from now on.
- **License folder permissions:** a license stored in a directory that other accounts can write to now counts as unreadable, and Seed runs as Free.
- **Seed now refuses to start** when it can't open its database or use its credential key. It leaves the files untouched and names the file and the fix. Versions before 0.304.0 could start with an empty database.
- **Large databases:** the first start after upgrading removes old indexes and can take several minutes. A 15 GB database took about five and a half. Later starts are much faster.
