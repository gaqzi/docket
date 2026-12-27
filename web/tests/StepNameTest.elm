module StepNameTest exposing (suite)

{-| The name a report lists for each step of the page.
-}

import BacklogTab
import BeadTitles
import BoardReads
import Browser.Events
import ConnectionRecord
import Expect
import FeedTab
import Fixtures
import HeldShift
import KeyList
import LastMessages
import LostThread
import Main
import Outbox
import Panels
import Press
import Removing
import Rename
import Reporter
import StartForm
import Test exposing (Test, describe, test)
import TestPage
import Threads
import Time
import TopBar
import WorkTab


suite : Test
suite =
    describe "stepName"
        [ describe "names each message after itself"
            (List.map named
                [ ( Main.Started, "Started" )
                , ( TestPage.boardLoaded Fixtures.board, "BoardLoaded" )
                , ( TestPage.boardChanged Fixtures.board, "BoardChanged" )
                , ( Main.BoardReadsMsg BoardReads.BoardUnchanged, "BoardUnchanged" )
                , ( Main.ThreadsMsg (Threads.AnswerPressed "c1" "8080"), "AnswerPressed" )
                , ( Main.ThreadsMsg (Threads.LaterPressed "c1"), "LaterPressed" )
                , ( Main.ThreadsMsg (Threads.TypedChanged "c1" "maybe 80"), "TypedChanged" )
                , ( Main.ThreadsMsg (Threads.TypedUsed "c1"), "TypedUsed" )
                , ( Main.ThreadsMsg (Threads.TypedKeyed "c1"), "TypedKeyed" )
                , ( Main.ThreadsMsg (Threads.SendPressed "s1"), "SendPressed" )
                , ( Main.ThreadsMsg (Threads.SendKeyed "s1"), "SendKeyed" )
                , ( Main.RemovingMsg (Removing.ClosePressed "s1"), "ClosePressed" )
                , ( Main.ThreadsMsg (Threads.SuccessorPressed "s2"), "SuccessorPressed" )
                , ( Main.RemovingMsg (Removing.RemovePressed "s1"), "RemovePressed" )
                , ( Main.RemovingMsg (Removing.RemoveConfirmed "s1"), "RemoveConfirmed" )
                , ( Main.RemovingMsg Removing.RemoveDeclined, "RemoveDeclined" )
                , ( Main.BoardReadsMsg BoardReads.Tick, "Tick" )
                , ( Main.BacklogTabMsg BacklogTab.BacklogTick, "BacklogTick" )
                , ( Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Err "no")), "BacklogLoaded" )
                , ( Main.BacklogTabMsg (BacklogTab.BeadFocused bead), "BeadFocused" )
                , ( Main.BacklogTabMsg (BacklogTab.BeadMoved bead), "BeadMoved" )
                , ( Main.BacklogTabMsg (BacklogTab.ChoicesOpened bead), "ChoicesOpened" )
                , ( Main.BacklogTabMsg BacklogTab.ChoicesClosed, "ChoicesClosed" )
                , ( Main.BacklogTabMsg (BacklogTab.PriorityChosen bead 1), "PriorityChosen" )
                , ( Main.TabOpened "backlog", "TabOpened" )
                , ( Main.BoardReadsMsg (BoardReads.ClockRead 60), "ClockRead" )
                , ( Main.BoardReadsMsg (BoardReads.ReplyTimed (Time.millisToPosix 1)), "ReplyTimed" )
                , ( Main.ThreadsMsg (Threads.DetailToggled "c1" "Today" True), "DetailToggled" )
                , ( Main.ThreadsMsg (Threads.BriefingToggled "s1" "shop-42" True), "BriefingToggled" )
                , ( Main.ThreadsMsg (Threads.WaitingToggled "s1" True), "WaitingToggled" )
                , ( Main.LastMessagesMsg (LastMessages.LastMessageToggled "s1" "last-prompt" True), "LastMessageToggled" )
                , ( Main.WorkTabMsg (WorkTab.UnitToggled "docket" "dk-9"), "UnitToggled" )
                , ( Main.WorkTabMsg (WorkTab.ProjectToggled "docket"), "ProjectToggled" )
                , ( Main.WorkSessionPressed "alpha" "S1", "WorkSessionPressed" )
                , ( Main.BacklogTabMsg (BacklogTab.BacklogProjectToggled "/w/alpha"), "BacklogProjectToggled" )
                , ( Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "area"), "BacklogLabelsTyped" )
                , ( Main.WorkTabMsg (WorkTab.MessagePressed "s1" "shop"), "MessagePressed" )
                , ( Main.WorkTabMsg (WorkTab.MessageTyped "s1" "go"), "MessageTyped" )
                , ( Main.WorkTabMsg (WorkTab.MessageSubmitted "s1"), "MessageSubmitted" )
                , ( Main.WorkTabMsg (WorkTab.MessageCancelled "s1"), "MessageCancelled" )
                , ( Main.WorkTabMsg (WorkTab.MessagesDismissed "s1"), "MessagesDismissed" )
                , ( Main.FeedTabMsg (FeedTab.EntryReadPressed "f1"), "EntryReadPressed" )
                , ( Main.WorkTabMsg (WorkTab.RefusedMessageDismissed "page-1:1"), "RefusedMessageDismissed" )
                , ( Main.RenameMsg (Rename.RenamePressed "s1" "shop"), "RenamePressed" )
                , ( Main.RenameMsg (Rename.RenameTyped "Beads"), "RenameTyped" )
                , ( Main.RenameMsg Rename.RenameSubmitted, "RenameSubmitted" )
                , ( Main.RenameMsg Rename.RenameCancelled, "RenameCancelled" )
                , ( Main.ThreadsMsg (Threads.CardFocused "c2"), "CardFocused" )
                , ( Main.ThreadsMsg (Threads.CardMoved "c2"), "CardMoved" )
                , ( Main.ThreadsMsg (Threads.GlideMeasured "c2" Nothing), "GlideMeasured" )
                , ( Main.ThreadsMsg (Threads.OptionKeyed "c1" "9090"), "OptionKeyed" )
                , ( Main.ThreadsMsg (Threads.ParkKeyed "c1"), "ParkKeyed" )
                , ( Main.ThreadsMsg Threads.UndoKeyed, "UndoKeyed" )
                , ( TestPage.replyFailed "page-1:1", "ChangeReplied" )
                , ( Main.RetryTicked, "RetryTicked" )
                , ( Main.ThreadsMsg (Threads.DetailsKeyed "c1"), "DetailsKeyed" )
                , ( Main.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "7070"), "OptionDetailsKeyed" )
                , ( Main.ThreadsMsg (Threads.TypeKeyed "c1"), "TypeKeyed" )
                , ( Main.ThreadsMsg (Threads.TypingLeft "c1"), "TypingLeft" )
                , ( Main.ThreadsMsg (Threads.ChipPressed "c1"), "ChipPressed" )
                , ( Main.ThreadsMsg (Threads.FieldFocused "c1"), "FieldFocused" )
                , ( Main.ThreadsMsg (Threads.FieldBlurred "c1"), "FieldBlurred" )
                , ( Main.ReporterMsg Reporter.ReportOpened, "ReportOpened" )
                , ( Main.ReporterMsg Reporter.ReportClosed, "ReportClosed" )
                , ( Main.ReporterMsg (Reporter.ReportTyped "small"), "ReportTyped" )
                , ( Main.HeldShiftMsg (HeldShift.ShiftPressed "c1"), "ShiftPressed" )
                , ( Main.HeldShiftMsg (HeldShift.ShiftReleased "report"), "ShiftReleased" )
                , ( Main.ReporterMsg (Reporter.ReportFilesPicked []), "ReportFilesPicked" )
                , ( Main.ReporterMsg Reporter.ReportSubmitted, "ReportSubmitted" )
                , ( Main.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }), "ReportScrolled" )
                , ( Main.ReporterMsg (Reporter.ReportReplied "page-1:r1" Outbox.Failed), "ReportReplied" )
                , ( Main.ReporterMsg (Reporter.ReportsListed []), "ReportsListed" )
                , ( Main.ReporterMsg (Reporter.ReportRead "page-1:r1" Outbox.Gone), "ReportRead" )
                , ( Main.ReporterMsg (Reporter.ReportPutBack "page-1:r1"), "ReportPutBack" )
                , ( Main.ReporterMsg (Reporter.ReportDiscarded "page-1:r1"), "ReportDiscarded" )
                , ( Main.ReportLoaded (Err "No report r1"), "ReportLoaded" )
                , ( Main.PanelsMsg (Panels.BeadOpened "bl-3.1" "/work/blog"), "BeadOpened" )
                , ( Main.PanelsMsg (Panels.BeadLoaded "sh-99" (Err "no")), "BeadLoaded" )
                , ( Main.ThreadsMsg (Threads.EarlierPressed "c2" "c1"), "EarlierPressed" )
                , ( Main.ThreadsMsg (Threads.EarlierLoaded "c2" (Err "no")), "EarlierLoaded" )
                , ( Main.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" { left = 110, bottom = 236 }), "BeadHovered" )
                , ( Main.BeadTitlesMsg BeadTitles.BeadHoverEnded, "BeadHoverEnded" )
                , ( Main.BeadTitlesMsg (BeadTitles.BeadTitled "sh-99" (Err "no")), "BeadTitled" )
                , ( Main.PanelsMsg Panels.BeadClosed, "BeadClosed" )
                , ( Main.KeyListMsg KeyList.KeyListToggled, "KeyListToggled" )
                , ( Main.KeyListMsg KeyList.KeyListClosed, "KeyListClosed" )
                , ( Main.ReporterMsg Reporter.ReportListToggled, "ReportListToggled" )
                , ( Main.ReporterMsg Reporter.ReportListClosed, "ReportListClosed" )
                , ( Main.PanelsMsg (Panels.FileOpened "s1" "web/cart.go" Nothing), "FileOpened" )
                , ( Main.PanelsMsg (Panels.FileLoaded "s1" "web/cart.go" (Err "no")), "FileLoaded" )
                , ( Main.PanelsMsg Panels.FileClosed, "FileClosed" )
                , ( Main.EscapePressed, "EscapePressed" )
                , ( Main.LostThreadMsg (LostThread.LostThreadEscapable "c1"), "LostThreadEscapable" )
                , ( Main.LostThreadMsg LostThread.LostThreadClosed, "LostThreadClosed" )
                , ( Main.ReporterMsg Reporter.ReportDraggedOver, "ReportDraggedOver" )
                , ( Main.PressMsg Press.PressStarted, "PressStarted" )
                , ( Main.PressMsg Press.PressEnded, "PressEnded" )
                , ( Main.TopBarMsg TopBar.NotifyPressed, "NotifyPressed" )
                , ( Main.SchedulerPressed True, "SchedulerPressed" )
                , ( Main.TopBarMsg (TopBar.PushFound Nothing), "PushFound" )
                , ( Main.TopBarMsg (TopBar.PushTurnedOn device), "PushTurnedOn" )
                , ( Main.TopBarMsg (TopBar.PushTurnedOff device), "PushTurnedOff" )
                , ( Main.ReloadPressed, "ReloadPressed" )
                , ( Main.BoardReadsMsg (BoardReads.VisibilityChanged Browser.Events.Visible), "VisibilityChanged" )
                , ( Main.StartFormMsg StartForm.StartOpened, "StartOpened" )
                , ( Main.StartFormMsg StartForm.StartClosed, "StartClosed" )
                , ( Main.StartFormMsg (StartForm.ProjectsLoaded (Ok [ "docket" ])), "ProjectsLoaded" )
                , ( Main.StartFormMsg (StartForm.StartProjectPicked "docket"), "StartProjectPicked" )
                , ( Main.StartFormMsg (StartForm.StartModePicked "auto"), "StartModePicked" )
                , ( Main.StartFormMsg (StartForm.StartPromptTyped "fix"), "StartPromptTyped" )
                , ( Main.StartFormMsg StartForm.StartSubmitted, "StartSubmitted" )
                , ( Main.BacklogTabMsg (BacklogTab.BeadTicked bead), "BeadTicked" )
                , ( Main.BacklogTabMsg BacklogTab.SelectionStartPressed, "SelectionStartPressed" )
                , ( Main.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 1 ConnectionRecord.WorkerAnswered), "ConnectionTested" )
                , ( Main.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = ConnectionRecord.Hidden, at = Time.millisToPosix 1 }), "PageEventSeen" )
                , ( Main.NoOp, "NoOp" )
                ]
            )
        , test "a reply that names the page served is named as the reply" <|
            \_ ->
                TestPage.stepName (Main.BoardReadsMsg (BoardReads.PageServed "build-2" BoardReads.BoardUnchanged))
                    |> Expect.equal "BoardUnchanged"
        , test "a timed reply is named as the reply" <|
            \_ ->
                TestPage.stepName (Main.BoardReadsMsg (BoardReads.CheckTimed { sent = Time.millisToPosix 1, ended = Time.millisToPosix 2 } BoardReads.BoardUnchanged))
                    |> Expect.equal "BoardUnchanged"
        ]


named : ( Main.Msg, String ) -> Test
named ( msg, name ) =
    test name <|
        \_ -> TestPage.stepName msg |> Expect.equal name


bead : { project : String, id : String }
bead =
    { project = "/w/alpha", id = "al-1" }


device : { endpoint : String, p256dh : String, auth : String }
device =
    { endpoint = "https://push.example/1", p256dh = "device-key", auth = "device-secret" }
