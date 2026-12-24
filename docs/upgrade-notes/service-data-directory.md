- **Linux, if you gave the seed service a place of its own for its data or settings** (`SEED_CONFIG_PATH`, `--config`, `--data-dir` or another `WorkingDirectory`): the service no longer starts with another data directory than `/var/lib/seed` or another settings file than `/etc/seed/seed.json`, because an update would copy and restore the wrong ones. The installation says so, and changes nothing in your directory. Your data stays where it is. To go on using it:
  1. Stop the service: `sudo systemctl stop seed`.
  2. Make your directory appear at `/var/lib/seed`: mount its disk there, or bind the directory with `sudo mount --bind /your/directory /var/lib/seed`. Add it to `/etc/fstab`, so that it is there after a restart too. Do the same for the directory of your settings file at `/etc/seed`.
  3. Remove the setting you added with `sudo systemctl edit seed`.
  4. Start the service: `sudo systemctl start seed`.
