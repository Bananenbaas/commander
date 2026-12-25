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

RGB Fusion is Gigabyte's lighting program for motherboards and other parts, such
as memory. It starts with Windows. When you close its window, it keeps running in
the background, without an icon in the system tray. It isn't a Windows service,
so you won't find it in the Windows Services list (`services.msc`).

### Why Commander mentions it

You don't need RGB Fusion for the lighting you set in Commander. You only need it
for lighting that Commander doesn't control, such as memory. While its window is
closed, RGB Fusion can keep running without getting in Commander's way. So you
can switch it off, but you don't have to.

### The button

- **Switch RGB Fusion off** stops RGB Fusion and keeps it from starting with
  Windows. The motherboard then gets the lighting you saved in Commander.

Windows first asks you to give Commander administrator rights. If you say no,
nothing changes. RGB Fusion stays installed. You don't see the button while RGB
Fusion's window is open, so close the window first.

There's no button to switch RGB Fusion back on. Just open RGB Fusion. From then
on, it starts with Windows again.

### By hand

1. Close RGB Fusion's window.
2. Open Task Manager and go to the **Details** tab. Select **RGBFusion.exe**, and
   then select **End task**.
3. Open the Registry Editor (`regedit`) and go to
   `HKEY_LOCAL_MACHINE\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\RunOnce`.
4. If you see a value named **SelLed**, delete it. Leave the other values alone.

### Questions

**Commander says that RGB Fusion wasn't switched off.**
You can find the reason in Commander's log. To open it, right-click Commander's
icon in the system tray, and then select **Open log**. RGB Fusion may be installed
in a different folder than usual. Commander can only switch it off if it's in the
folder `GIGABYTE\RGBFusion` inside `Program Files (x86)`. You can still switch it
off [by hand](#by-hand-2).

**Commander says that RGB Fusion isn't responding.**
RGB Fusion didn't stop within 10 seconds. Restart your PC to stop it.

**Commander says that RGB Fusion has stopped, but still starts with Windows.**
RGB Fusion isn't running anymore, but Windows would still start it the next time
you sign in. Select **Switch RGB Fusion off** again to fix that. If that doesn't
help, follow steps 3 and 4 of [By hand](#by-hand-2). You can find the reason in
Commander's log. To open it, right-click Commander's icon in the system tray, and
then select **Open log**.

**I switched RGB Fusion off, but it starts with Windows again.**
That happens after you open RGB Fusion. When you're done with it, close its
window. Then go to the motherboard's page in Commander and select
**Switch RGB Fusion off** again.
