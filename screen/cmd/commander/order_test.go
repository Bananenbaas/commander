// SPDX-License-Identifier: GPL-2.0-or-later

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const sharedType, sharedName = "commanderRun", "c"

var orderSteps = strings.Fields(`
	runService self portableStart parseStart outsideFor setupMain appdata.SetPortable windowMain startenv.Restore
	appdata.OpenLog boxLogOK.Store panics.SetLog switchMarked messageBox takeOverSettings startLogSettings
	out.board newRegistry appdata.LoadFollow gameswitch.New
	startUnlessSwitching newWithRetry supervisor.New sup.Dir plugin.New own.start own.startOld own.notStarted record.atStart
	icon.TrayICO sup.Close sup.End context.WithCancel newUpdater appdata.LoadBatteryTray appdata.LoadBatteryOwnIcon
	newBatteryTray controlDeps control.New upd.setOnOffer reg.Start bat.setState bat.setLevels
	reg.OnSwitch reg.OnRename plugins.Start newWindowServer windowOpen.Store out.tray
	win.stop guestdevices.StopTogether close record.atReady tellReady win.ctl.open bat.attach reader.Run
	tr.SetFailed tr.SetAlert tr.Balloon tr.BalloonAction svc.SetState
	reader.Changed reg.DevicesChanged svc.DevicesChanged reg.Values svc.PluginsChanged svc.BatteryChanged svc.ModulesChanged
	newSecondFile second.Keep own.settle own.ended second.Tidy second.ByItself scheduleChecks deviceUpdates.Schedule pluginUpdates.Run sup.Serve sessionEnd.Store sup.Stop
	guestdevices.New guests.Begin guests.Switched guests.PluggedChanged guests.Sleep guests.Wake reg.Resumed guests.NeedsFile guests.FileIsThere
	plugins.Close updCancel upd.waitSwap cancel upd.pendingRestart restart recover os.Exit`)

type orderFrame struct {
	outer  *orderFrame
	ends   bool
	passed bool
	defers []func() []string
}

type orderReader struct {
	parts  map[string]*ast.BlockStmt
	steps  []string
	inside map[string]bool
}

func readOrder(t *testing.T, edit func(string) string) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	r := &orderReader{parts: map[string]*ast.BlockStmt{}, inside: map[string]bool{}}
	var start *ast.BlockStmt
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		src, err := os.ReadFile(e.Name())
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), edit(string(src)), parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			switch {
			case !ok:
			case fn.Recv == nil && fn.Name.Name == "commander":
				start = fn.Body
			case fn.Recv != nil && types.ExprString(fn.Recv.List[0].Type) == "*"+sharedType:
				r.parts[fn.Name.Name] = fn.Body
			}
		}
	}
	if start == nil {
		t.Fatal("there is no func commander")
	}
	r.block(start, &orderFrame{ends: true})
	return r.steps
}

func stepName(e ast.Expr) string {
	if call, ok := e.(*ast.CallExpr); ok {
		e = call.Fun
	}
	return strings.TrimPrefix(types.ExprString(e), sharedName+".")
}

func (r *orderReader) aside(name string, walk func()) []string {
	before := r.steps
	r.steps = nil
	walk()
	in := r.steps
	r.steps = before
	if len(in) == 0 {
		return nil
	}
	out := []string{name + " {"}
	for _, s := range in {
		out = append(out, "\t"+s)
	}
	return append(out, "}")
}

func (r *orderReader) callback(name string, b *ast.BlockStmt) []string {
	return r.aside(name, func() {
		f := &orderFrame{}
		r.block(b, f)
		r.steps = append(r.steps, f.deferred()...)
	})
}

func (f *orderFrame) deferred() []string {
	var out []string
	for _, d := range slices.Backward(f.defers) {
		out = append(out, d()...)
	}
	return out
}

func (r *orderReader) leave(f *orderFrame, code string) {
	r.steps = append(r.steps, "return "+code)
	for ; f != nil; f = f.outer {
		for _, s := range f.deferred() {
			r.steps = append(r.steps, "\t"+s)
		}
	}
}

func (r *orderReader) block(b *ast.BlockStmt, f *orderFrame) {
	for _, s := range b.List {
		r.stmt(s, f)
	}
}

func (r *orderReader) stmt(s ast.Stmt, f *orderFrame) {
	switch s := s.(type) {
	case *ast.ExprStmt:
		r.expr(s.X, f, "func")
	case *ast.BlockStmt:
		r.block(s, f)
	case *ast.AssignStmt:
		if l, ok := s.Rhs[0].(*ast.FuncLit); ok && s.Tok == token.DEFINE {
			r.parts[types.ExprString(s.Lhs[0])] = l.Body
			return
		}
		for _, e := range s.Rhs {
			r.expr(e, f, "func")
		}
	case *ast.IfStmt:
		if r.endsInPart(s, f) {
			return
		}
		if s.Init != nil {
			r.stmt(s.Init, f)
		}
		r.expr(s.Cond, f, "func")
		r.block(s.Body, f)
		if s.Else != nil {
			r.stmt(s.Else, f)
		}
	case *ast.RangeStmt:
		r.expr(s.X, f, "func")
		r.block(s.Body, f)
	case *ast.SelectStmt:
		for _, c := range s.Body.List {
			c := c.(*ast.CommClause)
			r.steps = append(r.steps, r.aside("case", func() {
				r.stmt(c.Comm, f)
				r.block(&ast.BlockStmt{List: c.Body}, f)
			})...)
		}
	case *ast.GoStmt:
		if l, ok := s.Call.Fun.(*ast.FuncLit); ok {
			r.steps = append(r.steps, r.callback("go", l.Body)...)
			return
		}
		r.steps = append(r.steps, "go "+stepName(s.Call.Fun))
	case *ast.DeferStmt:
		f.defers = append(f.defers, func() []string {
			if l, ok := s.Call.Fun.(*ast.FuncLit); ok {
				return r.callback("deferred", l.Body)
			}
			if name := stepName(s.Call); name != "panics.Log" {
				return []string{"deferred " + name}
			}
			return nil
		})
	case *ast.ReturnStmt:
		r.returns(s, f)
	}
}

func (r *orderReader) endsInPart(s *ast.IfStmt, f *orderFrame) bool {
	a, ok := s.Init.(*ast.AssignStmt)
	if !ok || !f.ends || len(a.Lhs) != 2 || s.Else != nil || len(s.Body.List) != 1 {
		return false
	}
	call, isCall := a.Rhs[0].(*ast.CallExpr)
	ret, isReturn := s.Body.List[0].(*ast.ReturnStmt)
	if !isCall || !isReturn || r.part(call.Fun) == nil || len(call.Args) != 0 || len(ret.Results) != 1 {
		return false
	}
	code, ended := types.ExprString(a.Lhs[0]), types.ExprString(a.Lhs[1])
	if types.ExprString(s.Cond) != ended || types.ExprString(ret.Results[0]) != code {
		return false
	}
	r.enter(call, &orderFrame{outer: f, passed: true})
	return true
}

func (r *orderReader) returns(s *ast.ReturnStmt, f *orderFrame) {
	var values []string
	for _, e := range s.Results {
		if call, ok := e.(*ast.CallExpr); ok && f.ends && r.part(call.Fun) != nil {
			r.enter(call, &orderFrame{outer: f, ends: true})
			return
		}
		r.expr(e, f, "func")
		values = append(values, stepName(e))
	}
	switch {
	case f.ends:
		r.leave(f, values[0])
	case f.outer != nil && len(values) == 2 && values[1] == "true":
		if !f.passed {
			r.steps = append(r.steps, "not passed on:")
		}
		r.leave(f, values[0])
	}
}

func (r *orderReader) part(e ast.Expr) *ast.BlockStmt {
	switch e := e.(type) {
	case *ast.FuncLit:
		return e.Body
	case *ast.Ident:
		return r.parts[e.Name]
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok && x.Name == sharedName {
			return r.parts[e.Sel.Name]
		}
	}
	return nil
}

func (r *orderReader) enter(call *ast.CallExpr, in *orderFrame) {
	name := stepName(call)
	if r.inside[name] {
		return
	}
	r.inside[name] = true
	r.block(r.part(call.Fun), in)
	r.steps = append(r.steps, in.deferred()...)
	delete(r.inside, name)
}

func (r *orderReader) expr(e ast.Expr, f *orderFrame, name string) {
	if b := r.part(e); b != nil {
		r.steps = append(r.steps, r.callback(name, b)...)
		return
	}
	switch e := e.(type) {
	case *ast.CallExpr:
		if s, ok := e.Fun.(*ast.SelectorExpr); ok && r.part(s) == nil {
			r.expr(s.X, f, "func")
		}
		for _, a := range e.Args {
			r.expr(a, f, "func")
		}
		if r.part(e.Fun) != nil {
			r.enter(e, &orderFrame{outer: f})
		} else if slices.Contains(orderSteps, stepName(e)) {
			r.steps = append(r.steps, stepName(e))
		}
	case *ast.SelectorExpr:
		r.expr(e.X, f, "func")
	case *ast.CompositeLit:
		for _, el := range e.Elts {
			r.expr(el, f, "func")
		}
	case *ast.KeyValueExpr:
		r.expr(e.Value, f, stepName(e.Key))
	case *ast.UnaryExpr:
		r.expr(e.X, f, "func")
		if e.Op == token.ARROW {
			r.steps = append(r.steps, "wait for "+stepName(e.X))
		}
	case *ast.BinaryExpr:
		r.expr(e.X, f, "func")
		r.expr(e.Y, f, "func")
	case *ast.ParenExpr:
		r.expr(e.X, f, "func")
	}
}

func asWritten(src string) string { return src }

func TestOrderSeesAnEndNotPassedOn(t *testing.T) {
	order := readOrder(t, asWritten)
	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	ends := regexp.MustCompile(`if code, ended := (c\.\w+\(\)); ended \{\s+return code\s+\}`).FindAllStringSubmatch(string(src), -1)
	if len(ends) == 0 {
		t.Fatal("commander has no part that can end it")
	}
	for _, end := range ends {
		for _, wrong := range []string{
			"if code, ended := PART; ended {\n_ = code\n}",
			"if code, ended := PART; ended {\nreturn 0\n}",
			"if code, ended := PART; ended {\nreturn 1\n}",
			"if code, ended := PART; !ended {\nreturn code\n}",
			"if code, ended := PART; ended {\n} else {\nreturn code\n}",
			"code, ended := PART",
			"PART",
		} {
			wrong = strings.ReplaceAll(wrong, "PART", end[1])
			got := readOrder(t, func(src string) string { return strings.Replace(src, end[0], wrong, 1) })
			if slices.Equal(got, order) {
				t.Errorf("the order stays the same with %q", wrong)
			}
		}
	}
}

func TestOrderOfStartAndStop(t *testing.T) {
	got, want := readOrder(t, asWritten), strings.Split(strings.TrimSpace(orderOfStartAndStop), "\n")
	for i := range max(len(got), len(want)) {
		g, w := "nothing", "nothing"
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w {
			t.Fatalf("step %d is %q, want %q; the order now:\n%s", i+1, g, w, strings.Join(got, "\n"))
		}
	}
}

const orderOfStartAndStop = `
return 1
runService
return runService
self
portableStart
parseStart
outsideFor
return 1
setupMain
return setupMain
appdata.SetPortable
windowMain
return windowMain
startenv.Restore
appdata.OpenLog
boxLogOK.Store
panics.SetLog
own.start
own.startOld
return 0
	deferred logw.Close
switchMarked
own.notStarted
return 0
	deferred logw.Close
messageBox
return 1
	deferred logw.Close
messageBox
return 1
	deferred logw.Close
messageBox
return 1
	deferred logw.Close
takeOverSettings
startLogSettings
out.board
newRegistry
messageBox
return 1
	deferred logw.Close
appdata.LoadFollow
gameswitch.New
OnState {
	bat.setState
	tr.SetFailed
	tr.SetAlert
	tr.Balloon
	svc.SetState
	deferred {
		recover
	}
}
func {
	switchMarked
}
func {
	func {
		supervisor.New
	}
	newWithRetry
}
startUnlessSwitching
own.notStarted
return 0
	deferred logw.Close
messageBox
messageBox
return 1
	deferred logw.Close
sup.Dir
OnChange {
	reg.Values
	svc.PluginsChanged
}
OnValues {
	reg.Values
}
plugin.New
record.atStart
icon.TrayICO
icon.TrayICO
icon.TrayICO
sup.Close
messageBox
return 1
	deferred logw.Close
context.WithCancel
context.WithCancel
func {
	wait for trayUp
	tr.BalloonAction
}
newUpdater
newSecondFile
appdata.LoadBatteryTray
appdata.LoadBatteryOwnIcon
newBatteryTray
func {
	svc.ModulesChanged
}
guestdevices.New
controlDeps
control.New
upd.setOnOffer
reg.Start
bat.setState
OnChange {
	bat.setLevels
	svc.BatteryChanged
}
bat.setLevels
func {
	guests.Switched
	svc.ModulesChanged
}
reg.OnSwitch
reg.OnRename
guests.Begin
plugins.Start
newWindowServer
windowOpen.Store
OnDeviceChange {
	reader.Changed
	reg.DevicesChanged
	svc.DevicesChanged
	guests.PluggedChanged
}
OnResume {
	reg.Resumed
	guests.Wake
}
OnEndSession {
	sessionEnd.Store
	sup.Stop
	case {
		wait for served
	}
	case {
		wait for time.After
	}
}
out.tray
win.stop
sup.End
func {
	upd.pendingRestart
}
guestdevices.StopTogether
messageBox
return 1
	deferred plugins.Close
	deferred updCancel
	deferred cancel
	deferred logw.Close
close
guests.PluggedChanged
func {
	tellReady
}
record.atReady
go {
	win.ctl.open
}
bat.attach
go {
	reader.Run
}
tr.Balloon
tr.Balloon
go {
	second.Keep
	own.settle
	second.Tidy
	guests.NeedsFile
	second.ByItself
	guests.FileIsThere
}
go {
	scheduleChecks
}
go {
	deviceUpdates.Schedule
}
go {
	pluginUpdates.Run
}
go {
	sup.Serve
	deferred close
	deferred {
		recover
		func {
			cancel
			case {
				wait for tr.Done
			}
			case {
				wait for time.After
			}
			os.Exit
		}
	}
}
case {
	wait for served
}
case {
	wait for tr.Done
	sup.Stop
	wait for served
}
own.ended
win.stop
func {
	upd.pendingRestart
}
guestdevices.StopTogether
plugins.Close
updCancel
upd.waitSwap
cancel
wait for tr.Done
upd.pendingRestart
restart
return 1
	deferred plugins.Close
	deferred updCancel
	deferred cancel
	deferred logw.Close
return 0
	deferred plugins.Close
	deferred updCancel
	deferred cancel
	deferred logw.Close
`
