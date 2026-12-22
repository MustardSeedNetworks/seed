- **Linux and macOS service installs with a license, from 0.303.0 or older:** Seed now reads its license from `/etc/seed`, not from the service account's home, and runs as Free until the license is there. SNMP polling, topology and alerting are off while it does. After upgrading, move the license once. You don't need to enter the key again.
  On Linux:
  `sudo -u seed seed license move`
  `sudo systemctl restart seed`
  On macOS, run the command that Seed's banner shows, then restart Seed:
  `sudo launchctl kickstart -k system/com.seed`
- **When Seed does not use a license:** it now names the file and the fix in its log, in a banner on every page and in **Settings → Account → License**.
