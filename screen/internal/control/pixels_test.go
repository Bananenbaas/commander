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
		"icon":   {layout.Button{Symbol: icon}, "a09b99d7265e95c30b283fa3a42cd66deace583ccdebba4976363b972c13c3d8", "6871ecde80591d4c04f2f9fcdc5afefbaa9fd4a07e3b92c8eb6e259839ffed94"},
		"text":   {layout.Button{Title: "Gear"}, "7d9cc67312521193cd5522205a0c58b36736c049d730179f1e14dce192dd27bd", "b32a4575f8a0c337bbc73f49f9da645390b98e5dc1dc34241098ced4c562803a"},
		"both":   {layout.Button{Title: "Gear", Symbol: icon}, "54f4192acc0f4b619acd094af5c869ff72d434cc10daaaf328a572f5422cc304", "6b589f0355fbe46f5800b02065d34d5d46c638360848dfc1927ca4124a0cd4f4"},
		"empty":  {layout.Button{}, "a20dae6714072d16b38213b33b47bfc847977ab6345d59e6b48bd02e5d340600", "69160109a4fd81cef5fbf4df41199583b9da37b454f9403fc7ddcce3ea22ce48"},
		"small":  {layout.Button{Title: "Gear", TitleSize: picture.SizeSmall}, "6658549443e27c0cfe4f9f7c8cb86e6b8cbff416dfa32e24265bb05f98babb61", "96ac3c37750a4ba8daca6d208a93affde42e3207a957d96764dca5aeca1b4269"},
		"large":  {layout.Button{Title: "Gear", TitleSize: picture.SizeLarge}, "aabdc757c1850ed3e651d48b6d1313be8c9c981394723711204ad425a65610d7", "6a974e348cd6d98ec22ca8ca914131fe70b18bf2f0c3a10ac18a906e42caf37d"},
		"moved":  {layout.Button{Title: "Gear", TitleAt: picture.Place{Set: true, X: 0.21, Y: 0.4}}, "e2891821748597611fc4a2984362c7acbb115af58330f9649851d8be44d1fb27", "971e478de067cc4da08b10e9a1dd9783b00ba9def334312a97714fd4a5aa7f0e"},
		"value":  {layout.Button{Symbol: icon, Title: "Gear\nDown", Shows: &layout.PluginValue{Plugin: "sc", Value: "gear", Text: "Gear\n{value}"}}, "442be5bb3a92203bc84e7e804ce655b4402be4bf9d885efb49c2806e51d56de6", "85482a3a76793ec5d52a2d47d0c3195217711f0ef9551c78fc819c36fd77693c"},
		"dimmed": {layout.Button{Symbol: icon, Dim: true}, "a1af0c286f5d11d2f1e6aad87a417fd0c765453ec819967b383cf3669b6eb5d4", "73d02cc1533b398e053c3049931171bb9cbb60aa176a32e52f3e7509140208b1"},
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
