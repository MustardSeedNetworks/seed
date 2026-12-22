# Interface-down alerts

Seed raises `snmp-interface-down` for a polled port that is administratively
up (ifAdminStatus up) but not operationally up (ifOperStatus down,
lowerLayerDown, notPresent or dormant). It is a Pro alert, raised through the
SNMP anomaly engine like the other interface rules.

## Which ports Seed expects up

- **A port Seed has seen up.** Once a poll reads a port up, Seed expects it up
  from then on, across restarts: it learns this from the stored polls and from
  the alerts still open when it starts.
- **A labelled port.** Label a port to have Seed expect it up: a port with a
  description (ifAlias, `description` in IOS) raises the alert even if Seed
  has never seen it up, so a link that was already down when you added the
  switch is reported on the first poll.

An unlabelled port that has never been up is treated as unused, so a 48-port
access switch with empty ports raises nothing.

## When it clears

The alert resolves as soon as a poll reads the port up, or reads it
administratively down: shutting a port you no longer use is how to say it is
meant to be down. Clearing the description of a port that has never been up
also stops the alert, which then resolves after 30 minutes without a poll
raising it.
