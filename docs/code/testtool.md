# testtool

- `ShowFile` gives Explorer its command line whole (`SysProcAttr.CmdLine`):
  Explorer wants the quotes only around the path, after the comma, and
  `os/exec` would put them around the whole argument.
- `ShowFile` doesn't look at Explorer's exit code, because it says nothing about
  whether the window opened.
