module Main exposing (backlogInterval, beadClicksHeard, connectionHeardMsg, connectionRecordTestFor, connectionRecordWriteFor, document, effectsOf, init, main, pageEventHeardMsg, pushHeardMsg, reportStep, requestsFor, restore, storageMsg, ticks, unsentWritesFor, update, view)

import Api
import BacklogTab
import BeadTitles
import Board exposing (Session)
import BoardReads
import Browser
import Browser.Dom as Dom
import Browser.Events
import Browser.Navigation
import CarryOut
import Change
import Connection
import ConnectionRecord
import Dict
import DrawnBoard exposing (drawnBoard, markCards, workLineId)
import Effect exposing (Effect(..), moveTo)
import FeedTab
import Flags exposing (Flags)
import Guide
import HeldShift
import Html exposing (Html, div, text)
import Json.Decode as Decode
import Json.Encode as Encode
import KeyList
import LastMessages
import LostThread
import NewBoard exposing (boardReadsStep)
import Outbox
import Page exposing (Model, Msg(..), beadTitlesStep, pressContext, removingContext, renameContext, reportedPage, shownThreads, tabContext, threadsContext, titlesContext, workContext)
import PageKeys
import Panels
import Ports
import Press
import Priorities
import QueuedChanges
import Refusals
import Removing
import Rename
import ReportStep
import Reporter
import RichView
import Scroll exposing (Motion(..))
import ShownThreads exposing (hasStack)
import StackView
import Start
import StartForm exposing (withForm)
import Sync
import Task
import Threads
import Time
import Title
import TopBar
import WorkTab
import WorkTree


main : Program Flags Model Msg
main =
    Browser.document
        { init = init
        , update = update
        , view = document
        , subscriptions = subscriptions
        }


{-| The backlog's read interval in milliseconds. Each read runs bd list and bd
ready once per known project, so it is far longer than the board's.
-}
backlogInterval : Float
backlogInterval =
    15000


subscriptions : Model -> Sub Msg
subscriptions model =
    if model.screen == "style-guide" then
        Sub.none

    else
        Sub.batch
            [ Sub.batch (List.map (\( interval, tick ) -> Time.every interval (\_ -> tick)) ticks)
            , Browser.Events.onVisibilityChange (BoardReads.VisibilityChanged >> BoardReadsMsg)
            , Browser.Events.onKeyDown (PageKeys.keyDecoder model)
            , Browser.Events.onKeyDown (PageKeys.cardKeyDecoder model)
            , Ports.reportStored storageMsg
            , Ports.pushReported pushHeardMsg
            , Ports.screenAsked TabOpened
            , Ports.connectionTested connectionHeardMsg
            , Ports.pageEventSeen pageEventHeardMsg
            , if Sync.counting model.sync || Outbox.counting model.reporter.reports || Priorities.counting model.priorities || Start.counting model.start.form then
                Time.every 1000 (\_ -> RetryTicked)

              else
                Sub.none
            , Sub.map PressMsg (Press.pressSubscriptions (pressContext model) model.pressed)
            , if beadClicksHeard model then
                Ports.clickedOutsideBead (\() -> PanelsMsg Panels.BeadClosed)

              else
                Sub.none
            ]


{-| Whether the page listens for clicks outside the bead.
-}
beadClicksHeard : Model -> Bool
beadClicksHeard model =
    Panels.outsideClicksHeard (model.lost /= Nothing) model.panels


{-| The page's reads by the clock, as each interval in milliseconds and the
message it sends: the board poll and the backlog's read, on every tab, as each
tab shows the count of ready beads.
-}
ticks : List ( Float, Msg )
ticks =
    [ ( BoardReads.pollInterval, BoardReadsMsg BoardReads.Tick ), ( backlogInterval, BacklogTabMsg BacklogTab.BacklogTick ) ]


{-| Hands the press its message.
-}
pressStep : Press.Msg -> Model -> ( Model, List (Effect Msg) )
pressStep pressMsg model =
    let
        ( pressed, effects ) =
            Press.update (pressContext model) pressMsg model.pressed
    in
    ( { model | pressed = pressed }, List.map (Effect.map PressMsg) effects )


init : Flags -> ( Model, Cmd Msg )
init flags =
    let
        model : Model
        model =
            Page.starting flags
    in
    if model.screen == "style-guide" then
        ( model, Cmd.none )

    else
        -- A message kept in storage has its line before the first board.
        ( Page.settleWorkTab model
        , QueuedChanges.storingFirst (Page.unsentWritesAtStart flags)
            (Cmd.batch
                [ CarryOut.storeReports (Reporter.reportStoreAtStart flags)
                , CarryOut.commandsOf model (startEffects model)
                , readClock
                , ConnectionRecord.connectionRecordWriteAtStart flags |> Maybe.map (ConnectionRecord.storingConnection (ConnectionRecord.connectionRecordTidyAtStart flags)) |> Maybe.withDefault Cmd.none
                ]
            )
        )


{-| This load to write, when the message changes it.
-}
connectionRecordWriteFor : Model -> Msg -> Maybe Encode.Value
connectionRecordWriteFor model msg =
    ConnectionRecord.changedLoad model.connectionRecord (Tuple.first (update msg model)).connectionRecord


{-| The run of failed checks to test, when the message makes a test due.
-}
connectionRecordTestFor : Model -> Msg -> Maybe Int
connectionRecordTestFor model msg =
    effectsOf model msg
        |> List.filterMap (CarryOut.testDueFor model.connectionRecord)
        |> List.head


{-| Asks for the page's zone, which the time of the last reply is shown in.
-}
readClock : Cmd Msg
readClock =
    Task.map2 (\zone time -> BoardReadsMsg (BoardReads.ClockRead (Connection.zoneOffset zone time))) Time.here Time.now
        |> Task.perform identity


{-| Folds the messages through update in order, dropping every command.
-}
restore : List Msg -> Model -> Model
restore msgs model =
    List.foldl (\msg m -> update msg m |> Tuple.first) model msgs


update : Msg -> Model -> ( Model, Cmd Msg )
update msg model =
    let
        ( next, writes, cmd ) =
            updatePage msg model
    in
    ( next
    , besideConnectionRecordCommands
        (List.filterMap identity
            [ Maybe.map (ConnectionRecord.storingConnection Nothing) (ConnectionRecord.changedLoad model.connectionRecord next.connectionRecord) ]
        )
        (QueuedChanges.storingFirst writes cmd)
    )


{-| The page's command beside the record's; with none of the record's, the
page's itself.
-}
besideConnectionRecordCommands : List (Cmd Msg) -> Cmd Msg -> Cmd Msg
besideConnectionRecordCommands commands cmd =
    if List.isEmpty commands then
        cmd

    else
        Cmd.batch (cmd :: commands)


{-| What the message does to the page: the page after it, the writes to the
storage of what is not yet sent and the command to run after them. A message
that is only the record's changes nothing else of the page.
-}
updatePage : Msg -> Model -> ( Model, List Encode.Value, Cmd Msg )
updatePage msg model =
    let
        writing : (Model -> Model -> List Encode.Value) -> ( Model, Cmd Msg ) -> ( Model, List Encode.Value, Cmd Msg )
        writing writes ( next, cmd ) =
            ( next, writes model next, cmd )
    in
    case msg of
        ConnectionRecordMsg recordMsg ->
            let
                ( record, testDue ) =
                    ConnectionRecord.update recordMsg model.connectionRecord
            in
            ( { model | connectionRecord = record }, [], CarryOut.askForTest testDue )

        -- The report's start state replaces the page's, which says nothing
        -- about what this browser has yet to send.
        ReportLoaded _ ->
            writing QueuedChanges.queueWrites (updateAndSettle msg model)

        _ ->
            writing QueuedChanges.unsentWrites (updateAndSettle msg model)


{-| What handling a message gave: the page it acted on, the page after it, and
what it asks to be done.
-}
type alias Handled =
    { acted : Model
    , changed : Model
    , effects : List (Effect Msg)
    }


{-| Handles the message. The owner's change to a page restored from a report acts
on the page without the saved changes, so that cards show the board's state:
which card comes next depends on it, so the message is then handled again from
there.
-}
handled : Msg -> Model -> Handled
handled msg model =
    let
        from : Model -> Handled
        from before =
            let
                ( changed, effects ) =
                    step msg before
            in
            { acted = before, changed = changed, effects = effects }

        asIs : Handled
        asIs =
            from model
    in
    if List.any CarryOut.isOwners asIs.effects && Sync.discardRestored model.sync /= model.sync then
        from (markCards { model | sync = Sync.discardRestored model.sync })

    else
        asIs


{-| `update` for any message but the connection record's own: it carries out
what the message asks and brings the page up to date.
-}
updateAndSettle : Msg -> Model -> ( Model, Cmd Msg )
updateAndSettle msg model =
    let
        { acted, changed, effects } =
            handled msg model

        ( carried, left ) =
            CarryOut.carryOut changed effects

        stepped : Cmd Msg
        stepped =
            CarryOut.commandsOf acted left

        next : Model
        next =
            followTicks carried

        unmarked : Model
        unmarked =
            { next | heldShift = HeldShift.unmarkChangedBoxes (boxText acted) (boxText next) acted.heldShift next.heldShift }

        marked : Model
        marked =
            foldGoneFirstPrompts (dropGoneQuestion (Page.settleWorkTab (closeRenameBoxIfGone (settleThreads model (markCards unmarked)))))
    in
    ( { marked | history = ReportStep.historyWith (reportStep model msg) marked.history }
    , FeedTab.holdingFeed ( model.board, model.sync ) ( marked.board, marked.sync ) stepped
    )


{-| Hands the threads their message.
-}
threadsStep : Threads.Msg -> Model -> ( Model, List (Effect Msg) )
threadsStep threadsMsg model =
    let
        ( threads, effects ) =
            Threads.update (threadsContext model) threadsMsg model.threads
    in
    ( { model | threads = threads }, List.map (Effect.map ThreadsMsg) effects )


{-| Brings the threads up to what the page now shows, given the page before the
message.
-}
settleThreads : Model -> Model -> Model
settleThreads before =
    Page.withThreads (Threads.settle ( threadsContext before, before.threads ))


{-| Hands the Work tab its message.
-}
workTabStep : WorkTab.Msg -> Model -> ( Model, List (Effect Msg) )
workTabStep tabMsg model =
    let
        ( workTab, effects ) =
            WorkTab.update (workContext model) tabMsg model.workTab
    in
    ( { model | workTab = workTab }, List.map (Effect.map WorkTabMsg) effects )


{-| Hands renaming its message.
-}
renameStep : Rename.Msg -> Model -> ( Model, List (Effect Msg) )
renameStep renameMsg model =
    let
        ( renameBox, effects ) =
            Rename.update (renameContext model) renameMsg model.renameBox
    in
    ( { model | renameBox = renameBox }, List.map (Effect.map RenameMsg) effects )


{-| Closes the rename box whose stack or Work line the page no longer shows.
-}
closeRenameBoxIfGone : Model -> Model
closeRenameBoxIfGone model =
    let
        hasLine : Rename.RenameBox -> Bool
        hasLine box =
            WorkTab.workTree (workContext model) model.workTab
                |> List.any (\p -> p.name == box.project && List.any (\n -> n.id == box.session) p.sessions)
    in
    { model | renameBox = Rename.closeGoneRenameBox (hasStack (shownThreads model)) hasLine model.renameBox }


{-| Hands removing its message.
-}
removingStep : Removing.Msg -> Model -> ( Model, List (Effect Msg) )
removingStep removingMsg model =
    let
        ( removing, effects ) =
            Removing.update (removingContext model) removingMsg model.removing
    in
    ( { model | removing = removing }, List.map (Effect.map RemovingMsg) effects )


{-| Drops the question about removing a session once what it was asked under is
gone.
-}
dropGoneQuestion : Model -> Model
dropGoneQuestion model =
    { model | removing = Removing.dropStaleQuestion (hasStack (shownThreads model)) (removingContext model) model.removing }


{-| Hands the folded messages their message.
-}
lastMessagesStep : LastMessages.Msg -> Model -> ( Model, List (Effect Msg) )
lastMessagesStep lastMessagesMsg model =
    let
        ( openMessages, effects ) =
            LastMessages.update lastMessagesMsg model.openMessages
    in
    ( { model | openMessages = openMessages }, List.map (Effect.map LastMessagesMsg) effects )


{-| Hands the key list its message.
-}
keyListStep : KeyList.Msg -> Model -> ( Model, List (Effect Msg) )
keyListStep keyListMsg model =
    let
        ( keyList, effects ) =
            KeyList.update keyListMsg model.keyList
    in
    ( { model | keyList = keyList }, List.map (Effect.map KeyListMsg) effects )


{-| Hands the dialog of a lost thread its message.
-}
lostThreadStep : LostThread.Msg -> Model -> ( Model, List (Effect Msg) )
lostThreadStep lostThreadMsg model =
    let
        ( lost, effects ) =
            LostThread.update lostThreadMsg model.lost
    in
    ( { model | lost = lost }, List.map (Effect.map LostThreadMsg) effects )


{-| Hands held Shift its message.
-}
heldShiftStep : HeldShift.Msg -> Model -> ( Model, List (Effect Msg) )
heldShiftStep heldShiftMsg model =
    let
        ( heldShift, effects ) =
            HeldShift.update heldShiftMsg model.heldShift
    in
    ( { model | heldShift = heldShift }, List.map (Effect.map HeldShiftMsg) effects )


{-| Hands the bar its message.
-}
topBarStep : TopBar.Msg -> Model -> ( Model, List (Effect Msg) )
topBarStep barMsg model =
    let
        ( push, effects ) =
            TopBar.update { board = model.board, sync = model.sync } barMsg model.push
    in
    ( { model | push = push }, List.map (Effect.map TopBarMsg) effects )


{-| Folds the first prompt of a session the page draws no stack for.
-}
foldGoneFirstPrompts : Model -> Model
foldGoneFirstPrompts model =
    { model | openMessages = LastMessages.forgetFirstPrompts (hasStack (shownThreads model)) model.openMessages }


{-| The text of this box; nothing for one never typed in or closed.
-}
boxText : Model -> String -> Maybe String
boxText model box =
    if box == Reporter.reportBoxKey then
        Maybe.map .text model.reporter.reporter

    else if box == Rename.renameBoxKey then
        Maybe.map .text model.renameBox

    else
        case WorkTab.messageBoxOf box model.workTab of
            Just open ->
                Just open.text

            Nothing ->
                Dict.get box model.threads.typed


{-| The writes to the storage of what is not yet sent that the message causes.
-}
unsentWritesFor : Model -> Msg -> List Encode.Value
unsentWritesFor model msg =
    let
        ( _, writes, _ ) =
            updatePage msg model
    in
    writes


{-| How a report lists the message, given the page before it. Polling and
dragging traffic is left out: a tick, an unchanged board or a dragover (the
browser repeats it all the while a drag sits over the drop area) changes nothing
a report needs to list. A second of a retry wait is left out too. A reply wrapped
with what was read off it is listed as the reply.
-}
reportStep : Model -> Msg -> ReportStep.Step
reportStep model msg =
    case msg of
        Started ->
            ReportStep.Listed "Started"

        BoardReadsMsg boardMsg ->
            BoardReads.reportStep boardMsg

        ThreadsMsg threadsMsg ->
            Threads.reportStep threadsMsg

        RemovingMsg removingMsg ->
            Removing.reportStep removingMsg

        BacklogTabMsg tabMsg ->
            BacklogTab.reportStep (tabContext model) tabMsg model.backlogTab

        TabOpened _ ->
            ReportStep.Listed "TabOpened"

        LastMessagesMsg lastMessagesMsg ->
            LastMessages.reportStep lastMessagesMsg

        WorkTabMsg tabMsg ->
            WorkTab.reportStep tabMsg

        WorkSessionPressed _ _ ->
            ReportStep.Listed "WorkSessionPressed"

        FeedTabMsg tabMsg ->
            FeedTab.reportStep tabMsg

        RenameMsg renameMsg ->
            Rename.reportStep renameMsg

        ChangeReplied _ _ ->
            ReportStep.Listed "ChangeReplied"

        RetryTicked ->
            ReportStep.Unlisted "RetryTicked"

        ReporterMsg reporterMsg ->
            Reporter.reportStep reporterMsg

        HeldShiftMsg heldShiftMsg ->
            HeldShift.reportStep heldShiftMsg

        ReportLoaded _ ->
            ReportStep.Listed "ReportLoaded"

        PanelsMsg panelsMsg ->
            Panels.reportStep panelsMsg

        BeadTitlesMsg beadTitlesMsg ->
            BeadTitles.reportStep beadTitlesMsg

        KeyListMsg keyListMsg ->
            KeyList.reportStep keyListMsg

        EscapePressed ->
            ReportStep.Listed "EscapePressed"

        LostThreadMsg lostThreadMsg ->
            LostThread.reportStep lostThreadMsg

        PressMsg pressMsg ->
            Press.reportStep pressMsg

        TopBarMsg barMsg ->
            TopBar.reportStep barMsg

        SchedulerPressed _ ->
            ReportStep.Listed "SchedulerPressed"

        ReloadPressed ->
            ReportStep.Unlisted "ReloadPressed"

        StartFormMsg formMsg ->
            StartForm.reportStep formMsg

        ConnectionRecordMsg recordMsg ->
            ConnectionRecord.reportStep recordMsg

        NoOp ->
            ReportStep.Listed "NoOp"


{-| Shows a tab's screen, which ends any typing; opening the screen already
shown changes nothing in the model. The shell hears of both, as a report's
address is not its screen's. With fromTop the screen is shown from its top and
not where it was left.
-}
openTab : { screen : String, fromTop : Bool } -> Model -> ( Model, List (Effect Msg) )
openTab { screen, fromTop } model =
    let
        shown : Model
        shown =
            if screen == model.screen then
                model

            else
                { model | screen = screen, threads = Threads.leaveTyping model.threads, pressed = Nothing, beadTitles = BeadTitles.endHover model.beadTitles, backlogTab = BacklogTab.closeChoices model.backlogTab }
    in
    ( shown
    , Do (Ports.showScreen { from = model.screen, to = screen, fromTop = fromTop })
        :: (if screen == "backlog" then
                [ Effect.map BacklogTabMsg (BacklogTab.read model.page) ]

            else
                []
           )
    )


step : Msg -> Model -> ( Model, List (Effect Msg) )
step msg model =
    case msg of
        Started ->
            ( model, startEffects model )

        BoardReadsMsg boardMsg ->
            boardReadsStep boardMsg model

        BacklogTabMsg tabMsg ->
            backlogStep tabMsg model

        TabOpened screen ->
            openTab { screen = screen, fromTop = False } model

        WorkSessionPressed project session ->
            -- From the top: a line that has gone by the time of the press then
            -- leaves Work at its top, not where it was left.
            openTab { screen = "work", fromTop = True } { model | workTab = WorkTab.unfold project model.workTab }
                |> Tuple.mapSecond (\effects -> effects ++ moveTo (Scroll.Element (workLineId project session)) Jump)

        ReporterMsg reporterMsg ->
            reporterStep reporterMsg model

        ReloadPressed ->
            ( model, [ Do Browser.Navigation.reload ] )

        ThreadsMsg threadsMsg ->
            threadsStep threadsMsg model

        PressMsg pressMsg ->
            pressStep pressMsg model

        ChangeReplied id reply ->
            QueuedChanges.takeReply id reply model

        StartFormMsg formMsg ->
            let
                ( start, effects ) =
                    StartForm.update { page = model.page } formMsg model.start
            in
            ( { model | start = start }, List.map (Effect.map StartFormMsg) effects )

        RetryTicked ->
            QueuedChanges.secondGone model

        RemovingMsg removingMsg ->
            removingStep removingMsg model

        SchedulerPressed on ->
            ( model, [ Made (Change.draft (Change.SwitchScheduler { on = on })) ] )

        WorkTabMsg tabMsg ->
            workTabStep tabMsg model

        RenameMsg renameMsg ->
            renameStep renameMsg model

        FeedTabMsg tabMsg ->
            ( model, List.map (Effect.map FeedTabMsg) (FeedTab.update tabMsg) )

        HeldShiftMsg heldShiftMsg ->
            heldShiftStep heldShiftMsg model

        LastMessagesMsg lastMessagesMsg ->
            lastMessagesStep lastMessagesMsg model

        KeyListMsg keyListMsg ->
            keyListStep keyListMsg model

        LostThreadMsg lostThreadMsg ->
            lostThreadStep lostThreadMsg model

        EscapePressed ->
            ( PageKeys.closeOnEscape model, [] )

        PanelsMsg panelsMsg ->
            let
                ( panels, effects ) =
                    Panels.update { page = model.page } panelsMsg model.panels
            in
            ( { model | panels = panels }, List.map (Effect.map PanelsMsg) effects )

        BeadTitlesMsg beadTitlesMsg ->
            beadTitlesStep (BeadTitles.update (titlesContext model) beadTitlesMsg) model

        TopBarMsg barMsg ->
            topBarStep barMsg model

        ReportLoaded (Ok report) ->
            case report.model of
                Just saved ->
                    ( Page.restoreReport saved report.messages { model | restoring = Nothing }
                    , [ Run (Task.perform (\_ -> NoOp) (Dom.setViewport report.scroll.x report.scroll.y)) ]
                    )

                Nothing ->
                    showPresentBoard "This report is too old to open in this docket." model

        ReportLoaded (Err error) ->
            showPresentBoard error model

        ConnectionRecordMsg _ ->
            ( model, [] )

        NoOp ->
            ( model, [] )


{-| Hands the tab its message.
-}
backlogStep : BacklogTab.Msg -> Model -> ( Model, List (Effect Msg) )
backlogStep tabMsg model =
    let
        ( tab, effects ) =
            BacklogTab.update (tabContext model) tabMsg model.backlogTab
    in
    ( { model | backlogTab = tab }, List.map (Effect.map BacklogTabMsg) effects )


{-| Puts the ticks in the order the backlog shows them, drops those it no longer
lists, and gives a start form on beads the ones left.
-}
followTicks : Model -> Model
followTicks model =
    if List.isEmpty model.backlogTab.ticked && model.start.form.beads == Nothing then
        model

    else
        let
            tab : BacklogTab.State
            tab =
                model.backlogTab

            followed : BacklogTab.State
            followed =
                { tab | ticked = BacklogTab.stillListed (BacklogTab.drawnProjects model.priorities tab) tab.ticked }
        in
        { model | backlogTab = followed, start = withForm (Start.follow (BacklogTab.selectionOf followed) model.start.form) model.start }


beadHovered : String -> String -> RichView.Anchor -> Msg
beadHovered id project anchor =
    BeadTitlesMsg (BeadTitles.BeadHovered id project anchor)


beadHoverEnded : Msg
beadHoverEnded =
    BeadTitlesMsg BeadTitles.BeadHoverEnded


{-| Hands the reporter its message.
-}
reporterStep : Reporter.Msg -> Model -> ( Model, List (Effect Msg) )
reporterStep reporterMsg model =
    let
        ( reporter, effects ) =
            Reporter.update { page = model.page, snapshot = reportedPage model } reporterMsg model.reporter
    in
    ( { model | reporter = reporter }, List.map (Effect.map ReporterMsg) effects )


{-| What the shell reports of web push, as a message: NoOp for what the bar
cannot read.
-}
pushHeardMsg : Decode.Value -> Msg
pushHeardMsg value =
    TopBar.pushReportedMsg value
        |> Maybe.map TopBarMsg
        |> Maybe.withDefault NoOp


{-| What the shell found in a test of the connection, as a message: NoOp for
what the record cannot read.
-}
connectionHeardMsg : Decode.Value -> Msg
connectionHeardMsg value =
    ConnectionRecord.connectionTestedMsg value
        |> Maybe.map ConnectionRecordMsg
        |> Maybe.withDefault NoOp


{-| An event of the page as the shell saw it, as a message: NoOp for what the
record cannot read.
-}
pageEventHeardMsg : Decode.Value -> Msg
pageEventHeardMsg value =
    ConnectionRecord.pageEventSeenMsg value
        |> Maybe.map ConnectionRecordMsg
        |> Maybe.withDefault NoOp


{-| Reads what storage answers; anything else is NoOp.
-}
storageMsg : Decode.Value -> Msg
storageMsg =
    Reporter.reportStoredMsg >> Maybe.map ReporterMsg >> Maybe.withDefault NoOp


{-| Stops waiting for a report, says why it is not shown and reads the board as
on a normal start.
-}
showPresentBoard : String -> Model -> ( Model, List (Effect Msg) )
showPresentBoard why model =
    let
        loaded : Model
        loaded =
            { model | restoring = Nothing, notice = Just why }
    in
    ( loaded, startEffects loaded )


{-| The requests a message sets off.
-}
requestsFor : Model -> Msg -> List Api.Request
requestsFor model msg =
    List.filterMap
        (\effect ->
            case effect of
                Ask request _ ->
                    Just request

                CheckBoard ->
                    Just (BoardReads.nextBoardRequest model)

                _ ->
                    Nothing
        )
        (effectsOf model msg)


{-| What handling the message asks to be done: update carries out these.
-}
effectsOf : Model -> Msg -> List (Effect Msg)
effectsOf model msg =
    let
        { changed, effects } =
            handled msg model
    in
    Tuple.second (CarryOut.carryOut changed effects)


{-| What the page asks for as it starts: the report it restores, or else what it
has yet to send, the board and the backlog.
-}
startEffects : Model -> List (Effect Msg)
startEffects model =
    case model.restoring of
        Just id ->
            [ Ask (Api.reportFetchRequest model.page id) (Page.reportResult id >> ReportLoaded) ]

        Nothing ->
            QueuedChanges.toSend model
                ++ (if model.start.form.shown && Start.unlisted model.start.form then
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                    else
                        []
                   )
                ++ [ CheckBoard, Effect.map BacklogTabMsg (BacklogTab.read model.page) ]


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


{-| What the tabs share, over the screen's own content.
-}
viewApp : Model -> Html Msg
viewApp model =
    div (PageKeys.choiceKeyGuard model ++ LostThread.inertBehind model.lost)
        (viewReporter model
            :: Panels.viewBeadPanel PanelsMsg model.panels.bead
            :: BeadTitles.viewBeadTitle model.beadTitles
            :: Panels.viewFilePanel PanelsMsg model.panels.file
            :: TopBar.viewSync ReloadPressed model
            :: TopBar.viewBar (barShown model)
            :: TopBar.viewMasthead TopBarMsg { screen = model.screen, restoring = model.restoring, drawn = drawnBoard model, board = model.board, sync = model.sync } model.push
            :: viewScreen model
        )


viewScreen : Model -> List (Html Msg)
viewScreen model =
    case model.screen of
        "backlog" ->
            BacklogTab.viewBacklog
                { toMsg = BacklogTabMsg
                , priorities = model.priorities
                , scheduler = viewScheduler model
                , onBead = \id project -> PanelsMsg (Panels.BeadOpened id project)
                , onBeadHover = beadHovered
                , onBeadLeave = beadHoverEnded
                , sessionOf = sessionOf model
                }
                model.backlogTab

        "work" ->
            [ WorkTab.viewWork
                { toMsg = WorkTabMsg
                , context = workContext model
                , connection = model.connection
                , boardArrived = model.boardArrived
                , shift = HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift
                , links = sessionLinks model.board.prefixes
                , onBead = \id project -> PanelsMsg (Panels.BeadOpened id project)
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
                model.workTab
            ]

        "feed" ->
            [ FeedTab.viewFeed
                { toMsg = FeedTabMsg
                , onBead = \id project -> PanelsMsg (Panels.BeadOpened id project)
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


{-| The scheduler's switch, as the owner's newest press the board does not show
says, else as the board does; nothing before the page has a board.
-}
viewScheduler : Model -> Html Msg
viewScheduler model =
    if model.boardArrived then
        let
            switching : { on : Maybe Bool, unsent : Bool }
            switching =
                Sync.switching model.sync
        in
        BacklogTab.schedulerSwitch
            { on = Maybe.withDefault model.board.schedulerOn switching.on
            , unsent = switching.unsent
            , refused = Refusals.why Change.OnScheduler (Sync.refusals model.sync)
            , onPress = SchedulerPressed
            }

    else
        text ""


{-| The button a bead's line names its session with, if it has one.
-}
sessionOf : Model -> String -> String -> Maybe { label : String, onPress : Msg }
sessionOf model projectName bead =
    WorkTree.sessionOn (drawnBoard model) projectName bead
        |> Maybe.map (\on -> { label = on.label, onPress = WorkSessionPressed projectName on.session })


{-| What the bar shows of the page's other parts.
-}
barShown : Model -> TopBar.Shown Msg
barShown model =
    { screen = model.screen
    , restoring = model.restoring
    , drawn = drawnBoard model
    , ready = Maybe.map BacklogTab.readyCount model.backlogTab.backlog
    , unread = List.length (FeedTab.unreadEntries model.board.feed model.sync)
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
    , onBead = \id -> PanelsMsg (Panels.BeadOpened id session.project)
    , onBeadHover = \id anchor -> beadHovered id session.project anchor
    , onBeadLeave = beadHoverEnded
    , project = session.project
    , onFile = \path line -> PanelsMsg (Panels.FileOpened session.session path line)
    , linkFiles = True
    }


viewReporter : Model -> Html Msg
viewReporter model =
    -- Each part keeps its place, an empty node standing in for an absent one:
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
            , onBead = \id -> PanelsMsg (Panels.BeadOpened id "")
            , onBeadHover = \id anchor -> beadHovered id "" anchor
            , onBeadLeave = beadHoverEnded
            , onFile = \_ _ -> NoOp
            }
            { board = model.board, connection = model.connection, backlog = model.backlogTab.backlog }
            model.reporter
        ]
