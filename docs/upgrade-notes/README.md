# Upgrade notes

A release page opens with "Before you upgrade" when the release adds or changes
a file in this directory. The rest of the page is the version's `CHANGELOG.md`
section, breaking changes first.

Add a note in the pull request that makes one necessary: the person upgrading
has to do something, or will see something stop working. Name the file after the
change, such as `license-location.md`, and write a short list for someone who
has not read the code. Say who is affected, what happens, and the exact step or
command:

```markdown
- **Service installs with a license (Linux):** the license now lives in
  `/etc/<product>`. After upgrading, enter the key once.
```

Keep each paragraph on one line, because the release page shows every line break,
and leave out a title: the page adds "Before you upgrade".

Leave published notes in place. Only files added or changed since the previous
release are shown.

The commit still needs its `BREAKING CHANGE:` footer when it breaks something.
A release whose changelog leaves out a breaking commit is not published.
