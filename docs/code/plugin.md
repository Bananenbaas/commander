# plugin

## Fingerprint

- `Fingerprint` doesn't cover NTFS alternate data streams, file permissions or empty folders.
- `holdFiles` opens all files at the same time, so a plugin folder needs one handle per file. After an error it still returns the files it opened by then, and the caller releases them.

## Manager

- `Options.OnChange` is called from the Manager's own goroutines. While it waits, the plugin's messages wait too.
- `SetOn` hashes the files without holding `Manager.mu`, because a large plugin takes a moment. After that it checks that the plugin is still the same one.

## Titles

- `fitTitle` takes a title in a font that can't be read as one that fits. The error comes when the button is drawn.
