// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	manyValues = `
# Flight *
Speed|163 m/s
Speed, or time left in quantum|163 m/s, QT 1:24
Altitude above ground|850 m
Altitude above sea level|12.4 km
Vertical speed|12 m/s
Heading|247°
G-force|1.2 G
Peak G-force|6.4 G
# Shields, hull, and fuel *
Total shields|85%
Front shield|85%
Rear shield|85%
Left shield|85%
Right shield|85%
Hull|93%
Hydrogen fuel|72%
Quantum fuel|64%
Boost fuel|85%
Boost fuel low|Yes, No
Boosting|On, Off
# Quantum travel
Quantum drive status|Off, Ready, Aligning, Traveling, Cooldown
Quantum destination|Daymar
Quantum time left|1:24
Quantum distance left|12.35 Gm
Quantum spool-up|80%
Quantum calibration|60%
# Modes and activity
Master mode|SCM, NAV, Stealth
Operator mode|Flight, Guns, Mining, Salvage, Scanning
Coupled mode|Coupled, Decoupled
Seat role|Pilot, Gunner, Crew
On foot or seated|On foot, EVA, Seated
# Weapons and countermeasures
Weapon preset|All Weapons
Weapons ready|4/4
Decoys left|48
Noise left|5
Gimbal lock|Locked, Unlocked
# Warnings and faults
Incoming missile warning|None, Minor, Major, No power
Collision warning|None, Minor, Major, No power
Shield fault|None, Minor, Major, No power
Power fault|None, Minor, Major, No power
# Ship
Landing gear|Deployed, Deploying, Retracted, Retracting
Ship lights|On, Off
Doors|Open, Closed
Ship model|Prospector
# Location and environment
Location|Lorville
Star system|Stanton
Outside temperature|21 °C
# Contracts and money
aUEC balance|1,234,567
Current objective|Deliver 3/5 boxes to Area18
Contract time left|14:32
# Health
Player health|100%
Heart rate|61 BPM
# Flight settings
Cruise control|On, Off
Speed limiter|On, Off
# Power
Power plant|On, Off
Shield power|On, Off
# Performance and network
Frames per second|120
`
	manyActions = `
# Flight
Landing gear|Toggle, Deploy, Retract
Master mode|Toggle, SCM, NAV
Quantum drive
VTOL position|Toggle, Deploy, Retract
Autoland
# Flight settings
Cruise control|Toggle, On, Off
Speed limiter|Toggle, On, Off, Faster, Slower
G-Safe|Toggle, On, Off
Proximity assist|Toggle, On, Off
Gravity compensation|Toggle, On, Off
# Power
Power plant|Toggle, On, Off
Thruster power|Toggle, On, Off
Weapon power|Toggle, On, Off
Shield power|Toggle, On, Off
Radar power|Toggle, On, Off
# Ship *
Ship lights|Toggle, On, Off
Doors|Toggle, Open, Close
Door locks|Toggle, Lock, Unlock
Night vision|Toggle, On, Off
Ask to land
Ask for cargo service
# Modes
Operator mode|Flight, Guns, Quantum, Scanning, Mining, Salvage, Refuel, Next, Previous
# Weapons and countermeasures
Gimbal lock|Toggle, Lock, Unlock
Staggered fire|Toggle, On, Off
Launch decoy
Launch noise
# Salvage and tractor beam
Salvage focus|Next, Previous, Left head, Right head, All heads
Fracture
# Danger zone
Self-destruct
Eject
Emergency exit
Jettison volatile cargo
# Emotes
Wave
Salute
Dance
Cheer
`
	manyOnes = 180
	manyDone = 190
)

var (
	notInAnID   = regexp.MustCompile(`[^a-z0-9]+`)
	mustBeHeld  = []string{"Self-destruct", "Eject", "Emergency exit"}
	stepsOn     = []string{"Next", "Previous", "Faster", "Slower"}
	valuesOfNow = object{
		"speed": object{"text": "141 m/s"}, "speed_or_time_left_in_quantum": object{"text": "141 m/s"}, "altitude_above_ground": object{"text": "2.1 km"},
		"altitude_above_sea_level": object{"text": "2.6 km"}, "vertical_speed": object{"text": "-4 m/s"}, "heading": object{"text": "081°"},
		"g_force": object{"text": "1.1 G"}, "hydrogen_fuel": object{"text": "68%"}, "quantum_fuel": object{"text": "41%"}, "boost_fuel": object{"text": "100%"},
		"boost_fuel_low": object{"text": "No"}, "track": object{"text": "Night Drive"}, "volume": object{"text": "35%"}, "quantum_drive_status": object{"picture": true},
		"quantum_destination": object{"text": ""},
	}
)

func idOf(name string) string {
	return strings.Trim(notInAnID.ReplaceAllString(strings.ToLower(name), "_"), "_")
}

func isOneOf(list []string, name string) bool {
	return strings.Contains("|"+strings.Join(list, "|")+"|", "|"+name+"|")
}

func offered(spec string, withChoices bool) []object {
	out := []object{}
	group, symbol := "", false
	for _, line := range strings.Split(strings.TrimSpace(spec), "\n") {
		if name, ok := strings.CutPrefix(line, "# "); ok {
			group, symbol = strings.CutSuffix(name, " *")
			continue
		}
		name, rest, _ := strings.Cut(line, "|")
		parts := []string{}
		if rest != "" {
			parts = strings.Split(rest, ", ")
		}
		entry := func(id, name string, more object) {
			e := object{"id": id, "name": name}
			if group != "" {
				e["group"] = group
			}
			if symbol {
				e["symbol"] = true
			}
			if withChoices && isOneOf(mustBeHeld, name) {
				e["confirm"] = true
			}
			for key, v := range more {
				e[key] = v
			}
			out = append(out, e)
		}
		if !withChoices || len(parts) == 0 {
			more := object{}
			if len(parts) > 0 {
				more["example"] = parts
			}
			entry(idOf(name), name, more)
			continue
		}
		for _, choice := range parts {
			more := object{"set": name, "choice": choice}
			if isOneOf(stepsOn, choice) {
				more["relative"] = true
			}
			entry(idOf(name+" "+choice), name+": "+strings.ToLower(choice), more)
		}
	}
	return out
}

func filledUp(list []object, group string, until int, name func(int) string, more object) []object {
	for i := 0; len(list) < until; i++ {
		e := object{"id": idOf(group + " " + name(i)), "name": name(i), "group": group}
		for key, v := range more {
			e[key] = v
		}
		list = append(list, e)
	}
	return list
}

func aPlugin(id, name string, values, actions []object) object {
	return object{"id": id, "name": name, "on": true, "asked": true, "status": "Running", "log": "", "values": values, "actions": actions, "signals": []object{}}
}

func thePlugin() object {
	values := offered(manyValues, false)
	weapons := []string{"ammo", "heat", "state"}
	values = filledUp(values, "Weapons 1 to 8", len(values)+24, func(i int) string { return fmt.Sprintf("Weapon %d %s", i/3+1, weapons[i%3]) }, object{"example": []string{"85%"}, "symbol": true})
	values = filledUp(values, "Modules", manyOnes, func(i int) string { return fmt.Sprintf("Module %d temperature", i+1) }, object{"example": []string{"41 °C"}})
	systems := "# Systems\n"
	for i := range 25 {
		systems += fmt.Sprintf("System %d|Toggle, On, Off\n", i+1)
	}
	actions := append(offered(systems, true), offered(manyActions, true)...)
	actions = filledUp(actions, "Emotes", manyDone, func(i int) string { return fmt.Sprintf("Emote %d", i+1) }, nil)
	return aPlugin("sc", "SC Link (unofficial)", values, actions)
}

func smallPlugin() object {
	return aPlugin("music", "Music", offered("Track|Night Drive\nVolume|35%\nShuffle", false), offered("Play\nPause\nRepeat|Off, One, All", true))
}

func switchedOff(p object) object { return with(with(p, "on", false), "status", "Off") }
