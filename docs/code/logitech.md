# logitech

- `instance.Stop` never cuts a write to the mouse short: that work ends by itself
  and closes the mouse. `Stop` waits for it, so nothing else opens the mouse
  meanwhile.
- `instance.BatteryDevice` gives the product's name, for the log. What users read
  has the name they gave the mouse instead.
