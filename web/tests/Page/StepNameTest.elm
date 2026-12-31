module Page.StepNameTest exposing (suite)

{-| The name a report lists for each step of the page.
-}

import Backlog.BacklogSection as BacklogSection
import Browser.Events
import Connection.ConnectionRecord as ConnectionRecord
import Connection.SnapshotReads as SnapshotReads
import Expect
import Feed.FeedSection as FeedSection
import Fixtures
import Kit.HeldShift as HeldShift
import Page.BeadTitles as BeadTitles
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import Sessions.StartForm as StartForm
import State.Changes.UnsentReports as UnsentReports
import Test exposing (Test, describe, test)
import TestPage
import Threads.LostThread as LostThread
import Threads.Press as Press
import Threads.Threads as Threads
import Time
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "stepName"
        [ describe "names each message after itself"
            (List.map named
                [ ( Page.Started, "Started" )
                , ( TestPage.boardLoaded Fixtures.board, "BoardLoaded" )
                , ( TestPage.boardChanged Fixtures.board, "BoardChanged" )
                , ( Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged, "BoardUnchanged" )
                , ( Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080"), "AnswerPressed" )
                , ( Page.ThreadsMsg (Threads.LaterPressed "c1"), "LaterPressed" )
                , ( Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe 80"), "TypedChanged" )
                , ( Page.ThreadsMsg (Threads.TypedUsed "c1"), "TypedUsed" )
                , ( Page.ThreadsMsg (Threads.TypedKeyed "c1"), "TypedKeyed" )
                , ( Page.ThreadsMsg (Threads.SendPressed "s1"), "SendPressed" )
                , ( Page.ThreadsMsg (Threads.SendKeyed "s1"), "SendKeyed" )
                , ( Page.RemovingMsg (Removing.ClosePressed "s1"), "ClosePressed" )
                , ( Page.ThreadsMsg (Threads.SuccessorPressed "s2"), "SuccessorPressed" )
                , ( Page.RemovingMsg (Removing.RemovePressed "s1"), "RemovePressed" )
                , ( Page.RemovingMsg (Removing.RemoveConfirmed "s1"), "RemoveConfirmed" )
                , ( Page.RemovingMsg Removing.RemoveDeclined, "RemoveDeclined" )
                , ( Page.SnapshotReadsMsg SnapshotReads.Tick, "Tick" )
                , ( Page.BacklogSectionMsg BacklogSection.BacklogTick, "BacklogTick" )
                , ( Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Err "no")), "BacklogLoaded" )
                , ( Page.BacklogSectionMsg (BacklogSection.BeadFocused bead), "BeadFocused" )
                , ( Page.BacklogSectionMsg (BacklogSection.BeadMoved bead), "BeadMoved" )
                , ( Page.BacklogSectionMsg (BacklogSection.ChoicesOpened bead), "ChoicesOpened" )
                , ( Page.BacklogSectionMsg BacklogSection.ChoicesClosed, "ChoicesClosed" )
                , ( Page.BacklogSectionMsg (BacklogSection.PriorityChosen bead 1), "PriorityChosen" )
                , ( Page.TabOpened "backlog", "TabOpened" )
                , ( Page.TrendsOpened { project = Just "alpha", day = Nothing }, "TrendsOpened" )
                , ( Page.SnapshotReadsMsg (SnapshotReads.ClockRead 60), "ClockRead" )
                , ( Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1)), "ReplyTimed" )
                , ( Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True), "DetailToggled" )
                , ( Page.ThreadsMsg (Threads.BriefingToggled "s1" "shop-42" True), "BriefingToggled" )
                , ( Page.ThreadsMsg (Threads.WaitingToggled "s1" True), "WaitingToggled" )
                , ( Page.LastMessagesMsg (LastMessages.LastMessageToggled "s1" "last-prompt" True), "LastMessageToggled" )
                , ( Page.WorkSectionMsg (WorkSection.UnitToggled "docket" "dk-9"), "UnitToggled" )
                , ( Page.WorkSectionMsg (WorkSection.ProjectToggled "docket"), "ProjectToggled" )
                , ( Page.WorkSessionPressed "alpha" "S1", "WorkSessionPressed" )
                , ( Page.BacklogSectionMsg (BacklogSection.BacklogProjectToggled "/w/alpha"), "BacklogProjectToggled" )
                , ( Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "area"), "BacklogLabelsTyped" )
                , ( Page.WorkSectionMsg (WorkSection.MessagePressed "s1" "shop"), "MessagePressed" )
                , ( Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "go"), "MessageTyped" )
                , ( Page.WorkSectionMsg (WorkSection.MessageSubmitted "s1"), "MessageSubmitted" )
                , ( Page.WorkSectionMsg (WorkSection.MessageCancelled "s1"), "MessageCancelled" )
                , ( Page.WorkSectionMsg (WorkSection.MessagesDismissed "s1"), "MessagesDismissed" )
                , ( Page.FeedSectionMsg (FeedSection.EntryReadPressed "f1"), "EntryReadPressed" )
                , ( Page.WorkSectionMsg (WorkSection.RefusedMessageDismissed "page-1:1"), "RefusedMessageDismissed" )
                , ( Page.RenameMsg (Rename.RenamePressed "s1" "shop"), "RenamePressed" )
                , ( Page.RenameMsg (Rename.RenameTyped "Beads"), "RenameTyped" )
                , ( Page.RenameMsg Rename.RenameSubmitted, "RenameSubmitted" )
                , ( Page.RenameMsg Rename.RenameCancelled, "RenameCancelled" )
                , ( Page.ThreadsMsg (Threads.CardFocused "c2"), "CardFocused" )
                , ( Page.ThreadsMsg (Threads.CardMoved "c2"), "CardMoved" )
                , ( Page.ThreadsMsg (Threads.GlideMeasured "c2" Nothing), "GlideMeasured" )
                , ( Page.ThreadsMsg (Threads.OptionKeyed "c1" "9090"), "OptionKeyed" )
                , ( Page.ThreadsMsg (Threads.ParkKeyed "c1"), "ParkKeyed" )
                , ( Page.ThreadsMsg Threads.UndoKeyed, "UndoKeyed" )
                , ( TestPage.replyFailed "page-1:1", "ChangeReplied" )
                , ( Page.RetryTicked, "RetryTicked" )
                , ( Page.ThreadsMsg (Threads.DetailsKeyed "c1"), "DetailsKeyed" )
                , ( Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "7070"), "OptionDetailsKeyed" )
                , ( Page.ThreadsMsg (Threads.TypeKeyed "c1"), "TypeKeyed" )
                , ( Page.ThreadsMsg (Threads.TypingLeft "c1"), "TypingLeft" )
                , ( Page.ThreadsMsg (Threads.TypedAnswerPressed "c1"), "ChipPressed" )
                , ( Page.ThreadsMsg (Threads.FieldFocused "c1"), "FieldFocused" )
                , ( Page.ThreadsMsg (Threads.FieldBlurred "c1"), "FieldBlurred" )
                , ( Page.ThreadsMsg Threads.ButtonDown, "ButtonDown" )
                , ( Page.ReporterMsg Reporter.ReportOpened, "ReportOpened" )
                , ( Page.ReporterMsg Reporter.ReportClosed, "ReportClosed" )
                , ( Page.ReporterMsg (Reporter.ReportTyped "small"), "ReportTyped" )
                , ( Page.HeldShiftMsg (HeldShift.ShiftPressed "c1"), "ShiftPressed" )
                , ( Page.HeldShiftMsg (HeldShift.ShiftReleased "report"), "ShiftReleased" )
                , ( Page.ReporterMsg (Reporter.ReportFilesPicked []), "ReportFilesPicked" )
                , ( Page.ReporterMsg Reporter.ReportSubmitted, "ReportSubmitted" )
                , ( Page.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }), "ReportScrolled" )
                , ( Page.ReporterMsg (Reporter.ReportReplied "page-1:r1" UnsentReports.Failed), "ReportReplied" )
                , ( Page.ReporterMsg (Reporter.ReportsListed []), "ReportsListed" )
                , ( Page.ReporterMsg (Reporter.ReportRead "page-1:r1" UnsentReports.Gone), "ReportRead" )
                , ( Page.ReporterMsg (Reporter.ReportPutBack "page-1:r1"), "ReportPutBack" )
                , ( Page.ReporterMsg (Reporter.ReportDiscarded "page-1:r1"), "ReportDiscarded" )
                , ( Page.ReportLoaded (Err "No report r1"), "ReportLoaded" )
                , ( Page.ModalsMsg (Modals.BeadOpened "bl-3.1" "/work/blog"), "BeadOpened" )
                , ( Page.ModalsMsg (Modals.BeadLoaded "sh-99" (Err "no")), "BeadLoaded" )
                , ( Page.ThreadsMsg (Threads.EarlierPressed "c2" "c1"), "EarlierPressed" )
                , ( Page.ThreadsMsg (Threads.EarlierLoaded "c2" (Err "no")), "EarlierLoaded" )
                , ( Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" { left = 110, bottom = 236 }), "BeadHovered" )
                , ( Page.BeadTitlesMsg BeadTitles.BeadHoverEnded, "BeadHoverEnded" )
                , ( Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-99" (Err "no")), "BeadTitled" )
                , ( Page.ModalsMsg Modals.BeadClosed, "BeadClosed" )
                , ( Page.KeyListMsg KeyList.KeyListToggled, "KeyListToggled" )
                , ( Page.KeyListMsg KeyList.KeyListClosed, "KeyListClosed" )
                , ( Page.ReporterMsg Reporter.ReportListToggled, "ReportListToggled" )
                , ( Page.ReporterMsg Reporter.ReportListClosed, "ReportListClosed" )
                , ( Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing), "FileOpened" )
                , ( Page.ModalsMsg (Modals.FileLoaded "s1" "web/cart.go" (Err "no")), "FileLoaded" )
                , ( Page.ModalsMsg Modals.FileClosed, "FileClosed" )
                , ( Page.EscapePressed, "EscapePressed" )
                , ( Page.LostThreadMsg (LostThread.LostThreadEscapable "c1"), "LostThreadEscapable" )
                , ( Page.LostThreadMsg LostThread.LostThreadClosed, "LostThreadClosed" )
                , ( Page.ReporterMsg Reporter.ReportDraggedOver, "ReportDraggedOver" )
                , ( Page.PressMsg Press.PressStarted, "PressStarted" )
                , ( Page.PressMsg Press.PressEnded, "PressEnded" )
                , ( Page.TopBarMsg TopBar.NotifyPressed, "NotifyPressed" )
                , ( Page.SchedulerPressed True, "SchedulerPressed" )
                , ( Page.TopBarMsg (TopBar.PushFound Nothing), "PushFound" )
                , ( Page.TopBarMsg (TopBar.PushTurnedOn device), "PushTurnedOn" )
                , ( Page.TopBarMsg (TopBar.PushTurnedOff device), "PushTurnedOff" )
                , ( Page.ReloadPressed, "ReloadPressed" )
                , ( Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Browser.Events.Visible), "VisibilityChanged" )
                , ( Page.StartFormMsg StartForm.StartOpened, "StartOpened" )
                , ( Page.StartFormMsg StartForm.StartClosed, "StartClosed" )
                , ( Page.StartFormMsg (StartForm.ProjectsLoaded (Ok { projects = [ "docket" ], mode = "" })), "ProjectsLoaded" )
                , ( Page.StartFormMsg (StartForm.StartProjectPicked "docket"), "StartProjectPicked" )
                , ( Page.StartFormMsg (StartForm.StartModePicked "auto"), "StartModePicked" )
                , ( Page.StartFormMsg (StartForm.StartPromptTyped "fix"), "StartPromptTyped" )
                , ( Page.StartFormMsg (StartForm.StartPresetPicked "Review reports"), "StartPresetPicked" )
                , ( Page.StartFormMsg StartForm.StartSubmitted, "StartSubmitted" )
                , ( Page.BacklogSectionMsg (BacklogSection.BeadTicked bead), "BeadTicked" )
                , ( Page.BacklogSectionMsg BacklogSection.SelectionStartPressed, "SelectionStartPressed" )
                , ( Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 1 ConnectionRecord.WorkerAnswered), "ConnectionTested" )
                , ( Page.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = ConnectionRecord.Hidden, at = Time.millisToPosix 1 }), "PageEventSeen" )
                , ( Page.NoOp, "NoOp" )
                ]
            )
        , test "a reply that names the page served is named as the reply" <|
            \_ ->
                TestPage.stepName (Page.SnapshotReadsMsg (SnapshotReads.PageServed "build-2" SnapshotReads.BoardUnchanged))
                    |> Expect.equal "BoardUnchanged"
        , test "a timed reply is named as the reply" <|
            \_ ->
                TestPage.stepName (Page.SnapshotReadsMsg (SnapshotReads.CheckTimed { sent = Time.millisToPosix 1, ended = Time.millisToPosix 2 } SnapshotReads.BoardUnchanged))
                    |> Expect.equal "BoardUnchanged"
        ]


named : ( Page.Msg, String ) -> Test
named ( msg, name ) =
    test name <|
        \_ -> TestPage.stepName msg |> Expect.equal name


bead : { project : String, id : String }
bead =
    { project = "/w/alpha", id = "al-1" }


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }
