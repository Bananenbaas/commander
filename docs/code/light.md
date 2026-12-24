# light

- `Effect.Render` depends only on its time and its input, and keeps nothing
  between two calls: the stream, the preview and the stored picture all render
  through it.
- `Engine` isn't safe for concurrent use.
- `maxRepeatGap`: Windows repeats a held key about every 30 ms, after a first
  delay of up to 1 s. A longer gap means that a key-up was lost, as happens
  during Alt+Tab.
- `Spec.New`: an error about one setting starts with the name of that setting
  and ": ". `newSetting` finds the setting by it, and the window then shows the
  error at that field.
