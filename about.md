# Armbian Paste

[Armbian Paste](https://paste.armbian.com) makes it easy to share terminal logs,
code, and plain text with the Armbian community. ANSI colors are supported, so
terminal output stays readable when you share it.

## Basic Usage

Paste your text into the editor, click **Save**, and copy the URL to share it.
Anyone with the link can read the paste.

- **New** starts a new paste.
- **Duplicate & Edit** copies an existing paste into the editor so you can save
  a new version with its own URL.
- **Just Text** opens the raw text for copying or downloading.

Keyboard shortcuts use **Ctrl** on Linux and Windows, or **Cmd** on macOS:
**S** to save, **N** for a new paste, **D** to duplicate, and **Shift+R** for raw text.

## From the Console

Upload a log file and receive a shareable URL:

```bash
curl --data-binary @build.log https://paste.armbian.com/log
```

You can also pipe command output directly:

```bash
some-command 2>&1 | curl --data-binary @- https://paste.armbian.com/log
```

To create a paste that expires after one hour (when delete-after is enabled):

```bash
curl -H 'X-Delete-After: 1h' --data-binary @build.log https://paste.armbian.com/log
```

## Duration

When available, use **Delete after** before saving to choose a lifetime for your
paste. Expiration is measured from creation and is not extended by views.
Selecting **Never**, or uploading without a delete-after value, creates a paste
without a scheduled expiration.

Pastes may still be removed by the service operator. Keep your own copy of
anything you need; this service is for sharing, not permanent storage.

## Privacy

Treat every paste as public. A shareable URL is not access control. Check logs
for passwords, API tokens, private keys, and other sensitive information before
uploading them.

## Open Source

Armbian Paste is powered by Armbian Hastebin, a Go pastebin server with ANSI
rendering, derived from Haste. You can run your own instance.

- [Source code](https://github.com/armbian/hastebin-ansi)
- [Armbian](https://www.armbian.com)
- [Armbian documentation](https://docs.armbian.com)

Original Haste code by John Crepezzi; original key design by Brian Dawson.
Adapted and maintained for Armbian Paste by the Armbian Community.
