// SPDX-License-Identifier: GPL-2.0-or-later

package control

import (
	"crypto/sha256"
	"fmt"
	"image/color"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/apply"
	"github.com/Bananenbaas/commander/screen/internal/displaypad"
	"github.com/Bananenbaas/commander/screen/internal/layout"
	"github.com/Bananenbaas/commander/screen/internal/picture"
)

func TestOriginalButtonPixels(t *testing.T) {
	const icon = "../symbols/cog.png"
	for name, c := range map[string]struct {
		button  layout.Button
		kb, pad string
	}{
		"icon":   {layout.Button{Symbol: icon}, "a09b99d7265e95c30b283fa3a42cd66deace583ccdebba4976363b972c13c3d8", "6d41b7fc706f3c04d80e4c0b4c94bc004ce0fb6ca52347e95866a0b07c631da4"},
		"text":   {layout.Button{Title: "Gear"}, "7d9cc67312521193cd5522205a0c58b36736c049d730179f1e14dce192dd27bd", "ccd068c7c61f18f317a2086a49b0dc2c89ec98e0557daa1a119bcc77e88cb387"},
		"both":   {layout.Button{Title: "Gear", Symbol: icon}, "54f4192acc0f4b619acd094af5c869ff72d434cc10daaaf328a572f5422cc304", "4ed58686da066313ad3091367a096999707f979a90dee1a1989f39db32b28ce7"},
		"empty":  {layout.Button{}, "a20dae6714072d16b38213b33b47bfc847977ab6345d59e6b48bd02e5d340600", "49c46e344d604f85b979eb4682a21138e71bfe94285de6a452d4e133f08a0895"},
		"small":  {layout.Button{Title: "Gear", TitleSize: picture.SizeSmall}, "6658549443e27c0cfe4f9f7c8cb86e6b8cbff416dfa32e24265bb05f98babb61", "7d7f7bd9dbc857d79c1500cd8f6cfa846773a3e98e9a2f745e44563ea76bec22"},
		"large":  {layout.Button{Title: "Gear", TitleSize: picture.SizeLarge}, "aabdc757c1850ed3e651d48b6d1313be8c9c981394723711204ad425a65610d7", "0f2bd4822506afee311e29451788daff5b6ee12269be1cf9ab9c1c3ea3a34760"},
		"moved":  {layout.Button{Title: "Gear", TitleAt: picture.Place{Set: true, X: 0.21, Y: 0.4}}, "e2891821748597611fc4a2984362c7acbb115af58330f9649851d8be44d1fb27", "971e478de067cc4da08b10e9a1dd9783b00ba9def334312a97714fd4a5aa7f0e"},
		"value":  {layout.Button{Symbol: icon, Title: "Gear\nDown", Shows: &layout.PluginValue{Plugin: "sc", Value: "gear", Text: "Gear\n{value}"}}, "442be5bb3a92203bc84e7e804ce655b4402be4bf9d885efb49c2806e51d56de6", "62df419f42303f9ca331c99bfe0594588e7b1d4e6e61e87f07fc79c0c85efd87"},
		"dimmed": {layout.Button{Symbol: icon, Dim: true}, "a1af0c286f5d11d2f1e6aad87a417fd0c765453ec819967b383cf3669b6eb5d4", "c37562edb797d184725ddde9bac1201ba2d32f65152eaa8d86a5bcf4692afdbe"},
	} {
		b := c.button
		b.Color = color.NRGBA{G: 170, B: 255, A: 255}
		kb, err := apply.RenderButton(b)
		if err != nil {
			t.Fatal(err)
		}
		pad, err := displaypad.KeyPicture(&b)
		if err != nil {
			t.Fatal(err)
		}
		if x, y := fmt.Sprintf("%x", sha256.Sum256(kb.Pix)), fmt.Sprintf("%x", sha256.Sum256(pad.Pix)); x != c.kb || y != c.pad {
			t.Errorf("%s %s %s", name, x, y)
		}
	}
}
