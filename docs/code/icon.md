# icon

## Drawing

- `trayScale`: the tray icon has no tile, because the tile is lost against a dark taskbar. The helmet is larger there, so it fills the square as other icons do.
- `helmet`: at 24 px and below, the antenna and the frame of the visor are thicker, so they stay about one pixel wide. The ball of the antenna is about one pixel at 16 px, so the lamp of `MarkLamp` is larger and has a dark ring.

## Resources

- `Manifest`: `true/pm` is for Windows before version 10 1703, which doesn't know `PerMonitorV2`.
- `Resources`: each data entry holds an address relative to the program, so each one needs a relocation (`IMAGE_REL_AMD64_ADDR32NB`).
- `verNode`: the length of a value counts characters for text and bytes for binary data.
