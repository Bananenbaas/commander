// SPDX-License-Identifier: GPL-2.0-or-later

package browsertest

import (
	"archive/tar"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Bananenbaas/commander/screen/internal/gui"
)

var against = flag.String("against", "", "the commit whose web folder the working copy is compared with")

var comparedTests = []func(*testing.T){
	TestEveryPageAndTab, TestLayoutOfEveryPageAndTab, TestSpecialCases, TestLayoutOfSpecialCases,

	TestWorkDialogComesAndGoes, TestWorkDialogStaysAwayForShortWork, TestWorkDialogGoesOnWithNewWork,
	TestWorkDialogGivesTheFocusBack, TestWorkDialogHoldsTheWindow, TestFailedSaveCloses, TestFailedSaveShowsAtOnce,
	TestFailedSaveFromBeforeTheWindow, TestTryAgain, TestCloseWhileTheKB7IsAway, TestSilentCommanderThatAnswers,
	TestWorkEventsAreASignOfLife, TestSilentCommanderThatDoesNotAnswer, TestSilenceNamesTheDeviceOfTheWork,
	TestLateTimers, TestConnectionLost, TestMouseWork,
	TestWorkAfterUnplugging, TestWorkOnAnotherPage, TestWorkClosedFromOutside, TestRefusalAfterTryAgain,
	TestWorkWhenTheWindowShowsAgain, TestWorkAfterCommanderAnswersLate,

	TestNoticeChoiceTaken, TestNoticeChoiceRefused, TestNoticeChoiceNeverShown, TestNoticeChoiceEndsInAnError,
	TestNoticeSaysTheSameErrorAgain, TestOwedSave, TestOneNoticeAtATime,
	TestNoticeAnsweredAfterWork, TestChoiceWhileAnotherPageShows, TestOwedSaveAnsweredWhileAway, TestOwedSaveAfterAnEarlyState,

	TestSecondOfTwoTabsFails, TestFirstOfTwoTabsFails, TestLeavingWithChanges, TestLeavingWithASaveThatFails,
	TestClosingTheWindow, TestClosingTheWindowWithASaveThatFails, TestClosingTheWindowWithNothingChanged,
	TestAnotherRowWhileItSaves, TestStateDuringASave, TestNewGameProfileGetsItsID, TestCtrlS,
	TestDeviceWithChangesGoesAway, TestEverySaveIsNoted, TestASaveSucceedsFailsWaitsOrIsLate,

	TestPointerOnAMark, TestPointerOnARowAndADot, TestKeyboardOnARow, TestPopoverThroughARedraw,
	TestSidebarWidthByDragging, TestEscapeDuringADrag, TestSidebarWidthWithKeys, TestSidebarWidthInANarrowWindow,
	TestSidebarWidthNotSaved,

	TestEverySettingThatFails, TestLogSizeChangedQuickly, TestLogSizeNotSaved, TestEveryFolderReason,
	TestFolderTriedAgain, TestTwoPluginQuestions, TestPluginQuestionAfterSettingsWasLeft, TestPluginQuestionDuringWork,
	TestKB7QuestionFollowsTheState, TestKB7SwitchedOff,

	TestMotherboardAfterARefusedSave, TestMotherboardAfterARefusedSaveAndTheSameState,
	TestStateDuringADragOfASlider, TestStateDuringADragOfAButton, TestPageOfADeviceThatGoesAway, TestRenameWhileTyping,

	TestDeleteAfterTheGameProfileChanged, TestQuestionAfterTheProfileChanged, TestDeleteAProfileWithOtherChangesWaiting,
	TestEditDuringASaveOfAScreen, TestEditDuringTheSaveBeforeLeaving, TestOlderReadAnswersLast, TestOlderReadAnswersDuringTheNextEdit,

	TestDuplicateStandsOnEveryGameProfile, TestDuplicate, TestDuplicateWithUnsavedChanges, TestDuplicateTwice, TestDuplicateFails, TestDuplicateFailsElsewhere, TestElsewhereWhileItDuplicates, TestDeletedFilesSayWhereTheyWent, TestNewKB7ProfileStaysOnTheTab,
	TestProfileRowOnEveryTab, TestHeadingStaysInPlaceOnEveryTab, TestFocusAfterANewKB7Profile, TestProfileChosenOnAnotherTab, TestSettingsForAllGameProfilesSaySo,

	TestAnsweredAfterAnotherProfileIsShown, TestFailuresAreSaid,
	TestEndOfASaveThatFailsIsOver, TestEndOfASaveThatFailsIsSaidForAMinute, TestNothingToSendAtTheEndOfASave, TestSaveWhoseStartFails,

	TestClosingTheWindowDuringASave, TestClosingTheWindowDuringASaveWithoutAnAnswer, TestClosingTheWindowIsAnswered,
	TestFocusAfterTheSaveBar,
	TestClosingTheWindowWithANameTyped, TestClosingTheWindowWithTheNameNotSavedOnAnotherPage, TestClosingTheWindowWithTheNameTakenBack,
	TestLightingEditedWhileAProfileIsMade, TestTypedWhileAKeptGameProfileLoads, TestTypedWhileItBecomesTheDefaultProfile,
	TestTwoSettingsAtOnce,

	TestBrightnessSetOnTheDevice, TestBrightnessCheckboxKeepsWhatItDoes,
	TestLayersMovedWithTheKeyboard, TestArrowsOfTheSelectedLayer, TestRoomOfTheArrowsBelongsToTheName, TestLayoutOfTheLayers,
	TestLightingWhileCommanderRunsAndWhileItIsClosed, TestLightingWhileTheMouseIsInUseAndWhileItIsIdle, TestLightingBesideEverySidebar, TestSummaryThatIsCutShowsWholeOnHover, TestTextsOfAPluginAreNoPageCode,
}

var notCompared = []string{
	"TestUnfinishedPluginSwitch", "TestWithdrawnInstallInSettings", "TestSwitchErrorsAfterRemoval",
	"TestDeviceUpdateCard", "TestDeviceCheckAnswers", "TestDeviceCheckSetting", "TestDeviceUpdateAlongsideCommander",
	"TestBoardDrawing", "TestBoardCardsWithoutTheDrawing", "TestBoardLightingWhileHeld", "TestBoardBesideItsCards", "TestBoardWithLongNames", "TestBoardWithoutMotion",
	"TestPageWithOnlyItsTitleShowsNothing", "TestLayoutFaultsAreSeen", "TestFaintColorsAndUnevenSpacesAreSeen", "TestErrorsInTheConsoleAreSeen",
	"TestTheClockIsTheTestsOwn", "TestSpecialCasesAreOnRecord", "TestSmallViewStillness",
	"TestNearby", "TestSocketsAreSeen", "TestStoppedBrowser", "TestBrowserEndsWithTheTest", "TestEnding", "TestMissingBrowserFailsInCI",
	"TestCompare", "TestEveryCaseIsCompared", "TestTwoVersionsAreCompared", "TestCallsAreCompared", "TestElementsAreCompared", "TestFocusIsCompared", "TestFocusOnAnotherPlaceIsSeen", "TestPlacesOutOfSightAreCompared", "TestPicturesAreCompared", "TestFunctionsNotReachedAreListed",
}

func nameOf(test func(*testing.T)) string {
	full := runtime.FuncForPC(reflect.ValueOf(test).Pointer()).Name()
	return full[strings.LastIndex(full, ".")+1:]
}

func TestEveryCaseIsCompared(t *testing.T) {
	listed := slices.Clone(notCompared)
	for _, test := range comparedTests {
		listed = append(listed, nameOf(test))
	}
	names, err := filepath.Glob("*_test.go")
	if err != nil {
		t.Fatal(err)
	}
	var written []string
	for _, name := range names {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			if f, ok := d.(*ast.FuncDecl); ok && f.Recv == nil && strings.HasPrefix(f.Name.Name, "Test") && f.Name.Name != "TestMain" {
				written = append(written, f.Name.Name)
			}
		}
	}
	same(t, "the tests that are compared or not", sorted(listed), sorted(written))
}

func TestCompare(t *testing.T) {
	if *against == "" {
		t.Skip("only with -args -against=<commit>")
	}
	theBrowser(t)
	commit := git(t, "rev-parse", "--verify", "--end-of-options", *against+"^{commit}")
	before, after := webOf(t, commit), working(t)
	c := newComparison(t, before, after)
	t.Run("cases", func(t *testing.T) {
		for _, test := range comparedTests {
			t.Run(nameOf(test), func(t *testing.T) {
				t.Parallel()
				c.run(t, test)
			})
		}
	})
	if t.Failed() {
		fmt.Println("A case failed in one of the versions, so its comparison is not complete.")
	}
	fmt.Printf("Compared the web folder of %s with the working copy: %d windows, %d states, %d calls.\n", commit[:12], len(c.tracks), c.states, c.calls)
	for _, why := range slices.Sorted(maps.Keys(c.found.known)) {
		fmt.Printf("Known, %d times: %s\n", c.found.known[why], why)
	}
	c.found.print(t)
	list, missed, all, err := c.reached.missing(after)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("Functions the cases never reach: %d of %d.\n", missed, all)
	for _, line := range list {
		fmt.Println("  " + line)
	}
}

func (d *differences) print(t *testing.T) {
	t.Helper()
	list := d.shown()
	if len(list) == 0 {
		fmt.Println("No differences.")
		return
	}
	for i, one := range list {
		fmt.Printf("Difference %d, %s\n", i+1, one)
		if *pictures == "" || one.pictures == nil {
			continue
		}
		if err := os.MkdirAll(*pictures, 0o755); err != nil {
			t.Fatal(err)
		}
		for j, side := range []string{sideBefore, sideAfter} {
			file := filepath.Join(*pictures, fmt.Sprintf("difference-%d-%s.png", i+1, side))
			if err := os.WriteFile(file, one.pictures[j].picture, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Errorf("the two versions differ: %d", len(list))
}

type web map[string][]byte

var webTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".png":  "image/png",
	".ttf":  "font/ttf",
	".txt":  "text/plain; charset=utf-8",
}

func (w web) resource(address string) (status int, kind string, body []byte) {
	if w == nil {
		return gui.Resource(address)
	}
	u, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, gui.AppOrigin+"/") {
		return 403, webTypes[".txt"], nil
	}
	name := strings.TrimPrefix(u.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if body, ok := w[name]; ok && webTypes[path.Ext(name)] != "" {
		return 200, webTypes[path.Ext(name)], body
	}
	return 404, webTypes[".txt"], nil
}

func (w web) with(changes map[string]func(string) string) web {
	out := maps.Clone(w)
	for name, change := range byName(changes) {
		out[name] = []byte(change(string(w[name])))
	}
	return out
}

func working(t testing.TB) web {
	t.Helper()
	out := web{}
	from := os.DirFS(filepath.Join("..", "web"))
	err := fs.WalkDir(from, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		out[name], err = fs.ReadFile(from, name)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func webOf(t testing.TB, commit string) web {
	t.Helper()
	out := web{}
	files := tar.NewReader(strings.NewReader(git(t, "-C", "..", "-c", "core.autocrlf=false", "archive", "--format=tar", commit, "web")))
	for {
		h, err := files.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if out[strings.TrimPrefix(h.Name, "web/")], err = io.ReadAll(files); err != nil {
			t.Fatal(err)
		}
	}
}

func git(t testing.TB, args ...string) string {
	t.Helper()
	var out, said bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, said.String())
	}
	return strings.TrimSuffix(out.String(), "\n")
}
