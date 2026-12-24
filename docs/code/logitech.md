# logitech

- `instance.Stop` doesn't wait for work on the mouse that already runs, and
  never cuts a write short: that work ends by itself and closes the mouse.
- `instance.BatteryDevice` gives the product's name, for the log. What users read
  has the name they gave the mouse instead.
