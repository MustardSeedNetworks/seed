- **Linux and macOS service installs licensed before 0.304.0, even if you already run 0.304.0:** since 0.304.0, Seed reads its license from `/etc/seed`, not from the service account's home, and runs as Free until the license is there. SNMP polling, topology and alerting are off while it does. After upgrading, move the license once, unless you have entered the key again since.
  On Linux:
  `sudo -u seed seed license move`
  `sudo systemctl restart seed`
  On macOS, run the command that Seed's banner shows, then restart Seed:
  `sudo launchctl kickstart -k system/com.seed`
- **When Seed does not use a license:** it now names the file and the fix in its log, in a banner on every page and in **Settings → Account → License**.
