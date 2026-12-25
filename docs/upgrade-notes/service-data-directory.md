- **Linux, if you gave the seed service a place of its own for its data or settings** (`SEED_CONFIG_PATH`, `--config`, `--data-dir` or another `WorkingDirectory`): the service no longer starts with another data directory than `/var/lib/seed` or another settings file than `/etc/seed/seed.json`, because an update would copy and restore the wrong ones. The installation says so, and changes nothing in your directory. Your data stays where it is. To go on using it:
  1. Stop the service: `sudo systemctl stop seed`.
  2. Make your directory appear at `/var/lib/seed`: mount its disk there, or bind the directory with `sudo mount --bind /your/directory /var/lib/seed`. For a bind, add the line `/your/directory /var/lib/seed none bind,nofail,x-systemd.requires-mounts-for=/your/directory 0 0` to `/etc/fstab`, so that it is there after a restart too. The last option lets the bind wait for the disk: without the disk Seed then does not start, instead of starting on an empty directory. `nofail`, here and in the disk's own line, lets the rest of the system start without it. Do the same for the directory of your settings file at `/etc/seed`.
  3. Remove the setting you added with `sudo systemctl edit seed`.
  4. Start the service: `sudo systemctl start seed`.

  **Automatic updates fail until you have done this.** The service goes back to the release before and keeps running on your directory. After that, automatic runs leave this release alone for a week. So once you have done the steps, install it with `sudo seed update`. If that says that the update was cut short, run it once more: the first run then closed the failed update.
- **macOS, if you gave the seed service another `WorkingDirectory` in `/Library/LaunchDaemons/com.seed.plist`:** the package writes that file anew at every update, so your setting is gone after this one, and the service runs on `/usr/local/seed`. Your directory is left as it is. If you add the setting again, the service stops as soon as it starts and stays stopped; the reason is in `/usr/local/seed/logs/seed.error.log`. To go on with the data from your directory, with this release installed:
  1. Stop the service: `sudo launchctl bootout system/com.seed`.
  2. Set `WorkingDirectory` back to `/usr/local/seed`, if you changed it again.
  3. Pack your directory's data: `sudo seed backup --workdir /your/directory -o seed-data.tar.gz`.
  4. Put it in place: `sudo seed restore seed-data.tar.gz`.
  5. Start the service: `sudo launchctl bootstrap system /Library/LaunchDaemons/com.seed.plist`.
