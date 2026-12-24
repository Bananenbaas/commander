# startenv

- `start`: holds the values from before the init of go-webview2, which sets the five variables in every process that links it. Go initializes packages that are ready in the order of their import paths, so this package's path must sort before `github.com/wailsapp/go-webview2`, and it must import nothing that imports that library.
- `Restore`: for the tray only. The window needs the values go-webview2 sets: they keep outside settings and the registry away from its browser.
