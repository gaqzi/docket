module Main exposing (Model, Msg(..), Report, Scroll, asksReplyTime, backlogInterval, beadClicksHeard, boardResponse, cardKeyDecoder, connectionRecordTestFor, connectionRecordTidyAtStart, connectionRecordWriteAtStart, connectionRecordWriteFor, connectionTestedMsg, document, effectsOf, encodeModel, init, keyDecoder, main, messages, modelDecoder, pageEventSeenMsg, pollInterval, pressContext, pushFor, pushReportedMsg, reportDecoder, reportResult, reportStep, requestsFor, restore, shownThreads, storageMsg, ticks, unsentWritesAtStart, unsentWritesFor, update, view)

import Api
import Backlog
import BacklogTab
import BeadTitles
import Board exposing (Board, Card, Session, Status(..))
import Browser
import Browser.Dom as Dom
import Browser.Events
import Browser.Navigation
import CardView
import Change
import Connection
import ConnectionRecord
import Controls
import Dict exposing (Dict)
import DrawnBoard exposing (calledNow, drawnBoard, drawnCard, isLocked, markCards, removalOf, shownOn, workLineId)
import Effect exposing (Effect(..), moveTo)
import FeedTab
import File
import Flags exposing (Flags, startsFromStorage)
import Guide
import HeldShift
import Html exposing (Html, div, text)
import Html.Events
import Html.Lazy
import Http
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Keys
import LastMessages
import LostThread
import Marks
import Outbox
import Panels
import Piece
import Ports
import Press
import Priorities
import Process
import Push
import Refusals
import Removing
import Rename
import Repeats
import ReportStep
import Reporter
import RichView
import Saved exposing (andMap)
import SavedQueue
import Scroll exposing (Motion(..))
import Set exposing (Set)
import ShownThreads exposing (Entry(..), answerOf, cardAfter, groupKeyOf, hasStack, placeOf, shownCard, shownLanes, shownSources, stacks, startHere)
import Slots exposing (inSlots, orEmptyNodes)
import StackView
import Start
import StartForm
import Sync
import SyncLine
import Task
import Threads
import Time
import Title
import WorkTab
import WorkTree


type alias Model =
    { page : String
    , screen : String
    , board : Board
    , backlogTab : BacklogTab.State
    , threads : Threads.State
    , workTab : WorkTab.State
    , renameBox : Rename.State -- the open rename box
    , boardTag : Maybe String
    , boardRestored : Bool
    , boardArrived : Bool -- a whole board has been read, even an empty log's at seq 0
    , pressed : Press.State
    , history : List String -- the names of the last steps, newest first
    , restoring : Maybe String
    , notice : Maybe String
    , reporter : Reporter.State
    , panels : Panels.State
    , beadTitles : BeadTitles.State
    , openMessages : LastMessages.State -- a session and the part of its open message
    , keyList : Bool
    , sync : Sync.Queue
    , marks : Dict String Marks.Mark
    , priorities : Priorities.Queue
    , connection : Connection.State
    , push : Maybe Push.Found -- Nothing until the shell reports web push
    , pageBuild : String
    , pageCommit : String -- of the docket that served this page, sent with its reports
    , newerPage : Bool -- the latest reply that named the page served named another than pageBuild
    , touch : Bool -- this page's device is a phone, not saved
    , heldShift : HeldShift.State
    , start : StartForm.State
    , removing : Removing.State -- the open question about removing a session
    , lost : LostThread.State

    -- Nothing on a page that restores a report or shows the style guide.
    , connectionRecord : Maybe ConnectionRecord.Record
    }


type alias Scroll =
    { x : Float
    , y : Float
    }


type alias Report =
    { messages : List String
    , scroll : Scroll
    , model : Maybe Model
    }


type Msg
    = Started
    | BoardLoaded (Maybe String) (Result Http.Error Board)
    | BoardChanged (Maybe String) Board
    | BoardUnchanged
    | ThreadsMsg Threads.Msg
    | RemovingMsg Removing.Msg
    | Tick
    | BacklogTabMsg BacklogTab.Msg
    | TabOpened String
    | ClockRead Int
    | ReplyTimed Time.Posix
    | LastMessagesMsg LastMessages.Msg
    | WorkTabMsg WorkTab.Msg
    | WorkSessionPressed String String
    | FeedTabMsg FeedTab.Msg
    | RenameMsg Rename.Msg
    | ChangeReplied String Change.Reply
    | RetryTicked
    | ReporterMsg Reporter.Msg
    | HeldShiftMsg HeldShift.Msg
    | ReportLoaded (Result String Report)
    | PanelsMsg Panels.Msg
    | BeadTitlesMsg BeadTitles.Msg
    | KeyListToggled
    | KeyListClosed
    | EscapePressed
    | LostThreadMsg LostThread.Msg
    | PressMsg Press.Msg
    | NotifyPressed
    | SchedulerPressed Bool
    | PushFound (Maybe Push.Found)
    | PushTurnedOn Push.Subscription
    | PushTurnedOff Push.Subscription
    | PageServed String Msg
    | ReloadPressed
    | VisibilityChanged Browser.Events.Visibility
    | StartFormMsg StartForm.Msg
    | CheckTimed { sent : Time.Posix, ended : Time.Posix } Msg
    | ConnectionTested Int ConnectionRecord.Finding
    | PageEventSeen { event : ConnectionRecord.Event, at : Time.Posix }
    | NoOp


main : Program Flags Model Msg
main =
    Browser.document
        { init = init
        , update = update
        , view = document
        , subscriptions = subscriptions
        }


{-| The board poll's interval in milliseconds. At most 1.5 s, so a new ask shows within 3 seconds (story 11).
-}
pollInterval : Float
pollInterval =
    1500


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
            , Browser.Events.onVisibilityChange VisibilityChanged
            , Browser.Events.onKeyDown (keyDecoder model)
            , Browser.Events.onKeyDown (cardKeyDecoder model)
            , Ports.reportStored storageMsg
            , Ports.pushReported pushReportedMsg
            , Ports.screenAsked TabOpened
            , Ports.connectionTested connectionTestedMsg
            , Ports.pageEventSeen pageEventSeenMsg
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
    [ ( pollInterval, Tick ), ( backlogInterval, BacklogTabMsg BacklogTab.BacklogTick ) ]


{-| What a press is given of the page.
-}
pressContext : Model -> Press.Context
pressContext model =
    { board = model.board
    , sync = model.sync
    , marks = model.marks
    , layout = model.threads.layout
    , focused = model.threads.focused
    , typing = model.threads.typing
    , typed = model.threads.typed
    , unsettled = Sync.unsettled model.sync
    }


{-| Hands the press its message.
-}
pressStep : Press.Msg -> Model -> ( Model, List (Effect Msg) )
pressStep pressMsg model =
    let
        ( pressed, effects ) =
            Press.update (pressContext model) pressMsg model.pressed
    in
    ( { model | pressed = pressed }, List.map (Effect.map PressMsg) effects )


{-| Opens the reporter on the key left of 1 (code Backquote, whatever the
layout) or on a typed ~, and toggles the key list on ?, outside a field and, for
?, not on a held key; Escape asks to close what is open, except while an answer
field has the cursor and no report box is open, when the card's Escape only
leaves the field. An event without a code still decodes by its key. The dialog
of a lost thread takes every key.
-}
keyDecoder : Model -> Decoder Msg
keyDecoder model =
    case model.lost of
        Just lost ->
            Decode.map LostThreadMsg (LostThread.lostThreadKeyDecoder lost)

        Nothing ->
            unlostKeyDecoder model


unlostKeyDecoder : Model -> Decoder Msg
unlostKeyDecoder model =
    if model.screen == "backlog" && model.backlogTab.choosing /= Nothing then
        -- Outside a field and the start form, the open choices take every key.
        Decode.maybe (StartForm.outsideStartForm |> Decode.andThen (\() -> Keys.outsideFields))
            |> Decode.andThen
                (\outside ->
                    if outside == Nothing then
                        pageKeyDecoder model

                    else
                        Decode.fail "the open choices take this key"
                )

    else
        pageKeyDecoder model


pageKeyDecoder : Model -> Decoder Msg
pageKeyDecoder model =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (Keys.lookup Keys.Page) of
                    Just Keys.OpenReport ->
                        Keys.outsideFields |> Decode.map (\() -> ReporterMsg Reporter.ReportOpened)

                    Just Keys.ToggleKeyList ->
                        Keys.keyedOnce |> Decode.map (\() -> KeyListToggled)

                    Just Keys.Close ->
                        if model.threads.typing /= Nothing && model.reporter.reporter == Nothing then
                            Decode.fail "the card's Escape leaves the field"

                        else
                            Decode.succeed EscapePressed

                    _ ->
                        Decode.fail "not a page key"
            )


{-| The decoder for the keys of what has the focus: a card's on the threads, a
bead's on the backlog. It skips keys typed in fields and keys with Ctrl, Alt or
Meta held, and keys on the focused start form. The dialog of a lost thread
leaves it none.
-}
cardKeyDecoder : Model -> Decoder Msg
cardKeyDecoder model =
    StartForm.outsideStartForm
        |> Decode.andThen
            (\() ->
                case ( model.lost, model.screen ) of
                    ( Just _, _ ) ->
                        Decode.fail "the dialog takes this key"

                    ( Nothing, "board" ) ->
                        Decode.map ThreadsMsg (shownCardKeyDecoder (threadsContext model) model.threads)

                    ( Nothing, "backlog" ) ->
                        Decode.map BacklogTabMsg
                            (case model.backlogTab.choosing of
                                Just bead ->
                                    BacklogTab.choiceKeyDecoder bead

                                Nothing ->
                                    BacklogTab.beadKeyDecoder model.priorities model.backlogTab
                            )

                    _ ->
                        Decode.fail "this screen shows no card or bead"
            )


shownCardKeyDecoder : Threads.Context -> Threads.State -> Decoder Threads.Msg
shownCardKeyDecoder context state =
    Keys.event
        |> Decode.andThen
            (\named ->
                case named |> Maybe.andThen (\key -> firstOf [ Keys.lookup Keys.Card key, Keys.lookup Keys.Page key ]) of
                    Just action ->
                        actionKeyed (Threads.shown context state ()) action

                    Nothing ->
                        Decode.fail "not a card key"
            )


firstOf : List (Maybe a) -> Maybe a
firstOf options =
    List.filterMap identity options |> List.head


{-| The decoder of a key's action; fails for the actions that keyDecoder takes.
-}
actionKeyed : Threads.Shown pressed -> Keys.Action -> Decoder Threads.Msg
actionKeyed threads action =
    case action of
        Keys.NextCard ->
            cardMove threads 1

        Keys.PreviousCard ->
            cardMove threads -1

        Keys.NextStack ->
            stackMove threads 1

        Keys.PreviousStack ->
            stackMove threads -1

        Keys.Park ->
            parkKeyed threads

        Keys.GoBack ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.UndoKeyed)

        Keys.TypeAnswer ->
            typeKeyed threads

        Keys.Send ->
            sendKeyed threads

        Keys.Leave ->
            typingLeft threads

        Keys.Details ->
            detailsKeyed threads

        Keys.OptionDetails index ->
            optionDetailsKeyed threads index

        Keys.PickOption index ->
            optionKeyed threads index

        Keys.OpenReport ->
            Decode.fail "keyDecoder takes this key"

        Keys.ToggleKeyList ->
            Decode.fail "keyDecoder takes this key"

        Keys.Close ->
            Decode.fail "keyDecoder takes this key"

        Keys.Use ->
            Decode.fail "the answer field takes this key"

        Keys.NextBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.PreviousBead ->
            Decode.fail "beadKeyDecoder takes this key"

        Keys.Priority ->
            Decode.fail "beadKeyDecoder takes this key"


{-| Starts typing in the focused card's field; fails when nothing is focused.
-}
typeKeyed : Threads.Shown pressed -> Decoder Threads.Msg
typeKeyed threads =
    case threads.focused of
        Just focused ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.TypeKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Leaves the field being typed in, unless Ctrl, Alt or Meta is held; fails
when no field is being typed in.
-}
typingLeft : Threads.Shown pressed -> Decoder Threads.Msg
typingLeft threads =
    case threads.typing of
        Just card ->
            Keys.noModifiers |> Decode.map (\() -> Threads.TypingLeft card)

        Nothing ->
            Decode.fail "no field is being typed in"


{-| Puts the focused card off; fails when nothing is focused.
-}
parkKeyed : Threads.Shown pressed -> Decoder Threads.Msg
parkKeyed threads =
    case threads.focused of
        Just focused ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.ParkKeyed focused)

        Nothing ->
            Decode.fail "no card is focused"


{-| Sends the focused card's session; fails when no shown card is focused or
its session has nothing to send.
-}
sendKeyed : Threads.Shown pressed -> Decoder Threads.Msg
sendKeyed threads =
    case threads.focused |> Maybe.andThen (Threads.sendableSessionOf threads) of
        Just session ->
            Keys.keyedOnce |> Decode.map (\() -> Threads.SendKeyed session)

        Nothing ->
            Decode.fail "no focused card has an answered card in its stack to send"


{-| Opens or closes the focused card's details; fails when nothing is focused
or the card has no details.
-}
detailsKeyed : Threads.Shown pressed -> Decoder Threads.Msg
detailsKeyed threads =
    case threads.focused |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard threads id)) of
        Just ( focused, card ) ->
            if List.isEmpty card.details then
                Decode.fail "the card has no details"

            else
                Keys.keyedOnce |> Decode.map (\() -> Threads.DetailsKeyed focused)

        Nothing ->
            Decode.fail "no card with details is focused"


{-| Shows the details of the focused card's option at the index; fails when the
card is not shown, has no such option or no detail names it.
-}
optionDetailsKeyed : Threads.Shown pressed -> Int -> Decoder Threads.Msg
optionDetailsKeyed threads index =
    case threads.focused |> Maybe.andThen (\id -> Maybe.map (Tuple.pair id) (shownCard threads id)) of
        Just ( focused, card ) ->
            case List.head (List.drop index card.options) of
                Just option ->
                    if List.any (\d -> d.option == Just option) card.details then
                        Keys.keyedOnce |> Decode.map (\() -> Threads.OptionDetailsKeyed focused option)

                    else
                        Decode.fail "no detail is for that option"

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| Picks the focused card's option at the index.
-}
optionKeyed : Threads.Shown pressed -> Int -> Decoder Threads.Msg
optionKeyed threads index =
    case threads.focused of
        Just focused ->
            case List.head (List.drop index (optionsOf threads focused)) of
                Just option ->
                    Keys.keyedOnce |> Decode.map (\() -> Threads.OptionKeyed focused option)

                Nothing ->
                    Decode.fail "no such option"

        Nothing ->
            Decode.fail "no card is focused"


{-| The options of a shown card; none when the card is not shown.
-}
optionsOf : Threads.Shown pressed -> String -> List String
optionsOf threads id =
    shownCard threads id
        |> Maybe.map .options
        |> Maybe.withDefault []


cardMove : Threads.Shown pressed -> Int -> Decoder Threads.Msg
cardMove threads offset =
    Keys.keyedOutsideFields
        |> Decode.andThen
            (\() ->
                case cardAfter threads offset of
                    Just card ->
                        Decode.succeed (Threads.CardMoved card)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


{-| The first card of the stack `offset` places from the focused card's stack;
the focused card itself when that is past the first or last stack; the Start
here card when nothing shown is focused.
-}
stackMove : Threads.Shown pressed -> Int -> Decoder Threads.Msg
stackMove threads offset =
    Keys.keyedOutsideFields
        |> Decode.andThen
            (\() ->
                let
                    all : List (List String)
                    all =
                        stacks threads

                    target : Maybe String
                    target =
                        threads.focused
                            |> Maybe.andThen
                                (\focused ->
                                    all
                                        |> List.indexedMap Tuple.pair
                                        |> List.filter (Tuple.second >> List.member focused)
                                        |> List.head
                                        |> Maybe.map Tuple.first
                                )
                            |> Maybe.andThen
                                (\i ->
                                    if i + offset < 0 || i + offset >= List.length all then
                                        threads.focused

                                    else
                                        List.drop (i + offset) all |> List.head |> Maybe.andThen List.head
                                )
                            |> orElse (startHere threads)
                in
                case target of
                    Just card ->
                        Decode.succeed (Threads.CardMoved card)

                    Nothing ->
                        Decode.fail "no card to move to"
            )


orElse : Maybe a -> Maybe a -> Maybe a
orElse fallback first =
    case first of
        Just _ ->
            first

        Nothing ->
            fallback


init : Flags -> ( Model, Cmd Msg )
init flags =
    let
        model : Model
        model =
            { page = flags.page
            , screen = flags.view
            , board = { seq = 0, home = "", prefixes = [], sessions = [], units = [], running = [], undo = Nothing, notifications = Nothing, schedulerOn = False, schedulerRuns = [], feed = [], reports = [] }
            , backlogTab = BacklogTab.initial
            , threads = Threads.initial
            , workTab = WorkTab.initial
            , renameBox = Rename.initial
            , boardTag = Nothing
            , boardRestored = False
            , boardArrived = False
            , pressed = Press.initial
            , history = []
            , restoring = flags.report
            , notice = Nothing
            , reporter = Reporter.initial
            , panels = Panels.initial
            , beadTitles = BeadTitles.initial
            , openMessages = LastMessages.initial
            , keyList = False
            , sync = SavedQueue.fromStorage (storedAtStart flags)
            , marks = Dict.empty
            , priorities = initialPriorities flags
            , connection = Connection.initial
            , push = Nothing
            , pageBuild = flags.pageBuild
            , pageCommit = flags.pageCommit
            , newerPage = False
            , touch = flags.touch
            , heldShift = HeldShift.initial
            , start = StartForm.init (storedAtStart flags)
            , removing = Removing.initial
            , lost = LostThread.initial
            , connectionRecord = connectionRecordAtStart flags
            }
    in
    if model.screen == "style-guide" then
        ( model, Cmd.none )

    else
        -- A message kept in storage has its line before the first board.
        ( settleWorkTab model
        , storingFirst (unsentWritesAtStart flags)
            (Cmd.batch
                [ storeReports (Reporter.reportStoreAtStart flags)
                , commandsOf model (startEffects model)
                , readClock
                , connectionRecordWriteAtStart flags |> Maybe.map (storingConnection (connectionRecordTidyAtStart flags)) |> Maybe.withDefault Cmd.none
                ]
            )
        )


{-| The record of this load; a page that does not take up storage keeps none.
-}
connectionRecordAtStart : Flags -> Maybe ConnectionRecord.Record
connectionRecordAtStart flags =
    if startsFromStorage flags then
        Just (ConnectionRecord.init flags.page flags.connection)

    else
        Nothing


{-| This load as the page writes it to storage when it starts.
-}
connectionRecordWriteAtStart : Flags -> Maybe Encode.Value
connectionRecordWriteAtStart =
    connectionRecordAtStart >> Maybe.map ConnectionRecord.load


{-| The kept text the page was given as it started, and the loads of that text
with this one, which leaves out those that cannot be read.
-}
connectionRecordTidyAtStart : Flags -> Maybe { was : Maybe String, tidied : String }
connectionRecordTidyAtStart flags =
    connectionRecordAtStart flags
        |> Maybe.map (\record -> { was = flags.connection.kept, tidied = Encode.encode 0 (ConnectionRecord.report record) })


{-| Has the shell write this load. tidy is given with the write at the start.
-}
storingConnection : Maybe { was : Maybe String, tidied : String } -> Encode.Value -> Cmd msg
storingConnection tidy load =
    let
        start : { was : Maybe String, tidied : String } -> Encode.Value
        start { was, tidied } =
            Encode.object
                [ ( "was", was |> Maybe.map Encode.string |> Maybe.withDefault Encode.null )
                , ( "tidied", Encode.string tidied )
                ]
    in
    Ports.storeConnection
        (Encode.object
            [ ( "load", load )
            , ( "start", tidy |> Maybe.map start |> Maybe.withDefault Encode.null )
            ]
        )


{-| This load to write, when the message changes it.
-}
connectionRecordWriteFor : Model -> Msg -> Maybe Encode.Value
connectionRecordWriteFor model msg =
    changedLoad model.connectionRecord (Tuple.first (update msg model)).connectionRecord


changedLoad : Maybe ConnectionRecord.Record -> Maybe ConnectionRecord.Record -> Maybe Encode.Value
changedLoad before after =
    if before == after then
        Nothing

    else
        Maybe.map ConnectionRecord.load after


{-| The run of failed checks to test, when the message makes a test due.
-}
connectionRecordTestFor : Model -> Msg -> Maybe Int
connectionRecordTestFor model msg =
    Tuple.second (connectionRecordAfter msg model.connectionRecord)


{-| The record after the message, and the run a test is then due for.
-}
connectionRecordAfter : Msg -> Maybe ConnectionRecord.Record -> ( Maybe ConnectionRecord.Record, Maybe Int )
connectionRecordAfter msg held =
    case held of
        Just record ->
            Tuple.mapFirst Just (addToConnectionRecord msg record)

        Nothing ->
            ( Nothing, Nothing )


addToConnectionRecord : Msg -> ConnectionRecord.Record -> ( ConnectionRecord.Record, Maybe Int )
addToConnectionRecord msg record =
    case msg of
        CheckTimed times reply ->
            case failedCheck reply of
                Just outcome ->
                    ConnectionRecord.failed outcome times record

                Nothing ->
                    ( ConnectionRecord.answered times.ended record, Nothing )

        PageEventSeen seen ->
            ( ConnectionRecord.happened seen.event seen.at record, Nothing )

        ConnectionTested run finding ->
            ( ConnectionRecord.tested run finding record, Nothing )

        _ ->
            ( record, Nothing )


{-| How a check's reply failed; Nothing for an answer.
-}
failedCheck : Msg -> Maybe ConnectionRecord.Outcome
failedCheck reply =
    case reply of
        PageServed _ served ->
            failedCheck served

        BoardLoaded _ (Err error) ->
            Connection.outcome error

        _ ->
            Nothing


{-| Asks for the page's zone, which the time of the last reply is shown in.
-}
readClock : Cmd Msg
readClock =
    Task.map2 (\zone time -> ClockRead (Connection.zoneOffset zone time)) Time.here Time.now
        |> Task.perform identity


{-| What the page takes from storage, on every tab's page; restoring a report
triggers nothing, so it leaves storage alone.
-}
storedAtStart : Flags -> String
storedAtStart flags =
    if startsFromStorage flags then
        Maybe.withDefault "" flags.unsent

    else
        ""


{-| The writes to the storage of what is not yet sent that loading the page
causes.
-}
unsentWritesAtStart : Flags -> List Encode.Value
unsentWritesAtStart flags =
    Start.loadWrites (storedAtStart flags)


{-| The stored priority changes, kept and left alone as storedAtStart's are.
-}
initialPriorities : Flags -> Priorities.Queue
initialPriorities flags =
    if startsFromStorage flags then
        Priorities.fromStorage (Maybe.withDefault "" flags.unsent)

    else
        Priorities.empty


{-| The names of the steps the history keeps, oldest first.
-}
messages : Model -> List String
messages model =
    List.reverse model.history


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

        ( record, testDue ) =
            connectionRecordAfter msg next.connectionRecord
    in
    ( { next | connectionRecord = record }
    , besideConnectionRecordCommands
        (List.filterMap identity
            [ Maybe.map (storingConnection Nothing) (changedLoad model.connectionRecord record)
            , Maybe.map Ports.testConnection testDue
            ]
        )
        (storingFirst writes cmd)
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


{-| What the message does to the page, the record apart: the page after it, the
writes to the storage of what is not yet sent and the command to run after them.
A message that is only the record's leaves the page as it is.
-}
updatePage : Msg -> Model -> ( Model, List Encode.Value, Cmd Msg )
updatePage msg model =
    let
        writing : (Model -> Model -> List Encode.Value) -> ( Model, Cmd Msg ) -> ( Model, List Encode.Value, Cmd Msg )
        writing writes ( next, cmd ) =
            ( next, writes model next, cmd )
    in
    case msg of
        CheckTimed _ reply ->
            updatePage reply model

        ConnectionTested _ _ ->
            ( model, [], Cmd.none )

        PageEventSeen _ ->
            ( model, [], Cmd.none )

        PageServed id reply ->
            updatePage reply { model | newerPage = id /= model.pageBuild }

        -- The report's start state replaces the page's, which says nothing
        -- about what this browser has yet to send.
        ReportLoaded _ ->
            writing queueWrites (updateUnwrapped msg model)

        _ ->
            writing unsentWrites (updateUnwrapped msg model)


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
    if List.any isOwners asIs.effects && Sync.discardRestored model.sync /= model.sync then
        from (markCards { model | sync = Sync.discardRestored model.sync })

    else
        asIs


{-| Whether the effect says that the owner acted on what the queue of changes
holds, be it with nothing to send.
-}
isOwners : Effect msg -> Bool
isOwners effect =
    case effect of
        Made _ ->
            True

        Acted ->
            True

        TakeBack ->
            True

        _ ->
            False


{-| `update` for a message that comes in no other.
-}
updateUnwrapped : Msg -> Model -> ( Model, Cmd Msg )
updateUnwrapped msg model =
    let
        { acted, changed, effects } =
            handled msg model

        ( carried, left ) =
            carryOut changed effects

        stepped : Cmd Msg
        stepped =
            commandsOf acted left

        next : Model
        next =
            followTicks carried

        unmarked : Model
        unmarked =
            { next | heldShift = HeldShift.unmarkChangedBoxes (boxText acted) (boxText next) acted.heldShift next.heldShift }

        marked : Model
        marked =
            foldGoneFirstPrompts (dropGoneQuestion (settleWorkTab (closeRenameBoxIfGone (settleThreads model (markCards unmarked)))))

        timed : Cmd Msg
        timed =
            if asksReplyTime msg then
                Cmd.batch [ stepped, Task.perform ReplyTimed Time.now ]

            else
                stepped
    in
    ( { marked | history = ReportStep.historyWith (reportStep model msg) marked.history }
    , FeedTab.holdingFeed ( model.board, model.sync ) ( marked.board, marked.sync ) timed
    )


{-| What the threads are given of the page.
-}
threadsContext : Model -> Threads.Context
threadsContext model =
    { page = model.page
    , screen = model.screen
    , board = model.board
    , sync = model.sync
    , marks = model.marks
    , renamingStack = Maybe.map .project model.renameBox == Just ""
    }


{-| The threads as the page shows them, with the press under way.
-}
shownThreads : Model -> Threads.Shown Press.State
shownThreads model =
    Threads.shown (threadsContext model) model.threads model.pressed


{-| Hands the threads their message.
-}
threadsStep : Threads.Msg -> Model -> ( Model, List (Effect Msg) )
threadsStep threadsMsg model =
    let
        ( threads, effects ) =
            Threads.update (threadsContext model) threadsMsg model.threads
    in
    ( { model | threads = threads }, List.map (Effect.map ThreadsMsg) effects )


{-| The page with this done to its threads.
-}
withThreads : (Threads.Context -> Threads.State -> Threads.State) -> Model -> Model
withThreads change model =
    { model | threads = change (threadsContext model) model.threads }


{-| Brings the threads up to what the page now shows, given the page before the
message.
-}
settleThreads : Model -> Model -> Model
settleThreads before =
    withThreads (Threads.settle ( threadsContext before, before.threads ))


{-| Takes the owner's attention off a card that goes, and opens the dialog of a
lost thread when it was typed in.
-}
dropFocus : (Threads.State -> ( Threads.State, Maybe { sent : Bool } )) -> Model -> Model
dropFocus drop model =
    case drop model.threads of
        ( threads, Just { sent } ) ->
            { model
                | threads = threads
                , lost = LostThread.whenGone sent { board = model.board, typing = model.threads.typing, typed = model.threads.typed, lost = model.lost }
            }

        ( threads, Nothing ) ->
            { model | threads = threads }


{-| What the Work tab is given of the page.
-}
workContext : Model -> WorkTab.Context
workContext model =
    { board = model.board, drawn = drawnBoard model, sync = model.sync, renaming = Maybe.map .project model.renameBox }


{-| Hands the Work tab its message.
-}
workTabStep : WorkTab.Msg -> Model -> ( Model, List (Effect Msg) )
workTabStep tabMsg model =
    let
        ( workTab, effects ) =
            WorkTab.update (workContext model) tabMsg model.workTab
    in
    ( { model | workTab = workTab }, List.map (Effect.map WorkTabMsg) effects )


{-| Brings the Work tab's boxes and slots up to what the page now shows.
-}
settleWorkTab : Model -> Model
settleWorkTab model =
    { model | workTab = WorkTab.settleWork (workContext model) model.workTab }


{-| What the session's Work line calls it, the session being a parameter here so
that the context, which draws the board, is built only when a name is asked for.
-}
workLineName : Model -> String -> Maybe String
workLineName model session =
    WorkTab.workLabel (workContext model) model.workTab session


{-| What renaming is given of the page.
-}
renameContext : Model -> Rename.Context
renameContext model =
    { board = model.board, sync = model.sync, workLabel = workLineName model }


{-| What the session's stack, or with a project its Work line there, shows of
its name, with what this page gives renaming.
-}
namingOn : Model -> { session : String, project : String } -> String -> Rename.Naming Msg
namingOn model =
    Rename.namingOf RenameMsg (renameContext model) (HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift Rename.renameBoxKey) model.renameBox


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


{-| What removing is given of the page.
-}
removingContext : Model -> Removing.Context
removingContext model =
    { board = model.board, sync = model.sync, marks = model.marks, screen = model.screen, workLabel = workLineName model }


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


{-| The model with the saved question, read against its drawn board.
-}
withQuestion : Maybe (Board -> Removing.Removing) -> Model -> Model
withQuestion saved model =
    { model | removing = Removing.withSavedQuestion saved (removingContext model) }


{-| Hands the folded messages their message.
-}
lastMessagesStep : LastMessages.Msg -> Model -> ( Model, List (Effect Msg) )
lastMessagesStep lastMessagesMsg model =
    let
        ( openMessages, effects ) =
            LastMessages.update lastMessagesMsg model.openMessages
    in
    ( { model | openMessages = openMessages }, List.map (Effect.map LastMessagesMsg) effects )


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


{-| Folds the first prompt of a session the page draws no stack for.
-}
foldGoneFirstPrompts : Model -> Model
foldGoneFirstPrompts model =
    { model | openMessages = LastMessages.forgetFirstPrompts (hasStack (shownThreads model)) model.openMessages }


{-| The writes that take storage from one model's two queues of changes to the
other's.
-}
queueWrites : Model -> Model -> List Encode.Value
queueWrites before after =
    SavedQueue.writes before.sync after.sync ++ Priorities.writes before.priorities after.priorities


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


{-| What a card's scroll gave back, as a message: a glide's measured offset.
-}
glideMeasured : Maybe { card : String, offset : Maybe Float } -> Msg
glideMeasured glide =
    case glide of
        Just { card, offset } ->
            ThreadsMsg (Threads.GlideMeasured card offset)

        Nothing ->
            NoOp


{-| The writes to the storage of what is not yet sent that the message causes.
-}
unsentWritesFor : Model -> Msg -> List Encode.Value
unsentWritesFor model msg =
    let
        ( _, writes, _ ) =
            updatePage msg model
    in
    writes


unsentWrites : Model -> Model -> List Encode.Value
unsentWrites before after =
    queueWrites before after ++ Start.writes before.start.form after.start.form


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

        BoardLoaded _ _ ->
            ReportStep.Listed "BoardLoaded"

        BoardChanged _ _ ->
            ReportStep.Listed "BoardChanged"

        BoardUnchanged ->
            ReportStep.Unlisted "BoardUnchanged"

        ThreadsMsg threadsMsg ->
            Threads.reportStep threadsMsg

        RemovingMsg removingMsg ->
            Removing.reportStep removingMsg

        Tick ->
            ReportStep.Unlisted "Tick"

        BacklogTabMsg tabMsg ->
            BacklogTab.reportStep (tabContext model) tabMsg model.backlogTab

        TabOpened _ ->
            ReportStep.Listed "TabOpened"

        ClockRead _ ->
            ReportStep.Listed "ClockRead"

        ReplyTimed _ ->
            ReportStep.Unlisted "ReplyTimed"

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

        KeyListToggled ->
            ReportStep.Listed "KeyListToggled"

        KeyListClosed ->
            ReportStep.Listed "KeyListClosed"

        EscapePressed ->
            ReportStep.Listed "EscapePressed"

        LostThreadMsg lostThreadMsg ->
            LostThread.reportStep lostThreadMsg

        PressMsg pressMsg ->
            Press.reportStep pressMsg

        NotifyPressed ->
            ReportStep.Listed "NotifyPressed"

        SchedulerPressed _ ->
            ReportStep.Listed "SchedulerPressed"

        PushFound _ ->
            ReportStep.Listed "PushFound"

        PushTurnedOn _ ->
            ReportStep.Listed "PushTurnedOn"

        PushTurnedOff _ ->
            ReportStep.Listed "PushTurnedOff"

        PageServed _ reply ->
            reportStep model reply

        ReloadPressed ->
            ReportStep.Unlisted "ReloadPressed"

        VisibilityChanged _ ->
            ReportStep.Unlisted "VisibilityChanged"

        StartFormMsg formMsg ->
            StartForm.reportStep formMsg

        CheckTimed _ reply ->
            reportStep model reply

        ConnectionTested _ _ ->
            ReportStep.Unlisted "ConnectionTested"

        PageEventSeen _ ->
            ReportStep.Unlisted "PageEventSeen"

        NoOp ->
            ReportStep.Listed "NoOp"


{-| Whether a message is a successful poll's, whose reply's arrival time is then
read; update reads the time for exactly these.
-}
asksReplyTime : Msg -> Bool
asksReplyTime msg =
    case msg of
        BoardLoaded _ (Ok _) ->
            True

        BoardChanged _ _ ->
            True

        BoardUnchanged ->
            True

        _ ->
            False


{-| The command with the writes to storage ahead of it; with none, the command
itself.
-}
storingFirst : List Encode.Value -> Cmd Msg -> Cmd Msg
storingFirst writes cmd =
    if List.isEmpty writes then
        cmd

    else
        Cmd.batch (List.map Ports.storeUnsent writes ++ [ cmd ])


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


{-| Puts the board on the page, which ends the wait of a scroll pending on it,
unless the scroll waits for a send whose cards are still on the page. The marks
are brought up to the board before it is laid out, so that a card they no longer
hide takes its place in the same pass as the board's new cards, not after them.
-}
showBoard : Maybe String -> Board -> Model -> ( Model, List (Effect Msg) )
showBoard tag board model =
    let
        sync : Sync.Queue
        sync =
            Sync.follow board.running (Sync.boardShown board model.sync)

        followed : Model
        followed =
            { model | workTab = WorkTab.followBoard board model.workTab, threads = Threads.stillWaiting board model.threads }

        shown : Model
        shown =
            dropFocus (Threads.dropGoneFocus board) (withThreads Threads.layoutDrawn (markCards (noteHeldRefusals { followed | sync = sync, board = board, boardTag = tag, openMessages = LastMessages.stillIdle board model.openMessages, removing = Removing.stillHeld model.board board model.removing })))

        ( threads, scrolls ) =
            Threads.endScrollWait (threadsContext shown) shown.threads
    in
    ( { shown | threads = threads }, scrolls )


{-| Places held refusals on the page's board; notes why the rest did not apply.
-}
noteHeldRefusals : Model -> Model
noteHeldRefusals model =
    let
        ( queue, gone ) =
            Sync.placeRefusals model.board model.sync

        add : String -> Maybe String -> Maybe String
        add why notice =
            Just (Maybe.withDefault "" (Maybe.map (\said -> said ++ " · ") notice) ++ "Not applied: " ++ why)
    in
    { model | sync = queue, notice = List.foldl add model.notice gone }


{-| Both replies carried a tag, and the tags are not the same.
-}
tagsDiffer : Maybe String -> Maybe String -> Bool
tagsDiffer held new =
    Maybe.map2 (/=) held new == Just True


step : Msg -> Model -> ( Model, List (Effect Msg) )
step msg model =
    case msg of
        Started ->
            ( model, startEffects model )

        Tick ->
            ( model, boardCheck model )

        VisibilityChanged Browser.Events.Visible ->
            ( model, boardCheck model )

        BoardLoaded _ (Ok _) ->
            takeBoardAndAsk msg model

        BoardLoaded _ (Err _) ->
            takeReplyAndAsk msg model

        BoardChanged _ _ ->
            takeBoardAndAsk msg model

        BoardUnchanged ->
            ( { model | connection = Connection.success model.connection }, [] )

        ReplyTimed time ->
            ( { model | connection = Connection.replyTimed time model.connection }, [] )

        BacklogTabMsg tabMsg ->
            backlogStep tabMsg model

        TabOpened screen ->
            openTab { screen = screen, fromTop = False } model

        WorkSessionPressed project session ->
            -- From the top: a line that has gone by the time of the press then
            -- leaves Work at its top, not where it was left.
            openTab { screen = "work", fromTop = True } { model | workTab = WorkTab.unfold project model.workTab }
                |> Tuple.mapSecond (\effects -> effects ++ moveTo (Scroll.Element (workLineId project session)) Jump)

        ClockRead offset ->
            ( { model | connection = Connection.clockRead offset model.connection }, [] )

        ReporterMsg reporterMsg ->
            reporterStep reporterMsg model

        -- update unwraps it before it gets here.
        PageServed _ reply ->
            step reply model

        ReloadPressed ->
            ( model, [ Do Browser.Navigation.reload ] )

        ThreadsMsg threadsMsg ->
            threadsStep threadsMsg model

        PressMsg pressMsg ->
            pressStep pressMsg model

        ChangeReplied id reply ->
            case Start.reply id reply model.start.form of
                Just form ->
                    ( { model
                        | start = withForm form model.start
                        , backlogTab = BacklogTab.untickStarted (Start.confirmed id reply model.start.form) model.backlogTab
                      }
                    , asksFor SendStart (Start.toSend form)
                        ++ (if StartForm.needsProjects reply form then
                                [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                            else
                                []
                           )
                    )

                Nothing ->
                    takeChangeReply id reply model

        StartFormMsg formMsg ->
            let
                ( start, effects ) =
                    StartForm.update { page = model.page } formMsg model.start
            in
            ( { model | start = start }, List.map (Effect.map StartFormMsg) effects )

        RetryTicked ->
            let
                ( reporter, reportEffects ) =
                    Reporter.secondGone model.reporter

                ( sync, change ) =
                    Sync.tick model.sync

                ( priorities, priority ) =
                    Priorities.tick model.priorities

                ( form, pending ) =
                    Start.tick model.start.form
            in
            ( { model | reporter = reporter, sync = sync, priorities = priorities, start = withForm form model.start }
            , asksFor (changeAsk model.page) change
                ++ asksFor (priorityAsk model.page) priority
                ++ asksFor SendStart pending
                ++ List.map (Effect.map ReporterMsg) reportEffects
            )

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

        KeyListToggled ->
            ( { model | keyList = not model.keyList }, [] )

        KeyListClosed ->
            ( { model | keyList = False }, [] )

        LostThreadMsg lostThreadMsg ->
            lostThreadStep lostThreadMsg model

        EscapePressed ->
            if model.backlogTab.choosing /= Nothing then
                ( { model | backlogTab = BacklogTab.closeChoices model.backlogTab }, [] )

            else if model.keyList then
                ( { model | keyList = False }, [] )

            else if model.panels.bead /= Nothing then
                ( { model | panels = Panels.closeBead model.panels }, [] )

            else if model.start.form.shown then
                ( { model | start = withForm (Start.close model.start.form) model.start }, [] )

            else if model.reporter.reporter /= Nothing then
                ( { model | reporter = Reporter.closeReporter model.reporter }, [] )

            else if model.panels.file /= Nothing then
                ( { model | panels = Panels.closeFile model.panels }, [] )

            else if model.removing /= Nothing then
                ( { model | removing = Nothing }, [] )

            else
                ( { model | reporter = Reporter.closeList model.reporter }, [] )

        PanelsMsg panelsMsg ->
            let
                ( panels, effects ) =
                    Panels.update { page = model.page } panelsMsg model.panels
            in
            ( { model | panels = panels }, List.map (Effect.map PanelsMsg) effects )

        BeadTitlesMsg beadTitlesMsg ->
            beadTitlesStep (BeadTitles.update (titlesContext model) beadTitlesMsg) model

        NotifyPressed ->
            ( model, pushFor model msg |> Maybe.map (Ports.push >> Do >> List.singleton) |> Maybe.withDefault [] )

        PushFound found ->
            ( { model | push = found }, [] )

        PushTurnedOn device ->
            ( { model | push = Maybe.map (\push -> { push | endpoint = Just device.endpoint }) model.push }
            , [ Made (Change.draft (Change.Notify { on = True, device = device })) ]
            )

        PushTurnedOff device ->
            ( { model | push = Maybe.map (\push -> { push | endpoint = Nothing }) model.push }
            , [ Made (Change.draft (Change.Notify { on = False, device = device })) ]
            )

        ReportLoaded (Ok report) ->
            case report.model of
                Just saved ->
                    ( restoreReport saved report.messages { model | restoring = Nothing }
                    , [ Run (Task.perform (\_ -> NoOp) (Dom.setViewport report.scroll.x report.scroll.y)) ]
                    )

                Nothing ->
                    showPresentBoard "This report is too old to open in this docket." model

        ReportLoaded (Err error) ->
            showPresentBoard error model

        -- update unwraps it before it gets here.
        CheckTimed _ reply ->
            step reply model

        VisibilityChanged Browser.Events.Hidden ->
            ( model, [] )

        ConnectionTested _ _ ->
            ( model, [] )

        PageEventSeen _ ->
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


tabContext : Model -> BacklogTab.Context
tabContext model =
    { page = model.page, restoring = model.restoring /= Nothing, priorities = model.priorities }


{-| The start form's state with this form.
-}
withForm : Start.State -> StartForm.State -> StartForm.State
withForm form state =
    { state | form = form }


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


{-| The queue with the owner's choice of a priority for the bead, and the change
to send now; unchanged when the backlog does not list the bead or it shows that
priority.
-}
choosePriority : Model -> Backlog.Ref -> Int -> ( Priorities.Queue, Maybe Priorities.Change )
choosePriority model bead priority =
    let
        shown : Maybe Int
        shown =
            BacklogTab.priorityOf model.priorities model.backlogTab bead
    in
    if shown == Nothing || shown == Just priority then
        ( model.priorities, Nothing )

    else
        Priorities.choose model.page bead priority model.priorities


{-| Takes docket's answer to a change of the queue.
-}
takeChangeReply : String -> Change.Reply -> Model -> ( Model, List (Effect Msg) )
takeChangeReply id reply model =
    case Sync.reply id reply model.board model.sync of
        Just ( queue, replied, next ) ->
            let
                answered : Model
                answered =
                    { model | sync = queue, threads = Threads.keepRefusedTyping reply replied model.threads }
            in
            -- Before the first board nothing says what is on it.
            ( if model.board.seq > 0 then
                noteHeldRefusals answered

              else
                answered
            , if reply == Change.Failed then
                []

              else
                asksFor (changeAsk model.page) next ++ [ CheckBoard ]
            )

        Nothing ->
            let
                ( priorities, next ) =
                    Priorities.reply id reply (Maybe.withDefault 0 (Maybe.map .seq model.backlogTab.backlog)) model.priorities
                        |> Maybe.withDefault ( model.priorities, Nothing )
            in
            ( { model | priorities = priorities }, asksFor (priorityAsk model.page) next )


{-| Takes in a reply that carries the board, and tells the shell the board has
been read.
-}
takeBoardAndAsk : Msg -> Model -> ( Model, List (Effect Msg) )
takeBoardAndAsk msg model =
    let
        ( taken, effects ) =
            takeReplyAndAsk msg model
    in
    ( taken, effects ++ [ Do (Ports.screenRead "board") ] )


{-| Takes in a board reply, and asks for the next source's title.
-}
takeReplyAndAsk : Msg -> Model -> ( Model, List (Effect Msg) )
takeReplyAndAsk msg model =
    let
        ( taken, scrolls ) =
            takeReply msg model

        ( asked, asks ) =
            beadTitlesStep (BeadTitles.askNext (titlesContext taken)) taken

        waits : List (Effect Msg)
        waits =
            case ( model.lost, taken.lost ) of
                ( Nothing, Just lost ) ->
                    [ Run (Process.sleep LostThread.escapeIgnoredFor |> Task.perform (\() -> LostThreadMsg (LostThread.LostThreadEscapable lost.card))) ]

                _ ->
                    []
    in
    ( asked, asks ++ waits ++ scrolls )


{-| Hands the bead titles one of their steps.
-}
beadTitlesStep : (BeadTitles.State -> ( BeadTitles.State, List (Effect BeadTitles.Msg) )) -> Model -> ( Model, List (Effect Msg) )
beadTitlesStep change model =
    let
        ( titles, effects ) =
            change model.beadTitles
    in
    ( { model | beadTitles = titles }, List.map (Effect.map BeadTitlesMsg) effects )


titlesContext : Model -> BeadTitles.Context
titlesContext model =
    { page = model.page, prefixes = model.board.prefixes, sources = shownSources (shownThreads model) }


beadHovered : String -> String -> RichView.Anchor -> Msg
beadHovered id project anchor =
    BeadTitlesMsg (BeadTitles.BeadHovered id project anchor)


beadHoverEnded : Msg
beadHoverEnded =
    BeadTitlesMsg BeadTitles.BeadHoverEnded


{-| What a board reply changes, and the scroll that waited for it. It makes no
request: the title to ask for is read from its result.
-}
takeReply : Msg -> Model -> ( Model, List (Effect Msg) )
takeReply msg model =
    case msg of
        BoardLoaded tag (Ok board) ->
            let
                otherLog : Bool
                otherLog =
                    board.seq < model.board.seq || (board.seq == model.board.seq && tagsDiffer model.boardTag tag)

                held : Model
                held =
                    { model
                        | boardArrived = True
                        , sync =
                            if otherLog then
                                Sync.forgetLog model.sync

                            else
                                Sync.dropLanded model.sync
                        , connection = Connection.success model.connection
                    }
            in
            -- A whole board at the page's seq can still be another log's, which
            -- its tag shows.
            if board.seq == model.board.seq && board.home == model.board.home && board.units == model.board.units && board.running == model.board.running && board.prefixes == model.board.prefixes && board.notifications == model.board.notifications && board.schedulerOn == model.board.schedulerOn && board.schedulerRuns == model.board.schedulerRuns && board.feed == model.board.feed && board.reports == model.board.reports && not (tagsDiffer model.boardTag tag) then
                ( noteHeldRefusals { held | boardTag = tag }, [] )

            else
                showBoard tag board (dropFocus (Threads.dropMissingFocus board) { held | boardRestored = False })

        BoardLoaded _ (Err error) ->
            ( { model | connection = Connection.failure error model.connection }, [] )

        BoardChanged tag changes ->
            let
                replied : Model
                replied =
                    { model | connection = Connection.success model.connection }
            in
            if isStale changes model.board then
                ( replied, [] )

            else
                showBoard tag (Board.merge changes model.board) (dropFocus (Threads.dropRemovedFocus changes model.board) replied)

        _ ->
            ( model, [] )


{-| Hands the reporter its message.
-}
reporterStep : Reporter.Msg -> Model -> ( Model, List (Effect Msg) )
reporterStep reporterMsg model =
    let
        ( reporter, effects ) =
            Reporter.update { page = model.page, snapshot = reportedPage model } reporterMsg model.reporter
    in
    ( { model | reporter = reporter }, List.map (Effect.map ReporterMsg) effects )


{-| The page as a report filed at this scroll holds it, whole and by reference,
with the reporter's state as given.
-}
reportedPage : Model -> Scroll -> Reporter.State -> { page : String, refPage : String }
reportedPage model scroll reporter =
    let
        kept : List String
        kept =
            messages model

        filed : Model
        filed =
            { model | reporter = reporter }
    in
    { page = Encode.encode 0 (wholePage kept filed scroll)
    , refPage = Encode.encode 0 (referencePage kept filed scroll)
    }


storeReports : List Encode.Value -> Cmd msg
storeReports operations =
    if List.isEmpty operations then
        Cmd.none

    else
        Ports.reportStore (Encode.list identity operations)


sendReport : { id : String, request : Api.Upload, files : List Outbox.Attachment } -> (Outbox.Reply -> msg) -> Cmd msg
sendReport upload reply =
    case Decode.decodeValue (Decode.list File.decoder) (Encode.list .value upload.files) of
        Ok files ->
            Api.uploadReport upload.request files reply

        Err _ ->
            Task.succeed (reply (Outbox.Refused "The stored files cannot be read"))
                |> Task.perform identity


{-| What a press on the notify button asks of the shell: to end the subscription
while the button shows notifications on, else to subscribe with docket's key.
Nothing for any other message, and without the button.
-}
pushFor : Model -> Msg -> Maybe Encode.Value
pushFor model msg =
    case msg of
        NotifyPressed ->
            Maybe.map2
                (\held found ->
                    if notificationsOn model held found then
                        Encode.object [ ( "off", Encode.bool True ) ]

                    else
                        Encode.object [ ( "on", Encode.string held.key ) ]
                )
                model.board.notifications
                model.push

        _ ->
            Nothing


{-| Whether notifications show as on for this device: as the owner's newest
change the board does not show says, else when docket holds the browser's
subscription.
-}
notificationsOn : Model -> Board.Notifications -> Push.Found -> Bool
notificationsOn model held found =
    case Sync.notifying model.sync of
        Just on ->
            on

        Nothing ->
            found.endpoint
                |> Maybe.map (\endpoint -> List.member endpoint held.devices)
                |> Maybe.withDefault False


{-| Reads what the shell reports of web push; anything else is NoOp.
-}
pushReportedMsg : Decode.Value -> Msg
pushReportedMsg value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.field "found" (Decode.map PushFound (Decode.nullable Push.foundDecoder))
            , Decode.field "turnedOn" (Decode.map PushTurnedOn Push.subscriptionDecoder)
            , Decode.field "turnedOff" (Decode.map PushTurnedOff Push.subscriptionDecoder)
            ]
        )
        value
        |> Result.withDefault NoOp


{-| Reads what the shell found in a test of the connection; anything else is
NoOp.
-}
connectionTestedMsg : Decode.Value -> Msg
connectionTestedMsg value =
    let
        finding : Decoder ConnectionRecord.Finding
        finding =
            Decode.oneOf
                [ Decode.field "offline" (Decode.succeed ConnectionRecord.Offline)
                , Decode.field "worker" (Decode.succeed ConnectionRecord.WorkerAnswered)
                , otherRoute
                ]

        -- A 5xx on the other route is no answer.
        otherRoute : Decoder ConnectionRecord.Finding
        otherRoute =
            Decode.map2 Tuple.pair (Decode.field "other" Decode.int) (Decode.field "status" Decode.int)
                |> Decode.andThen
                    (\( at, status ) ->
                        if status < 500 then
                            Decode.succeed (ConnectionRecord.OtherAnswered (Time.millisToPosix at))

                        else
                            Decode.fail "the other route did not answer"
                    )
    in
    Decode.decodeValue (Decode.map2 ConnectionTested (Decode.field "run" Decode.int) finding) value
        |> Result.withDefault NoOp


{-| Reads an event of the page as the shell saw it; anything else is NoOp.
-}
pageEventSeenMsg : Decode.Value -> Msg
pageEventSeenMsg value =
    let
        event : String -> Decoder ConnectionRecord.Event
        event name =
            case name of
                "hidden" ->
                    Decode.succeed ConnectionRecord.Hidden

                "shown" ->
                    Decode.succeed ConnectionRecord.Shown

                "reload" ->
                    Decode.succeed ConnectionRecord.Reload

                _ ->
                    Decode.fail ("unknown page event " ++ name)
    in
    Decode.decodeValue
        (Decode.map2 (\seen at -> PageEventSeen { event = seen, at = Time.millisToPosix at })
            (Decode.field "event" Decode.string |> Decode.andThen event)
            (Decode.field "at" Decode.int)
        )
        value
        |> Result.withDefault NoOp


{-| Reads what storage answers; anything else is NoOp.
-}
storageMsg : Decode.Value -> Msg
storageMsg =
    Reporter.reportStoredMsg >> Maybe.map ReporterMsg >> Maybe.withDefault NoOp


{-| The page a report saved, its screen with it, kept on this page's id and the
state the model does not encode (the bead requests made and in flight), listing
the steps the report names.
-}
restoreReport : Model -> List String -> Model -> Model
restoreReport saved names model =
    { saved
        | page = model.page
        , sync = Sync.restored model.sync saved.sync
        , priorities = Priorities.restored model.priorities saved.priorities
        , start = StartForm.restored model.start saved.start
        , pageBuild = model.pageBuild
        , pageCommit = model.pageCommit
        , newerPage = model.newerPage
        , touch = model.touch
        , connectionRecord = model.connectionRecord
        , boardTag = model.boardTag
        , boardRestored = True
        , beadTitles = BeadTitles.restored model.beadTitles saved.beadTitles
        , notice = model.notice
        , history = List.take ReportStep.historyLimit (List.reverse names)
        , restoring = Nothing
        , reporter = Reporter.restored model.reporter saved.reporter
    }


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


{-| What the report carries: the model, the names of the last steps, and the scroll.
-}
wholePage : List String -> Model -> Scroll -> Encode.Value
wholePage kept model scroll =
    pageObject model (encodeModel model) kept scroll


{-| The page with the cards of each board docket served with an ETag named by
reference.
-}
referencePage : List String -> Model -> Scroll -> Encode.Value
referencePage kept model scroll =
    pageObject model (encodeReferenceModel model) kept scroll


{-| A report's page: the page's commit and record, with its model as given in
either form and the names of its steps.
-}
pageObject : Model -> Encode.Value -> List String -> Scroll -> Encode.Value
pageObject page model names scroll =
    Encode.object
        ([ ( "commit", Encode.string page.pageCommit )
         , ( "model", model )
         , ( "restoreFrom", Encode.string "model" )
         , ( "messages", Encode.list encodeStep names )
         , ( "scroll", encodeScroll scroll )
         ]
            ++ (page.connectionRecord
                    |> Maybe.map (\record -> [ ( "connection", ConnectionRecord.report record ) ])
                    |> Maybe.withDefault []
               )
        )


encodeStep : String -> Encode.Value
encodeStep name =
    Encode.object [ ( "type", Encode.string name ) ]


{-| A changes reply below the board's seq was overtaken by a later one.
-}
isStale : Board -> Board -> Bool
isStale changes board =
    changes.seq < board.seq


encodeScroll : Scroll -> Encode.Value
encodeScroll scroll =
    Encode.object [ ( "x", Encode.float scroll.x ), ( "y", Encode.float scroll.y ) ]


{-| The page's model without the open report box, the message history or the
bead requests in flight.
-}
encodeModel : Model -> Encode.Value
encodeModel model =
    encodeModelWithBoard [ ( "board", Board.encode model.board ) ] model


{-| The model with its board's cards named by reference and the ETag that says
which board they are of. The model as encodeModel writes it without an ETag, or
while its board is one restored from a report: those cards were not served with
the live docket's ETag.
-}
encodeReferenceModel : Model -> Encode.Value
encodeReferenceModel model =
    case ( model.boardTag, model.boardRestored ) of
        ( Just tag, False ) ->
            encodeModelWithBoard [ ( "boardTag", Encode.string tag ), ( "board", Board.encodeByRef model.board ) ] model

        _ ->
            encodeModel model


encodeModelWithBoard : List ( String, Encode.Value ) -> Model -> Encode.Value
encodeModelWithBoard board model =
    Encode.object
        (( "page", Encode.string model.page )
            :: board
            ++ Threads.encode model.threads
            ++ Panels.encode model.panels
            ++ [ ( "keyList", Encode.bool model.keyList ) ]
            ++ Reporter.encodeReports model.reporter
            ++ Press.encodePressed model.pressed
            ++ WorkTab.encode (workContext model) model.workTab
            ++ LastMessages.encodeOpenMessages model.openMessages
            ++ BeadTitles.encode model.beadTitles
            ++ encodeSync model.sync
            ++ encodePriorities model.priorities
            ++ encodeConnection model.connection
            ++ encodePush model.push
            ++ HeldShift.encode model.heldShift
            ++ encodeScreen model.screen
            ++ BacklogTab.encode model.backlogTab
            ++ encodeBoardArrived model.board.seq model.boardArrived
            ++ StartForm.encode model.start
            ++ Removing.encodeRemoving model.removing
            ++ LostThread.encodeLost model.lost
            ++ Rename.encodeRenameBox model.renameBox
        )


{-| That an empty log's board has been read. A seq above 0 says by itself that a
board has been, so nothing else is written, as by a page saved before the flag.
-}
encodeBoardArrived : Int -> Bool -> List ( String, Encode.Value )
encodeBoardArrived seq arrived =
    if arrived && seq == 0 then
        [ ( "boardArrived", Encode.bool True ) ]

    else
        []


{-| The screen, unless it is the board's, which a page saved without one is.
-}
encodeScreen : String -> List ( String, Encode.Value )
encodeScreen screen =
    if screen == "board" then
        []

    else
        [ ( "screen", Encode.string screen ) ]


{-| What the shell reported of web push; nothing before it did.
-}
encodePush : Maybe Push.Found -> List ( String, Encode.Value )
encodePush push =
    push
        |> Maybe.map (\found -> [ ( "push", Push.encodeFound found ) ])
        |> Maybe.withDefault []


{-| The queue; nothing when it holds nothing, as a page saved before it.
-}
encodeSync : Sync.Queue -> List ( String, Encode.Value )
encodeSync queue =
    SavedQueue.encode queue
        |> Maybe.map (\value -> [ ( "sync", value ) ])
        |> Maybe.withDefault []


{-| The queue of priorities; nothing when it holds nothing, as a page saved
before it.
-}
encodePriorities : Priorities.Queue -> List ( String, Encode.Value )
encodePriorities queue =
    Priorities.encode queue
        |> Maybe.map (\value -> [ ( "priorities", value ) ])
        |> Maybe.withDefault []


{-| What is known of the polls; nothing before any is, as a page saved before it.
-}
encodeConnection : Connection.State -> List ( String, Encode.Value )
encodeConnection connection =
    Connection.encode connection
        |> Maybe.map (\value -> [ ( "connection", value ) ])
        |> Maybe.withDefault []


{-| Reads back what encodeModel wrote, with an empty history, a closed reporter
and no bead requests in flight; a page saved before bead titles reads none, and
one saved before the backlog is the board's.
-}
modelDecoder : Decoder Model
modelDecoder =
    Decode.succeed
        (\page board threads workTab panels keyList beadTitles queue connection reporter pressed push heldShift screen backlogTab boardArrived priorities start removing openMessages lost renameBox ->
            settleWorkTab <|
                withThreads Threads.updateSlots <|
                    withThreads Threads.layoutDrawn <|
                        withQuestion removing <|
                            markCards
                                { page = page
                                , screen = screen
                                , board = board
                                , backlogTab = backlogTab
                                , threads = threads
                                , workTab = workTab
                                , renameBox = renameBox
                                , boardTag = Nothing
                                , boardRestored = False
                                , boardArrived = boardArrived || board.seq > 0
                                , pressed = pressed
                                , history = []
                                , restoring = Nothing
                                , notice = Nothing
                                , reporter = reporter
                                , panels = panels
                                , beadTitles = beadTitles
                                , openMessages = openMessages
                                , keyList = keyList
                                , sync = queue
                                , marks = Dict.empty
                                , priorities = priorities
                                , connection = connection
                                , push = push
                                , pageBuild = ""
                                , pageCommit = ""
                                , newerPage = False
                                , touch = False
                                , heldShift = heldShift
                                , start = start
                                , removing = Removing.initial
                                , lost = lost
                                , connectionRecord = Nothing
                                }
        )
        |> andMap (Decode.field "page" Decode.string)
        |> andMap (Decode.field "board" Board.decoder)
        |> andMap Threads.decoder
        |> andMap WorkTab.decoder
        |> andMap Panels.decoder
        |> andMap (Decode.oneOf [ Decode.field "keyList" Decode.bool, Decode.succeed False ])
        |> andMap BeadTitles.decoder
        |> andMap (Decode.oneOf [ Decode.field "sync" Sync.decoder, Decode.succeed Sync.empty ])
        |> andMap (Decode.oneOf [ Decode.field "connection" Connection.decoder, Decode.succeed Connection.initial ])
        |> andMap Reporter.decoder
        |> andMap Press.decoder
        |> andMap (Decode.oneOf [ Decode.field "push" (Decode.map Just Push.foundDecoder), Decode.succeed Nothing ])
        |> andMap HeldShift.decoder
        |> andMap (Decode.oneOf [ Decode.field "screen" Decode.string, Decode.succeed "board" ])
        |> andMap BacklogTab.decoder
        |> andMap (Decode.oneOf [ Decode.field "boardArrived" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "priorities" Priorities.decoder, Decode.succeed Priorities.empty ])
        |> andMap StartForm.decoder
        |> andMap Removing.savedRemovingDecoder
        |> andMap LastMessages.decoder
        |> andMap LostThread.decoder
        |> andMap Rename.decoder


{-| Reads a filed report's step names, scroll and saved model; its other fields,
and those of each message but its type, are ignored.
-}
reportDecoder : Decoder Report
reportDecoder =
    Decode.map3 Report
        (Decode.field "messages" (Decode.list (Decode.field "type" Decode.string)))
        (Decode.field "scroll" scrollDecoder)
        (Decode.maybe (Decode.field "restoreFrom" Decode.value)
            |> Decode.andThen
                (\marker ->
                    case marker of
                        Just _ ->
                            Decode.field "restoreFrom" restoreMarkerDecoder
                                |> Decode.andThen (\() -> Decode.field "model" (Decode.map Just modelDecoder))

                        Nothing ->
                            Decode.succeed Nothing
                )
        )


restoreMarkerDecoder : Decoder ()
restoreMarkerDecoder =
    Decode.string
        |> Decode.andThen
            (\marker ->
                if marker == "model" then
                    Decode.succeed ()

                else
                    Decode.fail ("restoreFrom is \"" ++ marker ++ "\", expected \"model\"")
            )


scrollDecoder : Decoder Scroll
scrollDecoder =
    Decode.map2 Scroll (Decode.field "x" Decode.float) (Decode.field "y" Decode.float)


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
                    Just (nextBoardRequest model)

                _ ->
                    Nothing
        )
        (effectsOf model msg)


{-| What handling the message asks to be done: update carries out these.
-}
effectsOf : Model -> Msg -> List (Effect Msg)
effectsOf model msg =
    case msg of
        CheckTimed _ reply ->
            effectsOf model reply

        _ ->
            let
                { changed, effects } =
                    handled msg model
            in
            Tuple.second (carryOut changed effects)


{-| What the page asks for as it starts: the report it restores, or else what it
has yet to send, the board and the backlog.
-}
startEffects : Model -> List (Effect Msg)
startEffects model =
    case model.restoring of
        Just id ->
            [ Ask (Api.reportFetchRequest model.page id) (reportResult id >> ReportLoaded) ]

        Nothing ->
            asksFor (changeAsk model.page) (Sync.toSend model.sync)
                ++ asksFor (priorityAsk model.page) (Priorities.toSend model.priorities)
                ++ asksFor (StartForm.startAsk attempt model.page) (Start.toSend model.start.form)
                ++ (if model.start.form.shown && Start.unlisted model.start.form then
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                    else
                        []
                   )
                ++ [ CheckBoard, Effect.map BacklogTabMsg (BacklogTab.read model.page) ]


{-| The page's check for news of the board, which a page restoring a report
does not make.
-}
boardCheck : Model -> List (Effect msg)
boardCheck model =
    if model.restoring == Nothing then
        [ CheckBoard ]

    else
        []


{-| Asks for the changes since the board the page holds, or for the board.
-}
nextBoardRequest : Model -> Api.Request
nextBoardRequest model =
    Api.boardRequest model.page model.board.seq model.boardTag


{-| The effect that sends what is next; none when nothing is.
-}
asksFor : (a -> Effect Msg) -> Maybe a -> List (Effect Msg)
asksFor ask next =
    next |> Maybe.map (ask >> List.singleton) |> Maybe.withDefault []


{-| One attempt at what goes under this id, whose reply is told by it.
-}
attempt : String -> Api.Request -> Effect Msg
attempt id request =
    Ask request (Api.changeResult >> ChangeReplied id)


changeAsk : String -> Change.Change -> Effect Msg
changeAsk page change =
    attempt change.id (Api.changeRequest page change)


priorityAsk : String -> Priorities.Change -> Effect Msg
priorityAsk page change =
    attempt change.id (Api.priorityRequest page change.id { project = change.project, id = change.bead } change.priority)


{-| Does to the page what handling a message asks for, in order, and gives the
effects that are left to become commands. A change is queued, and sent when it
is next, the same way whatever its kind.
-}
carryOut : Model -> List (Effect Msg) -> ( Model, List (Effect Msg) )
carryOut model effects =
    List.foldl
        (\effect ( page, left ) -> Tuple.mapSecond (\more -> left ++ more) (carry effect page))
        ( model, [] )
        effects


carry : Effect Msg -> Model -> ( Model, List (Effect Msg) )
carry effect model =
    case effect of
        Made draft ->
            withQueue model (Sync.add model.page model.board.running draft model.sync)

        Acted ->
            ( model, [] )

        DropRefusedMessage change ->
            ( { model | sync = Sync.dropRefusedMessage change model.sync }, [] )

        LeaveSession session ->
            ( { model | threads = Threads.leaveSession session model.board model.threads }, [] )

        TakeBack ->
            case Sync.undo model.page model.board.undo (shownOn model) model.sync of
                Just ( _, taken ) ->
                    withQueue model taken

                Nothing ->
                    ( model, [] )

        EndPress ->
            ( { model | pressed = Nothing }, [] )

        ScrollTo _ _ ->
            ( model, [ effect ] )

        SetPriority bead priority ->
            let
                ( priorities, next ) =
                    choosePriority { model | priorities = Priorities.discardRestored model.priorities } bead priority
            in
            ( { model | priorities = priorities }, asksFor (priorityAsk model.page) next )

        StartOn selection ->
            let
                opened : Start.State
                opened =
                    Start.openOn selection model.start.form

                -- A waiting plain start is shown as it is, with its project
                -- choices.
                projects : List (Effect Msg)
                projects =
                    if model.start.form.wait /= Nothing && model.start.form.beads == Nothing then
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]

                    else
                        []
            in
            ( { model | start = withForm opened model.start }, projects ++ [ StartForm.focusStartForm opened ] )

        SendStart pending ->
            ( model, [ StartForm.startAsk attempt model.page pending ] )

        BacklogTaken seq ->
            ( { model | priorities = Priorities.read seq model.priorities }, [ Do (Ports.screenRead "backlog") ] )

        Say notice ->
            ( { model | notice = notice }, [] )

        StoreReports _ ->
            ( model, [ effect ] )

        Upload _ _ ->
            ( model, [ effect ] )

        Ask _ _ ->
            ( model, [ effect ] )

        CheckBoard ->
            ( model, [ effect ] )

        Do _ ->
            ( model, [ effect ] )

        Run _ ->
            ( model, [ effect ] )


{-| The page with this queue, and what sends the change that is next.
-}
withQueue : Model -> ( Sync.Queue, Maybe Change.Change ) -> ( Model, List (Effect Msg) )
withQueue model ( sync, next ) =
    ( { model | sync = sync }, asksFor (changeAsk model.page) next )


{-| The commands of the effects that carryOut left. The model is the one the
message acted on, whose board the check goes on from.
-}
commandsOf : Model -> List (Effect Msg) -> Cmd Msg
commandsOf model effects =
    Cmd.batch
        (List.map
            (\effect ->
                case effect of
                    Ask request reader ->
                        sendReading reader request

                    CheckBoard ->
                        sendCheck (nextBoardRequest model)

                    Do cmd ->
                        Cmd.map (\() -> NoOp) cmd

                    Run cmd ->
                        cmd

                    ScrollTo target motion ->
                        Cmd.map glideMeasured (Scroll.scrollTo motion target)

                    StoreReports operations ->
                        storeReports operations

                    Upload upload reply ->
                        sendReport upload reply

                    -- carryOut leaves none that changes the page.
                    _ ->
                        Cmd.none
            )
            effects
        )


sendReading : (Http.Response String -> Msg) -> Api.Request -> Cmd Msg
sendReading reader request =
    Http.request
        { method = request.method
        , headers = List.map (\( k, v ) -> Http.header k v) request.headers
        , url = request.url
        , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
        , expect = Http.expectStringResponse (Result.withDefault NoOp) (reader >> Ok)
        , timeout = request.timeout
        , tracker = Nothing
        }


{-| Sends a check of the board, timed by the clock just before and after it.
-}
sendCheck : Api.Request -> Cmd Msg
sendCheck request =
    Task.map3 (\sent reply ended -> CheckTimed { sent = sent, ended = ended } reply)
        Time.now
        (Http.task
            { method = request.method
            , headers = List.map (\( k, v ) -> Http.header k v) request.headers
            , url = request.url
            , body = Maybe.withDefault Http.emptyBody (Maybe.map Http.jsonBody request.body)
            , resolver = Http.stringResolver (boardResponse >> Ok)
            , timeout = request.timeout
            }
        )
        Time.now
        |> Task.perform identity


{-| A tag is kept only when it is a quoted 16 hex digit ETag, the form the
server sends; anything else (such as `*` or a tag with a newline) is dropped.
-}
validTag : String -> Maybe String
validTag tag =
    let
        digits : String
        digits =
            String.dropLeft 1 (String.dropRight 1 tag)
    in
    if String.length tag == 18 && String.startsWith "\"" tag && String.endsWith "\"" tag && String.all isLowerHex digits then
        Just tag

    else
        Nothing


isLowerHex : Char -> Bool
isLowerHex c =
    Char.isDigit c || (c >= 'a' && c <= 'f')


{-| Reads the board's answer: a 304 is BoardUnchanged, a 200 the whole board
(BoardLoaded) or the changes to it (BoardChanged), as the reply marks itself,
with the ETag it came with (header names are lowercased by elm/http). A 200 or
304 that names the page served comes wrapped in PageServed.
-}
boardResponse : Http.Response String -> Msg
boardResponse response =
    case response of
        Http.GoodStatus_ metadata body ->
            case Decode.decodeString boardReplyDecoder body of
                Ok toMsg ->
                    toMsg (Dict.get "etag" metadata.headers |> Maybe.andThen validTag)
                        |> namingPage metadata

                Err e ->
                    BoardLoaded Nothing (Err (Http.BadBody (Decode.errorToString e)))

        Http.BadStatus_ metadata _ ->
            if metadata.statusCode == 304 then
                namingPage metadata BoardUnchanged

            else
                BoardLoaded Nothing (Err (Http.BadStatus metadata.statusCode))

        Http.BadUrl_ url ->
            BoardLoaded Nothing (Err (Http.BadUrl url))

        Http.Timeout_ ->
            BoardLoaded Nothing (Err Http.Timeout)

        Http.NetworkError_ ->
            BoardLoaded Nothing (Err Http.NetworkError)


namingPage : Http.Metadata -> Msg -> Msg
namingPage metadata msg =
    Dict.get "docket-page-build" metadata.headers
        |> Maybe.map (\id -> PageServed id msg)
        |> Maybe.withDefault msg


{-| The message a board reply makes once given its tag.
-}
boardReplyDecoder : Decoder (Maybe String -> Msg)
boardReplyDecoder =
    Decode.map2
        (\whole board tag ->
            if whole == Just True then
                BoardLoaded tag (Ok board)

            else
                BoardChanged tag board
        )
        (Decode.maybe (Decode.field "whole" Decode.bool))
        Board.decoder


{-| Text for a decode error built from its path and failure messages only,
so the decoded value (which can be a whole report) is never printed.
-}
decodeErrorText : Decode.Error -> String
decodeErrorText error =
    errorTextFrom [ Just error ] ""


{-| Adds the text of each pending error, in order; `Nothing` is the "; " between
two alternatives of a `OneOf`.
-}
errorTextFrom : List (Maybe Decode.Error) -> String -> String
errorTextFrom pending written =
    case pending of
        [] ->
            written

        Nothing :: rest ->
            errorTextFrom rest (written ++ "; ")

        (Just (Decode.Field name inner)) :: rest ->
            errorTextFrom (Just inner :: rest) (written ++ "." ++ name)

        (Just (Decode.Index i inner)) :: rest ->
            errorTextFrom (Just inner :: rest) (written ++ "[" ++ String.fromInt i ++ "]")

        (Just (Decode.Failure message _)) :: rest ->
            errorTextFrom rest (written ++ ": " ++ message)

        (Just (Decode.OneOf errors)) :: rest ->
            errorTextFrom (List.intersperse Nothing (List.map Just errors) ++ rest) written


reportResult : String -> Http.Response String -> Result String Report
reportResult id response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString reportDecoder body
                |> Result.mapError (\e -> "Report " ++ id ++ " is not valid: " ++ decodeErrorText e)

        Http.BadStatus_ metadata _ ->
            if metadata.statusCode == 404 then
                Err ("No report " ++ id)

            else
                Err ("Cannot load report " ++ id ++ " (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Cannot load report " ++ id ++ ": bad url " ++ url)

        Http.Timeout_ ->
            Err ("Cannot load report " ++ id ++ ": the server did not answer in time")

        Http.NetworkError_ ->
            Err ("Cannot load report " ++ id ++ ": cannot reach the server")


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
    div (choiceKeyGuard model ++ LostThread.inertBehind model.lost)
        (viewReporter model
            :: Panels.viewBeadPanel PanelsMsg model.panels.bead
            :: BeadTitles.viewBeadTitle model.beadTitles
            :: Panels.viewFilePanel PanelsMsg model.panels.file
            :: viewSync model
            :: viewBar model
            :: viewMasthead model
            :: viewScreen model
        )


{-| While choices are open, stops Enter and Space outside fields from also
pressing the button or link that has the browser's focus, which would open the
choices again after the key closed them.
-}
choiceKeyGuard : Model -> List (Html.Attribute Msg)
choiceKeyGuard model =
    if model.screen == "backlog" && model.backlogTab.choosing /= Nothing then
        [ Html.Events.preventDefaultOn "keydown"
            (Keys.outsideFields
                |> Decode.andThen (\() -> Decode.field "key" Decode.string)
                |> Decode.andThen
                    (\pressed ->
                        if pressed == "Enter" || pressed == " " then
                            Decode.succeed ( NoOp, True )

                        else
                            Decode.fail "the key presses nothing"
                    )
            )
        ]

    else
        []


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
            viewBoard model


viewBoard : Model -> List (Html Msg)
viewBoard model =
    if model.restoring == Nothing then
        [ StackView.lanes (orEmptyNodes (inSlots model.threads.slots (List.map (\( project, entries ) -> ( project, viewProject model ( project, entries ) )) (shownLanes (shownThreads model))))) ]

    else
        []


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


{-| The unsent changes of both queues and the connection's sentence in one line;
an empty node when there is neither, so that the line's coming and going leaves
the rest of the page in place.
-}
viewSync : Model -> Html Msg
viewSync model =
    let
        unsent : { count : Int, wait : Maybe Int }
        unsent =
            SyncLine.unsentChanges model
    in
    case List.filterMap identity [ SyncLine.sentence unsent, Connection.line model.connection ] of
        [] ->
            text ""

        sentences ->
            Piece.syncLine
                { message = String.join " " sentences
                , onReload =
                    if unsent.wait /= Nothing || Connection.line model.connection /= Nothing then
                        Just ReloadPressed

                    else
                        Nothing
                }


{-| What stays at the top of the window on every tab.
-}
viewBar : Model -> Html Msg
viewBar model =
    Piece.bar
        { tabs =
            Piece.tabs
                { current = model.screen
                , waiting = Maybe.map (\counts -> counts.open + counts.parked) (mastheadCounts model)
                , blocked = Board.blockedCount (drawnBoard model)
                , idle = Board.idleCount (drawnBoard model)
                , ready = Maybe.map BacklogTab.readyCount model.backlogTab.backlog
                , unread = List.length (FeedTab.unreadEntries model.board.feed model.sync)
                , onOpen = TabOpened
                }
        , hint = model.threads.typing == Nothing && model.reporter.reporter == Nothing
        , start = StartForm.startButton { unsent = model.start.form.wait /= Nothing && not model.start.form.shown, onOpen = StartFormMsg StartForm.StartOpened }
        , onReport = ReporterMsg Reporter.ReportOpened
        , reports =
            Reporter.reportsButton
                { unhandled = List.length (List.filter (.bead >> (==) "") model.board.reports)
                , onPress = ReporterMsg Reporter.ReportListToggled
                }
        }


{-| The stack counts over the threads, with the page's word on notifications
where docket and the browser both can; nothing on the other tabs.
-}
viewMasthead : Model -> Html Msg
viewMasthead model =
    if model.screen /= "board" then
        text ""

    else
        case Maybe.map2 (notifyingOf model) model.board.notifications model.push of
            Just notifying ->
                Piece.notifyingMasthead (mastheadCounts model) notifying

            Nothing ->
                Piece.masthead (mastheadCounts model)


notifyingOf : Model -> Board.Notifications -> Push.Found -> Piece.Notifying Msg
notifyingOf model held found =
    if found.blocked then
        Piece.Blocked

    else
        Piece.Offered
            { on = notificationsOn model held found
            , refused = Refusals.why Change.OnNotifications (Sync.refusals model.sync)
            , onPress = NotifyPressed
            }


{-| The masthead's counts, none while a report restores.
-}
mastheadCounts : Model -> Maybe { stacks : Int, open : Int, answered : Int, parked : Int }
mastheadCounts model =
    if model.restoring == Nothing then
        Just (countShown (drawnBoard model).sessions)

    else
        Nothing


{-| The stacks with a shown card, and their shown cards by status.
-}
countShown : List Session -> { stacks : Int, open : Int, answered : Int, parked : Int }
countShown sessions =
    let
        counted : List (List Card)
        counted =
            List.map (\s -> List.filter (not << Board.isGone) s.cards) sessions
                |> List.filter (not << List.isEmpty)

        withStatus : Status -> Int
        withStatus status =
            List.length (List.filter (\c -> c.status == status) (List.concat counted))
    in
    { stacks = List.length counted
    , open = withStatus Open
    , answered = withStatus Answered
    , parked = withStatus Later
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
        , Maybe.map Piece.notice model.notice |> Maybe.withDefault (text "")
        , Reporter.viewReportBox ReporterMsg (HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift Reporter.reportBoxKey) model.reporter
        , if model.keyList then
            viewKeyList model.screen

          else
            text ""
        , if model.newerPage then
            Piece.reloadBar { onReload = ReloadPressed }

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


{-| The list of the keys that work on the screen.
-}
viewKeyList : String -> Html Msg
viewKeyList screen =
    if screen /= "board" then
        Piece.threadlessKeyList { onClose = KeyListClosed, beads = screen == "backlog" }

    else
        Piece.keyList { onClose = KeyListClosed }


viewProject : Model -> ( String, List ( String, Entry ) ) -> List Slots.Slot -> Html Msg
viewProject model ( project, entries ) slots =
    StackView.board
        { project = fromHome model.board.home project, stacks = orEmptyNodes (inSlots slots (List.map (Tuple.mapSecond (viewEntry model)) entries)) }


viewEntry : Model -> Entry -> List Slots.Slot -> Html Msg
viewEntry model entry slots =
    case entry of
        Stacked session sources ->
            viewSession model session sources slots

        Gone removal ->
            Removing.removedLine { name = removal.name, unsent = removal.unsent, refused = removal.refused }


{-| The path with the home folder it is under written as ~. A home folder of ""
or "/" leaves every path whole.
-}
fromHome : String -> String -> String
fromHome home path =
    let
        folder : String
        folder =
            if String.endsWith "/" home then
                String.dropRight 1 home

            else
                home
    in
    if folder == "" then
        path

    else if path == folder then
        "~"

    else if String.startsWith (folder ++ "/") path then
        "~" ++ String.dropLeft (String.length folder) path

    else
        path


viewSession : Model -> Session -> List ( Card, List Card ) -> List Slots.Slot -> Html Msg
viewSession model session sources slots =
    let
        shown : List Card
        shown =
            List.concatMap Tuple.second sources

        positions : Dict String Int
        positions =
            shown
                |> List.indexedMap (\index c -> ( c.id, index + 1 ))
                |> Dict.fromList

        viewGroup : ( Card, List Card ) -> List Slots.Slot -> StackView.Source Msg
        viewGroup ( first, members ) cardSlots =
            let
                above : Repeats.Above
                above =
                    Repeats.above { project = session.project, prefixes = model.board.prefixes }
                        first.source
                        (Maybe.withDefault "" (Dict.get first.source model.beadTitles.beadTitles))
                        first.briefingDoc
            in
            { name = first.source
            , title = Dict.get first.source model.beadTitles.beadTitles
            , briefing = first.briefingDoc
            , open = Set.member ( session.session, first.source ) model.threads.openBriefings
            , cards = orEmptyNodes (inSlots cardSlots (List.map (\c -> ( c.id, \_ -> viewCard model session above (Maybe.withDefault 0 (Dict.get c.id positions)) c )) members))
            }
    in
    (session.firstPrompt
        |> Maybe.map
            (\prompt ->
                StackView.startedStack
                    (LastMessages.firstPromptOf LastMessagesMsg model.openMessages session.session prompt)
                    session.scheduledFor
                    session.landing
                    session.landNote
            )
        |> Maybe.withDefault StackView.removableStack
    )
        (namingOn model { session = session.session, project = "" } (calledNow model session))
        (markOf model session)
        (Removing.removeOf RemovingMsg model.removing session)
        { session = session.session
        , activity =
            if List.any (\c -> model.threads.typing == Just c.id) shown then
                StackView.ActiveTyping

            else if List.any (\c -> model.threads.focused == Just c.id) shown then
                StackView.Active

            else if model.threads.focused == Nothing && List.any (\c -> startHere (shownThreads model) == Just c.id) shown then
                StackView.StartingHere

            else
                StackView.Inactive
        , sources = inSlots slots (List.map (\(( first, _ ) as group) -> ( groupKeyOf (shownThreads model) first, viewGroup group )) sources)
        , answered = List.length (List.filter (\c -> (drawnCard model c).status == Answered) session.cards)
        , total = List.length shown
        , sending = Maybe.map List.length (Sync.sending session.session model.sync)
        , refused = Refusals.why (Change.OnSend session.session) (Sync.refusals model.sync)
        , onSend = ThreadsMsg (Threads.SendPressed session.session)
        , links = sessionLinks model.board.prefixes session
        , onToggleBriefing = \source isOpen -> ThreadsMsg (Threads.BriefingToggled session.session source isOpen)
        , waiting = session.waiting
        , waitingOpen = Set.member session.session model.threads.openWaiting
        , onToggleWaiting = \isOpen -> ThreadsMsg (Threads.WaitingToggled session.session isOpen)
        }


{-| The heading of the session with that id; the id itself when the board does
not hold it or the page shows it removed.
-}
calledBy : Model -> String -> String
calledBy model id =
    if removalOf model id /= Nothing then
        id

    else
        model.board.sessions
            |> List.filter (\s -> s.session == id)
            |> List.head
            |> Maybe.map (calledNow model)
            |> Maybe.withDefault id


{-| The mark of a session that was replaced or, failing that, ended. Its
successor can be followed to when the page draws a stack for it.
-}
markOf : Model -> Session -> Maybe (StackView.Mark Msg)
markOf model session =
    case session.replacedBy of
        Just successor ->
            Just
                (StackView.ReplacedBy
                    { successor = calledBy model successor
                    , follow =
                        if hasStack (shownThreads model) successor then
                            Just (ThreadsMsg (Threads.SuccessorPressed successor))

                        else
                            Nothing
                    }
                )

        Nothing ->
            if session.ended then
                Just StackView.Ended

            else
                Nothing


viewCard : Model -> Session -> Repeats.Above -> Int -> Card -> Html Msg
viewCard model session above position card =
    -- Lazy, with arguments that stay the same values across keystrokes in
    -- another card, so typing redraws only the card typed in.
    let
        place : CardView.Place
        place =
            placeOf (shownThreads model) card

        inputs : String
        inputs =
            inputsOf above (Dict.get card.id model.threads.optionDetails) (Maybe.withDefault "" (Dict.get card.id model.threads.typed))

        -- The value the model holds, not a new one, so that lazy sees it as is.
        earlier : CardView.Earlier
        earlier =
            Maybe.withDefault CardView.EarlierShort (Dict.get card.id model.threads.earlier)

        seat : Int
        seat =
            seatOf position (HeldShift.shiftKey HeldShiftMsg model.touch model.heldShift card.id)
    in
    case ( Maybe.andThen (Dict.get card.id) model.pressed, Dict.get card.id model.marks ) of
        ( Nothing, Just mark ) ->
            lazyMarkedCardView session seat mark place inputs model.threads.open earlier model.board.prefixes

        ( Nothing, Nothing ) ->
            lazyCardView session seat card place inputs model.threads.open earlier model.board.prefixes

        -- Lazy as well, as a node of another kind would replace the pressed one.
        ( Just held, _ ) ->
            let
                mark : Marks.Mark
                mark =
                    { card = drawnCard model card
                    , unsent = held.note.unsent
                    , sending = held.note.sending
                    , locked = isLocked model card.id
                    , refused = held.note.refused
                    }
            in
            lazyMarkedCardView session seat mark place inputs model.threads.open earlier model.board.prefixes


{-| A card's position and what its box is told of Shift, as one Int: lazy takes
no more than eight arguments, and compares an Int by its value. fromSeat reads
it back.
-}
seatOf : Int -> Maybe (Controls.ShiftKey Msg) -> Int
seatOf position shift =
    position * 8 + (shift |> Maybe.map shiftCode |> Maybe.withDefault 0)


shiftCode : Controls.ShiftKey Msg -> Int
shiftCode key =
    4
        + (if key.pressed then
            1

           else
            0
          )
        + (if key.held then
            2

           else
            0
          )


{-| The position seatOf was given, and what its Shift key said; nothing on a
computer.
-}
fromSeat : Int -> ( Int, Maybe { pressed : Bool, held : Bool } )
fromSeat seat =
    let
        code : Int
        code =
            modBy 8 seat
    in
    ( seat // 8
    , if code < 4 then
        Nothing

      else
        Just { pressed = modBy 2 code == 1, held = code >= 6 }
    )


{-| What stands above a card, the option whose details it shows and what is
typed on it, as one String: lazy takes no more than eight arguments, and
compares a String by its value. fromInputs reads it back.
-}
inputsOf : Repeats.Above -> Maybe String -> String -> String
inputsOf above shownOption typed =
    String.fromInt (String.length above)
        ++ ":"
        ++ above
        ++ (case shownOption of
                Just option ->
                    String.fromInt (String.length option) ++ ":" ++ option ++ typed

                Nothing ->
                    ":" ++ typed
           )


fromInputs : String -> { above : Repeats.Above, shownOption : Maybe String, typed : String }
fromInputs inputs =
    let
        ( above, afterAbove ) =
            takeSized inputs

        ( shownOption, typed ) =
            takeSized afterAbove
    in
    { above = Maybe.withDefault Repeats.none above, shownOption = shownOption, typed = typed }


{-| Takes a part written as its length, ":" and the part off the front; Nothing
for one written with no length.
-}
takeSized : String -> ( Maybe String, String )
takeSized inputs =
    let
        size : String
        size =
            String.indexes ":" inputs
                |> List.head
                |> Maybe.map (\colon -> String.left colon inputs)
                |> Maybe.withDefault ""

        rest : String
        rest =
            String.dropLeft (String.length size + 1) inputs
    in
    case String.toInt size of
        Just length ->
            ( Just (String.left length rest), String.dropLeft length rest )

        Nothing ->
            ( Nothing, rest )


lazyCardView : Session -> Int -> Card -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Msg
lazyCardView =
    Html.Lazy.lazy8 (\session seat card place inputs open earlier prefixes -> cardView session seat card place inputs open earlier prefixes)


cardView : Session -> Int -> Card -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Msg
cardView session seat card place inputs open earlier prefixes =
    CardView.card (cardConfig session seat card place inputs open earlier prefixes)


lazyMarkedCardView : Session -> Int -> Marks.Mark -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Msg
lazyMarkedCardView =
    Html.Lazy.lazy8 (\session seat mark place inputs open earlier prefixes -> markedCardView session seat mark place inputs open earlier prefixes)


markedCardView : Session -> Int -> Marks.Mark -> CardView.Place -> String -> Set ( String, String ) -> CardView.Earlier -> List String -> Html Msg
markedCardView session seat mark place inputs open earlier prefixes =
    CardView.notedCard mark (cardConfig session seat mark.card place inputs open earlier prefixes)


cardConfig :
    Session
    -> Int
    -> Card
    -> CardView.Place
    -> String
    -> Set ( String, String )
    -> CardView.Earlier
    -> List String
    -> CardView.CardConfig Msg
cardConfig session seat card place inputs open earlier prefixes =
    let
        ( position, shift ) =
            fromSeat seat

        { above, shownOption, typed } =
            fromInputs inputs
    in
    { position = position
    , shift = Maybe.map (HeldShift.shiftKeyFor HeldShiftMsg card.id) shift
    , card = card
    , answer = answerOf card
    , place = place
    , details = \title -> Set.member ( card.id, title ) open
    , optionDetails = shownOption
    , onPick = \answer -> ThreadsMsg (Threads.AnswerPressed card.id answer)
    , onPark = ThreadsMsg (Threads.LaterPressed card.id)
    , onType = \text -> ThreadsMsg (Threads.TypedChanged card.id text)
    , onUse = ThreadsMsg (Threads.TypedUsed card.id)
    , onEnter = ThreadsMsg (Threads.TypedKeyed card.id)
    , onToggle = \title isOpen -> ThreadsMsg (Threads.DetailToggled card.id title isOpen)
    , onFocus = ThreadsMsg (Threads.CardFocused card.id)
    , onChip = ThreadsMsg (Threads.ChipPressed card.id)
    , onFieldFocus = ThreadsMsg (Threads.FieldFocused card.id)
    , onFieldBlur = ThreadsMsg (Threads.FieldBlurred card.id)
    , optionKeys = Keys.optionKeys
    , typed = typed
    , links = sessionLinks prefixes session
    , onPress = Decode.map PressMsg Press.pressDecoder
    , above = above
    , earlier =
        { content = earlier
        , onPress = ThreadsMsg (Threads.EarlierPressed card.id (card.follows |> Maybe.map .card |> Maybe.withDefault ""))
        }
    }
