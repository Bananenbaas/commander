# Windows services of other programs

Some programs that come with a device install a Windows service: a part of
the program that starts with Windows and runs in the background, also while
the program itself is closed. Such a service can talk to the same device as
Commander, and then the two get in each other's way.

When Commander knows such a service, the device's page in Commander says so
while the service runs. The Advanced tab of that page shows whether the
service runs or is switched off, and is where you switch it back on. For the
G703, the mouse has to be connected. Commander never switches a service by
itself. It switches one only when you click the button for it, and only after
Windows has asked you for permission. If you refuse, nothing is changed.

The "?" button next to the service opens the section about that service on
this page.

[Gigabyte RGB Fusion](#gigabyte-rgb-fusion) is on this page too, although it
isn't a Windows service. It is a program that keeps running after you close its
window. Commander can switch it off, but not back on: you do that by opening RGB
Fusion.

## Logitech LampArray Service

### What it is

The Logitech LampArray Service came with Logitech G HUB. It starts with
Windows and runs on while G HUB is closed.

### Why Commander mentions it

While the service runs, it can leave the lighting of the G703 off: on our
mouse the lamps stayed off although the mouse was moved. You need the
service only to control Logitech devices from Windows Dynamic Lighting.

### The buttons

- **Switch the service off** stops the service. It no longer starts with
  Windows. Commander then lets the G703 control its own lighting again.
- **Switch the service back on** starts the service. It starts with Windows
  again.

### By hand

1. Open `services.msc`.
2. Look for **Logitech LampArray Service** and open it.
3. To switch it off: set its startup type to Manual and stop it. To switch
   it back on: set its startup type to Automatic and start it.

### Questions

**The lighting of my G703 stays off.**
The Logitech LampArray Service may be running. Switch it off on the G703's
Lighting tab in Commander.

**I want to control my Logitech devices from Windows Dynamic Lighting.**
Switch the service back on: Windows Dynamic Lighting needs it for Logitech
devices.

## Base Camp service

### What it is

The Base Camp service came with Mountain Base Camp. It starts with Windows
and runs in the background.

These facts were seen on one PC: Base Camp needs the service. Without it,
Base Camp opens very slowly and shows no devices.

### Why Commander mentions it

The service also talks to the DisplayPad, so buttons and pictures can fail
while it runs. Commander counts the service as a part of Base Camp: while it
runs, Commander leaves the DisplayPad to Base Camp. You need the service
only to use Base Camp.

### The buttons

- **Switch the service off** stops the service. It no longer starts with
  Windows.
- **Switch the service back on** starts the service. It starts with Windows
  again.

### By hand

1. Open `services.msc`.
2. Look for **BaseCampService** and open it.
3. To switch it off: set its startup type to Manual and stop it. To switch
   it back on: set its startup type to Automatic and start it.

### Questions

**The service is on again but Base Camp does not see my devices.**
Close Base Camp completely, also its icon in the system tray, and
start it again once the service runs. Base Camp started before the service
finds nothing.

**Base Camp opens very slowly and shows nothing.**
The service is not running. Switch it back on, then start Base Camp.

**Can I use Base Camp and Commander at the same time?**
Not for the DisplayPad. While any part of Base Camp runs (such as Base Camp
itself, its service or Makalu Monitor), Commander closes the DisplayPad and sends it
nothing. While the service runs, the DisplayPad's page in Commander says
"Commander can't use the DisplayPad." next to the service's name.
Commander's other devices are not affected. Once no part of Base Camp runs
any more, its service included, Commander takes the DisplayPad back by
itself.

**I use Base Camp only now and then.**
Leave the service switched off. When you need Base Camp, start the service
by hand in `services.msc` (open **BaseCampService** and choose Start), then
start Base Camp. Stop the service again when you are done. Started this way
it does not start with Windows.

## Gigabyte RGB Fusion

### What it is

RGB Fusion is Gigabyte's program for the lighting of a motherboard and of other
parts, such as memory. It isn't a Windows service, so you won't find it in
`services.msc`. When you close its window, it keeps running in the background,
without an icon in the system tray. It also makes an entry that starts a part of
it the next time you sign in to Windows.

### Why Commander mentions it

You don't need RGB Fusion for the lighting that Commander controls. While its
window is closed, it can keep running without getting in Commander's way, so you
can also leave it as it is. You only need it for lighting Commander doesn't
control, such as memory.

### The button

- **Switch RGB Fusion off** stops RGB Fusion and removes its entry for the next
  start of Windows. Commander then sends the motherboard the lighting you saved
  once more.

Windows asks you for permission first. If you refuse, nothing is changed.
Commander removes nothing else: RGB Fusion stays installed. While its window is
open, the button isn't there. Close the window first.

There is no button to switch RGB Fusion back on. Open RGB Fusion: it then runs
again, and starts with Windows again.

### By hand

1. Close the window of RGB Fusion.
2. Open Task Manager, go to **Details**, select **RGBFusion.exe** and choose
   **End task**.
3. Open the Registry Editor (`regedit`) and go to
   `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`.
4. Delete the value **SelLed**, if it is there. Leave the other values alone.

### Questions

**Commander says that RGB Fusion wasn't switched off.**
Commander only stops the RGB Fusion that is installed in the folder
`GIGABYTE\RGBFusion` of `Program Files (x86)`, and only removes an entry that
starts RGB Fusion from that folder. When something else is there, it changes
nothing. The reason is in Commander's log.

**Commander says that RGB Fusion isn't responding.**
RGB Fusion didn't stop within 10 seconds. Restart the PC to stop it.

**Commander says that RGB Fusion has stopped, but still starts with Windows.**
RGB Fusion no longer runs, but its entry for the next start of Windows is still
there. Use the button once more: Commander then only removes the entry. If that
doesn't work, delete the entry [by hand](#by-hand-2). The reason is in
Commander's log.

**RGB Fusion is back.**
It runs again, and starts with Windows again, once you have opened it. Switch it
off again when you are done with it.
