# Turning off the maker's software

Commander and the maker's software shouldn't control the same device at the same
time. While that software is running, Commander doesn't use the device and tells
you so in its window. When you close the software, Commander starts using the
device again.
You can keep the maker's software installed and start it whenever you need
it, for instance for a firmware update.

This page lists, per maker, what to close and how to keep it from starting
by itself. A device added to Commander gets its section here. The Windows
services that Commander shows on a device's page, and RGB Fusion, are explained
in [`vendor-services.md`](vendor-services.md).

## Turtle Beach Swarm II (KB7)

- Close Swarm II, and also its device service (`Turtle Beach Device
  Service`).
- Swarm II is still needed for firmware updates of the KB7.

## Logitech G HUB (G703)

- Close G HUB (also its icon in the system tray) to change the G703 in
  Commander.
- The mouse keeps what Commander stored in its memory either way, also with
  G HUB running and on another computer.

## Mountain Base Camp (DisplayPad)

1. Quit Base Camp (its icon in the system tray), and `Makalu Monitor`
   if it runs.
2. Turn off its start with Windows: Task Manager, Startup apps, Base Camp,
   Disable.
3. Open `services.msc`, open `BaseCampService`, set its startup type to
   Manual and stop it.

To use Base Camp again, start the service and then Base Camp; Commander lets
go of the DisplayPad as long as any part of it runs.

## Gigabyte RGB Fusion (X570 AORUS MASTER)

- To set the motherboard's lighting in Commander, close RGB Fusion's window.
  Minimizing it isn't enough.
- Once the window is closed, the lighting you saved in Commander comes back by
  itself.
- RGB Fusion keeps running in the background after you close its window, without
  an icon in the system tray. That's fine: you don't have to stop it.
- After you sign in to Windows, your motherboard may show RGB Fusion's colors for
  a moment. Commander then puts your lighting back.
- If you'd rather stop RGB Fusion, close its window first. Then go to the
  motherboard's page in Commander and select **Turn RGB Fusion off**, the
  button with the power symbol. After that, RGB Fusion doesn't start with Windows
  anymore. If you open RGB Fusion later, it starts with Windows again.
- If the page tells you that RGB Fusion still starts with Windows, select
  **Turn RGB Fusion off** again.
