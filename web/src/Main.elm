module Main exposing (backlogInterval, beadClicksHeard, connectionHeardMsg, connectionRecordTestFor, connectionRecordWriteFor, effectsOf, init, main, pageEventHeardMsg, pushHeardMsg, reportStep, requestsFor, restore, storageMsg, ticks, unsentWritesFor, update)

{-| Starts the page and hands each message to the component it belongs to. It
holds no rule of its own.
-}

import Backlog.BacklogSection as BacklogSection
import Browser
import Browser.Dom as Dom
import Browser.Events
import Browser.Navigation
import Connection.Connection as Connection
import Connection.ConnectionRecord as ConnectionRecord
import Connection.Effect as Effect exposing (Effect(..))
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Feed.FeedSection as FeedSection
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Flags exposing (Flags)
import Kit.HeldShift as HeldShift
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import Page.BeadTitles as BeadTitles
import Page.CarryOut as CarryOut
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.NewSnapshot exposing (snapshotReadsStep)
import Page.OpenSection exposing (openSection, openTrends, openWorkAt)
import Page.Page as Page exposing (Model, Msg(..), beadTitlesStep, pressContext, removingContext, renameContext, reportedPage, tabContext, threadsContext, titlesContext, trendsContext, workContext)
import Page.PageKeys as PageKeys
import Page.PageView as PageView
import Page.SendingChanges as SendingChanges
import Page.Tidy as Tidy
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import Sessions.StartForm as StartForm
import State.Changes.Change as Change
import State.Changes.Start as Start
import State.Changes.UnsentChanges as UnsentChanges
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Changes.UnsentReports as UnsentReports
import Task
import Threads.LostThread as LostThread
import Threads.Press as Press
import Threads.Threads as Threads
import Time
import Trends.TrendsSection as TrendsSection
import Work.WorkSection as WorkSection


main : Program Flags Model Msg
main =
    Browser.document
        { init = init
        , update = update
        , view = PageView.document
        , subscriptions = subscriptions
        }


{-| The backlog's read interval in milliseconds. Each read runs bd list and bd
ready once per known project, so it is far longer than the snapshot's.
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
            , Browser.Events.onVisibilityChange (SnapshotReads.VisibilityChanged >> SnapshotReadsMsg)
            , Browser.Events.onKeyDown (PageKeys.keyDecoder model)
            , Browser.Events.onKeyDown (PageKeys.cardKeyDecoder model)
            , Ports.reportStored storageMsg
            , Ports.pushReported pushHeardMsg
            , Ports.screenAsked screenAskedMsg
            , Ports.connectionTested connectionHeardMsg
            , Ports.pageEventSeen pageEventHeardMsg
            , if UnsentChanges.counting model.sync || UnsentReports.counting model.reporter.reports || UnsentPriorities.counting model.priorities || Start.counting model.start.form then
                Time.every 1000 (\_ -> RetryTicked)

              else
                Sub.none
            , Sub.map PressMsg (Press.pressSubscriptions (pressContext model) model.pressed)
            , if beadClicksHeard model then
                Ports.clickedOutsideBead (\() -> ModalsMsg Modals.BeadClosed)

              else
                Sub.none
            ]


{-| Whether the page listens for clicks outside the bead.
-}
beadClicksHeard : Model -> Bool
beadClicksHeard model =
    Modals.outsideClicksHeard (model.lost /= Nothing) model.modals


{-| The page's reads by the clock, as each interval in milliseconds and the
message it sends: the snapshot poll and the backlog's read, on every section, as
each section shows the count of ready beads, and the Trends section's read, which
it makes only while it is shown.
-}
ticks : List ( Float, Msg )
ticks =
    [ ( SnapshotReads.pollInterval, SnapshotReadsMsg SnapshotReads.Tick ), ( backlogInterval, BacklogSectionMsg BacklogSection.BacklogTick ), ( 60000, TrendsSectionMsg TrendsSection.TrendsTick ) ]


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
        -- A message kept in storage has its line before the first snapshot.
        ( Page.settleWorkTab model
        , SendingChanges.storingFirst (Page.unsentWritesAtStart flags)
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
    Task.map2 (\zone time -> SnapshotReadsMsg (SnapshotReads.ClockRead (Connection.zoneOffset zone time))) Time.here Time.now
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
        (SendingChanges.storingFirst writes cmd)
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
    case msg of
        ConnectionRecordMsg recordMsg ->
            let
                ( record, testDue ) =
                    ConnectionRecord.update recordMsg model.connectionRecord
            in
            ( { model | connectionRecord = record }, [], CarryOut.askForTest testDue )

        _ ->
            let
                ( next, cmd ) =
                    updateAndSettle msg model
            in
            ( next, SendingChanges.writesAfter msg model next, cmd )


{-| What handling a message gave: the page it acted on, the page after it, and
what it asks to be done.
-}
type alias Handled =
    { acted : Model
    , changed : Model
    , effects : List (Effect Msg)
    }


{-| Handles the message. The owner's change to a page restored from a report acts
on the page without the saved changes, so that cards show what the snapshot
holds: which card comes next depends on it, so the message is then handled again
from there.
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
    case CarryOut.leaveReport asIs.effects model of
        Just left ->
            from left

        Nothing ->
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

        marked : Model
        marked =
            Tidy.tidy { before = model, acted = acted } carried
    in
    ( { marked | history = ReportStep.historyWith (reportStep model msg) marked.history }
    , FeedSection.holdingFeed ( model.board, model.sync ) ( marked.board, marked.sync ) stepped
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


{-| Hands the Work section its message.
-}
workTabStep : WorkSection.Msg -> Model -> ( Model, List (Effect Msg) )
workTabStep tabMsg model =
    let
        ( workSection, effects ) =
            WorkSection.update (workContext model) tabMsg model.workSection
    in
    ( { model | workSection = workSection }, List.map (Effect.map WorkSectionMsg) effects )


{-| Hands renaming its message.
-}
renameStep : Rename.Msg -> Model -> ( Model, List (Effect Msg) )
renameStep renameMsg model =
    let
        ( renameBox, effects ) =
            Rename.update (renameContext model) renameMsg model.renameBox
    in
    ( { model | renameBox = renameBox }, List.map (Effect.map RenameMsg) effects )


{-| Hands removing its message.
-}
removingStep : Removing.Msg -> Model -> ( Model, List (Effect Msg) )
removingStep removingMsg model =
    let
        ( removing, effects ) =
            Removing.update (removingContext model) removingMsg model.removing
    in
    ( { model | removing = removing }, List.map (Effect.map RemovingMsg) effects )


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


{-| Hands the bar its message.
-}
topBarStep : TopBar.Msg -> Model -> ( Model, List (Effect Msg) )
topBarStep barMsg model =
    let
        ( push, effects ) =
            TopBar.update { board = model.board, sync = model.sync } barMsg model.push
    in
    ( { model | push = push }, List.map (Effect.map TopBarMsg) effects )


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
dragging traffic is left out: a tick, an unchanged snapshot or a dragover (the
browser repeats it all the while a drag sits over the drop area) changes nothing
a report needs to list. A second of a retry wait is left out too. A reply wrapped
with what was read off it is listed as the reply.
-}
reportStep : Model -> Msg -> ReportStep.Step
reportStep model msg =
    case msg of
        Started ->
            ReportStep.Listed "Started"

        SnapshotReadsMsg snapshotMsg ->
            SnapshotReads.reportStep snapshotMsg

        ThreadsMsg threadsMsg ->
            Threads.reportStep model.threads threadsMsg

        RemovingMsg removingMsg ->
            Removing.reportStep removingMsg

        BacklogSectionMsg tabMsg ->
            BacklogSection.reportStep (tabContext model) tabMsg model.backlogSection

        TabOpened _ ->
            ReportStep.Listed "TabOpened"

        TrendsOpened _ ->
            ReportStep.Listed "TrendsOpened"

        LastMessagesMsg lastMessagesMsg ->
            LastMessages.reportStep lastMessagesMsg

        WorkSectionMsg tabMsg ->
            WorkSection.reportStep tabMsg

        WorkSessionPressed _ _ ->
            ReportStep.Listed "WorkSessionPressed"

        FeedSectionMsg tabMsg ->
            FeedSection.reportStep tabMsg

        TrendsSectionMsg trendsMsg ->
            TrendsSection.reportStep trendsMsg model.trendsSection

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

        ModalsMsg panelsMsg ->
            Modals.reportStep panelsMsg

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


step : Msg -> Model -> ( Model, List (Effect Msg) )
step msg model =
    case msg of
        Started ->
            ( model, startEffects model )

        SnapshotReadsMsg snapshotMsg ->
            snapshotReadsStep snapshotMsg model

        BacklogSectionMsg tabMsg ->
            backlogStep tabMsg model

        TabOpened screen ->
            openSection { screen = screen, fromTop = False } model

        TrendsOpened address ->
            openTrends address model

        WorkSessionPressed project session ->
            openWorkAt project session model

        ReporterMsg reporterMsg ->
            reporterStep reporterMsg model

        ReloadPressed ->
            ( model, [ Do Browser.Navigation.reload ] )

        ThreadsMsg threadsMsg ->
            threadsStep threadsMsg model

        PressMsg pressMsg ->
            pressStep pressMsg model

        ChangeReplied id reply ->
            SendingChanges.takeReply id reply model

        StartFormMsg formMsg ->
            let
                ( start, effects ) =
                    StartForm.update { page = model.page } formMsg model.start
            in
            ( { model | start = start }, List.map (Effect.map StartFormMsg) effects )

        RetryTicked ->
            SendingChanges.secondGone model

        RemovingMsg removingMsg ->
            removingStep removingMsg model

        SchedulerPressed on ->
            ( model, [ Made (Change.draft (Change.SwitchScheduler { on = on })) ] )

        WorkSectionMsg tabMsg ->
            workTabStep tabMsg model

        RenameMsg renameMsg ->
            renameStep renameMsg model

        FeedSectionMsg tabMsg ->
            ( model, List.map (Effect.map FeedSectionMsg) (FeedSection.update tabMsg) )

        TrendsSectionMsg trendsMsg ->
            let
                ( trends, effects ) =
                    TrendsSection.update (trendsContext model) trendsMsg model.trendsSection
            in
            ( { model | trendsSection = trends }, List.map (Effect.map TrendsSectionMsg) effects )

        HeldShiftMsg heldShiftMsg ->
            ( { model | heldShift = HeldShift.update heldShiftMsg model.heldShift }, [] )

        LastMessagesMsg lastMessagesMsg ->
            lastMessagesStep lastMessagesMsg model

        KeyListMsg keyListMsg ->
            keyListStep keyListMsg model

        LostThreadMsg lostThreadMsg ->
            lostThreadStep lostThreadMsg model

        EscapePressed ->
            ( PageKeys.closeOnEscape model, [] )

        ModalsMsg panelsMsg ->
            let
                ( modals, effects ) =
                    Modals.update { page = model.page } panelsMsg model.modals
            in
            ( { model | modals = modals }, List.map (Effect.map ModalsMsg) effects )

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


{-| Hands the Backlog section its message.
-}
backlogStep : BacklogSection.Msg -> Model -> ( Model, List (Effect Msg) )
backlogStep tabMsg model =
    let
        ( tab, effects ) =
            BacklogSection.update (tabContext model) tabMsg model.backlogSection
    in
    ( { model | backlogSection = tab }, List.map (Effect.map BacklogSectionMsg) effects )


{-| Hands the reporter its message.
-}
reporterStep : Reporter.Msg -> Model -> ( Model, List (Effect Msg) )
reporterStep reporterMsg model =
    let
        ( reporter, effects ) =
            Reporter.update { page = model.page, savedPage = reportedPage model } reporterMsg model.reporter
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


{-| What the shell asks to be shown, as a message.
-}
screenAskedMsg : { screen : String, project : Maybe String, day : Maybe String } -> Msg
screenAskedMsg asked =
    if asked.screen == "trends" then
        TrendsOpened { project = asked.project, day = asked.day }

    else
        TabOpened asked.screen


{-| Reads what storage answers; anything else is NoOp.
-}
storageMsg : Decode.Value -> Msg
storageMsg =
    Reporter.reportStoredMsg >> Maybe.map ReporterMsg >> Maybe.withDefault NoOp


{-| Stops waiting for a report, says why it is not shown and reads the snapshot
as on a normal start.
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
requestsFor : Model -> Msg -> List Requests.Request
requestsFor model msg =
    List.filterMap
        (\effect ->
            case effect of
                Ask request _ ->
                    Just request

                CheckBoard ->
                    Just (SnapshotReads.nextBoardRequest model)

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
has yet to send, the snapshot and the backlog.
-}
startEffects : Model -> List (Effect Msg)
startEffects model =
    case model.restoring of
        Just id ->
            [ Ask (Requests.reportFetchRequest model.page id) (Page.reportResult id >> ReportLoaded) ]

        Nothing ->
            SendingChanges.toSend model
                ++ (if model.start.form.shown && Start.unlisted model.start.form then
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                    else
                        []
                   )
                ++ [ CheckBoard, Effect.map BacklogSectionMsg (BacklogSection.read model.page) ]
                ++ List.map (Effect.map TrendsSectionMsg) (Tuple.second (TrendsSection.update (trendsContext model) TrendsSection.TrendsTick model.trendsSection))
