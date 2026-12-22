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
