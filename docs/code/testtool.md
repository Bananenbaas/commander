# testtool

- `Typed` leaves out paths and then serial numbers. Hide the names of the user
  before it: a path or a serial number that is gone can take half a name with it.
- `Serials` keeps names that only look like a serial number: `razerModel`, and
  `chipVersion` for the name of AMD's cooler light.

- `ShowFile` gives Explorer its command line whole (`SysProcAttr.CmdLine`):
  Explorer wants the quotes only around the path, after the comma, and
  `os/exec` would put them around the whole argument.
- `ShowFile` doesn't look at Explorer's exit code, because it says nothing about
  whether the window opened.
