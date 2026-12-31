module Page.PageView exposing (document, view)

{-| What the page draws around its components: which stand on a screen and in
what order, what each is handed, and what the bar shows of the others. How a
component is drawn is in its own module.
-}

import Backlog.BacklogSection as BacklogSection
import Backlog.SlotsLine as SlotsLine
import Browser
import Feed.FeedSection as FeedSection
import Html exposing (Html, div, text)
import Kit.HeldShift as HeldShift
import Kit.RichView as RichView
import Page.BeadTitles as BeadTitles
import Page.Guide as Guide
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page exposing (Model, Msg(..), removingContext, renameContext, threadsContext, workContext)
import Page.PageKeys as PageKeys
import Page.Title as Title
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import Sessions.StartForm as StartForm
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.ShownSnapshot exposing (drawnBoard)
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot exposing (Session)
import Threads.LostThread as LostThread
import Threads.StackView as StackView
import Trends.TrendsSection as TrendsSection
import Work.WorkLines as WorkLines
import Work.WorkSection as WorkSection


document : Model -> Browser.Document Msg
document model =
    { title =
        if model.screen == "style-guide" then
            "docket"

        else
            Title.fromBoard (drawnBoard model)
    , body = [ view model, LostThread.viewLost LostThreadMsg model.lost ]
    }


view : Model -> Html Msg
view model =
    if model.screen == "style-guide" then
        Guide.view NoOp

    else
        viewApp model


{-| What the sections share, over the screen's own content.
-}
viewApp : Model -> Html Msg
viewApp model =
    div (PageKeys.choiceKeyGuard model ++ LostThread.inertBehind model.lost)
        (viewReporter model
            :: Modals.viewBeadPanel ModalsMsg model.modals.bead
            :: BeadTitles.viewBeadTitle model.beadTitles
            :: Modals.viewFilePanel ModalsMsg model.modals.file
            :: TopBar.viewSync ReloadPressed model
            :: TopBar.viewBar (barShown model)
            :: TopBar.viewMasthead TopBarMsg { screen = model.screen, restoring = model.restoring, drawn = drawnBoard model, board = model.board, sync = model.sync } model.push
            :: viewScreen model
        )


viewScreen : Model -> List (Html Msg)
viewScreen model =
    case model.screen of
        "backlog" ->
            BacklogSection.viewBacklog
                { toMsg = BacklogSectionMsg
                , priorities = model.priorities
                , scheduler = viewScheduler model
                , onBead = \id project -> ModalsMsg (Modals.BeadOpened id project)
                , onBeadHover = beadHovered
                , onBeadLeave = beadHoverEnded
                , sessionOf = sessionOf model
                }
                model.backlogSection

        "work" ->
            [ WorkSection.viewWork
                { toMsg = WorkSectionMsg
                , context = workContext model
                , connection = model.connection
                , boardArrived = model.boardArrived
                , shift = HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift
                , links = sessionLinks model.board.prefixes
                , onBead = \id project -> ModalsMsg (Modals.BeadOpened id project)
                , onBeadHover = beadHovered
                , onBeadLeave = beadHoverEnded
                , rename = model.renameBox
                , renameContext = renameContext model
                , onRename = RenameMsg
                , removing = model.removing
                , removingContext = removingContext model
                , onRemoving = RemovingMsg
                , lastMessages = model.openMessages
                , onLastMessages = LastMessagesMsg
                }
                model.workSection
            ]

        "trends" ->
            [ TrendsSection.viewTrends
                { toMsg = TrendsSectionMsg
                , onAddress = TrendsOpened
                , onBead = \id project -> ModalsMsg (Modals.BeadOpened id project)
                , onBeadHover = beadHovered
                , onBeadLeave = beadHoverEnded
                , touch = model.touch
                , state = model.trendsSection
                }
            ]

        "feed" ->
            [ FeedSection.viewFeed
                { toMsg = FeedSectionMsg
                , onBead = \id project -> ModalsMsg (Modals.BeadOpened id project)
                , onBeadHover = beadHovered
                , onBeadLeave = beadHoverEnded
                , onFile = NoOp
                , arrived = model.boardArrived
                , board = model.board
                , sync = model.sync
                , connection = model.connection
                }
            ]

        _ ->
            StackView.viewBoard
                { restoring = model.restoring /= Nothing
                , beadTitles = model.beadTitles.beadTitles
                , press = model.pressed
                , heldShift = model.heldShift
                , touch = model.touch
                , rename = model.renameBox
                , renameContext = renameContext model
                , removing = model.removing
                , lastMessages = model.openMessages
                , onThreads = ThreadsMsg
                , onPress = PressMsg
                , onHeldShift = HeldShiftMsg
                , onRename = RenameMsg
                , onRemoving = RemovingMsg
                , onLastMessages = LastMessagesMsg
                , links = sessionLinks model.board.prefixes
                }
                (threadsContext model)
                model.threads


{-| The scheduler's switch, as the owner's newest press the snapshot does not
show says, else as the snapshot does; nothing before the page has a snapshot.
-}
viewScheduler : Model -> Html Msg
viewScheduler model =
    if model.boardArrived then
        let
            switching : { on : Maybe Bool, unsent : Bool }
            switching =
                UnsentChanges.switching model.sync

            on : Bool
            on =
                Maybe.withDefault model.board.schedulerOn switching.on
        in
        BacklogSection.schedulerSwitch
            { on = on
            , next = model.board.schedulerNext
            , slots =
                BacklogSection.viewSlots
                    { toMsg = BacklogSectionMsg
                    , held = model.board.schedulerSlots
                    , set = UnsentChanges.settingSlots model.sync
                    , refused = Refusals.refusedSlots (UnsentChanges.refusals model.sync)
                    }
                    model.backlogSection
            , line = Maybe.andThen (SlotsLine.words { on = on }) model.board.schedulerSlots
            , unsent = switching.unsent
            , refused = Refusals.why Change.OnScheduler (UnsentChanges.refusals model.sync)
            , onPress = SchedulerPressed
            }

    else
        text ""


{-| The button a bead's line names its session with, if it has one.
-}
sessionOf : Model -> String -> String -> Maybe { label : String, onPress : Msg }
sessionOf model projectName bead =
    WorkLines.sessionOn (drawnBoard model) projectName bead
        |> Maybe.map (\on -> { label = on.label, onPress = WorkSessionPressed projectName on.session })


{-| What the bar shows of the page's other components.
-}
barShown : Model -> TopBar.Shown Msg
barShown model =
    { screen = model.screen
    , restoring = model.restoring
    , drawn = drawnBoard model
    , ready = Maybe.map BacklogSection.readyCount model.backlogSection.backlog
    , unread = List.length (FeedSection.unreadEntries model.board.feed model.sync)
    , hinted = model.threads.typing == Nothing && model.reporter.reporter == Nothing
    , hint = KeyList.keysHint
    , start = StartForm.startButton { unsent = model.start.form.wait /= Nothing && not model.start.form.shown, onOpen = StartFormMsg StartForm.StartOpened }
    , report = Reporter.reportButton { onOpen = ReporterMsg Reporter.ReportOpened }
    , reports =
        Reporter.reportsButton
            { unhandled = List.length (List.filter (.bead >> (==) "") model.board.reports)
            , onPress = ReporterMsg Reporter.ReportListToggled
            }
    , onOpen = TabOpened
    }


{-| Where a press on a link in a session's text goes: a bead opens in the
session's project, a file for the session.
-}
sessionLinks : List String -> Session -> RichView.Links Msg
sessionLinks prefixes session =
    { prefixes = prefixes
    , onBead = \id -> ModalsMsg (Modals.BeadOpened id session.project)
    , onBeadHover = \id anchor -> beadHovered id session.project anchor
    , onBeadLeave = beadHoverEnded
    , project = session.project
    , onFile = \path line -> ModalsMsg (Modals.FileOpened session.session path line)
    , linkFiles = True
    }


viewReporter : Model -> Html Msg
viewReporter model =
    -- Each child keeps its place, an empty node standing in for an absent one:
    -- a box redrawn because the notice came would lose the owner's cursor.
    div []
        [ Reporter.viewUnsent ReporterMsg model.reporter
        , Maybe.map TopBar.notice model.notice |> Maybe.withDefault (text "")
        , Reporter.viewReportBox ReporterMsg (HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift Reporter.reportBoxKey) model.reporter
        , KeyList.viewKeyList KeyListMsg model.screen model.keyList
        , if model.newerPage then
            TopBar.reloadBar { onReload = ReloadPressed }

          else
            text ""
        , StartForm.viewStart StartFormMsg model.start
        , Reporter.viewReportList
            { toMsg = ReporterMsg
            , onBead = \id -> ModalsMsg (Modals.BeadOpened id "")
            , onBeadHover = \id anchor -> beadHovered id "" anchor
            , onBeadLeave = beadHoverEnded
            , onFile = \_ _ -> NoOp
            }
            { board = model.board, connection = model.connection, backlog = model.backlogSection.backlog }
            model.reporter
        ]


beadHovered : String -> String -> RichView.Anchor -> Msg
beadHovered id project anchor =
    BeadTitlesMsg (BeadTitles.BeadHovered id project anchor)


beadHoverEnded : Msg
beadHoverEnded =
    BeadTitlesMsg BeadTitles.BeadHoverEnded
