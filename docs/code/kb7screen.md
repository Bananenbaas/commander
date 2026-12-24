# kb7screen

- `doRun` loads with `layout.LoadLayouts`, so an empty folder is an error, as it
  is for `apply`. Only Commander starts without layout files.
- `doDefaults` and `doFactoryReset` don't load the layouts: a folder with a
  mistake in a layout must not keep the user from the default settings.
