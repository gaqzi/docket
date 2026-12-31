module Page.Page exposing (Model, Msg(..), Report, Scroll, beadTitlesStep, encodeModel, messages, modelDecoder, pressContext, removingContext, renameContext, reportDecoder, reportResult, reportedPage, restoreReport, settleWorkTab, shownThreads, starting, tabContext, threadsContext, titlesContext, trendsContext, unsentWritesAtStart, withThreads, workContext)

{-| What the page holds, how it starts, how it is saved and how a saved page is
opened again, with `Msg`, what can happen to it, and what a component of it is
given.
-}

import Backlog.BacklogSection as BacklogSection
import Connection.Connection as Connection
import Connection.ConnectionRecord as ConnectionRecord
import Connection.Effect as Effect exposing (Effect)
import Connection.SnapshotReads as SnapshotReads
import Dict exposing (Dict)
import Feed.FeedSection as FeedSection
import Http
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.Flags exposing (Flags, startsFromStorage)
import Kit.HeldShift as HeldShift
import Kit.ReportStep as ReportStep
import Kit.SavedFields exposing (andMap)
import Page.BeadTitles as BeadTitles
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.TopBar as TopBar
import Reports.Reporter as Reporter
import Sessions.LastMessages as LastMessages
import Sessions.Removing as Removing
import Sessions.Rename as Rename
import Sessions.StartForm as StartForm
import State.Changes.Change as Change
import State.Changes.ChangedThreads as ChangedThreads
import State.Changes.SavedChanges as SavedChanges
import State.Changes.ShownSnapshot exposing (drawnBoard, markCards)
import State.Changes.Start as Start
import State.Changes.UnsentChanges as UnsentChanges
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Snapshot as Snapshot exposing (Snapshot)
import Threads.LostThread as LostThread
import Threads.Press as Press
import Threads.ShownThreads exposing (shownSources)
import Threads.Threads as Threads
import Trends.TrendsSection as TrendsSection
import Work.WorkSection as WorkSection


type alias Model =
    { page : String
    , screen : String
    , board : Snapshot
    , backlogSection : BacklogSection.State
    , trendsSection : TrendsSection.State
    , threads : Threads.State
    , workSection : WorkSection.State
    , renameBox : Rename.State -- the open rename box
    , boardTag : Maybe String
    , boardRestored : Bool
    , boardArrived : Bool -- a whole snapshot has been read, even an empty log's at seq 0
    , pressed : Press.State
    , history : List String -- the names of the last steps, newest first
    , restoring : Maybe String
    , notice : Maybe String
    , reporter : Reporter.State
    , modals : Modals.State
    , beadTitles : BeadTitles.State
    , openMessages : LastMessages.State -- a session and which of its messages is open
    , keyList : KeyList.State
    , sync : UnsentChanges.Queue
    , marks : Dict String ChangedThreads.Mark
    , priorities : UnsentPriorities.Queue
    , connection : Connection.State
    , push : TopBar.State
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


{-| What can happen to the page: a message for each component of it, and those
of the page itself.
-}
type Msg
    = Started
    | SnapshotReadsMsg SnapshotReads.Msg
    | ThreadsMsg Threads.Msg
    | RemovingMsg Removing.Msg
    | BacklogSectionMsg BacklogSection.Msg
    | TabOpened String
    | TrendsOpened TrendsSection.Address -- at what an address, a pick or a button names
    | LastMessagesMsg LastMessages.Msg
    | WorkSectionMsg WorkSection.Msg
    | WorkSessionPressed String String
    | FeedSectionMsg FeedSection.Msg
    | TrendsSectionMsg TrendsSection.Msg
    | RenameMsg Rename.Msg
    | ChangeReplied String Change.Reply
    | RetryTicked
    | ReporterMsg Reporter.Msg
    | HeldShiftMsg HeldShift.Msg
    | ReportLoaded (Result String Report)
    | ModalsMsg Modals.Msg
    | BeadTitlesMsg BeadTitles.Msg
    | KeyListMsg KeyList.Msg
    | EscapePressed
    | LostThreadMsg LostThread.Msg
    | PressMsg Press.Msg
    | TopBarMsg TopBar.Msg
    | SchedulerPressed Bool
    | ReloadPressed
    | StartFormMsg StartForm.Msg
    | ConnectionRecordMsg ConnectionRecord.Msg
    | NoOp


type alias Scroll =
    { x : Float
    , y : Float
    }


type alias Report =
    { messages : List String
    , scroll : Scroll
    , model : Maybe Model
    }


{-| The page as it starts, before anything is asked of docket.
-}
starting : Flags -> Model
starting flags =
    { page = flags.page
    , screen = flags.view
    , board = { seq = 0, home = "", prefixes = [], sessions = [], units = [], running = [], undo = Nothing, notifications = Nothing, schedulerOn = False, schedulerRuns = [], schedulerNext = Nothing, schedulerSlots = Nothing, feed = [], reports = [] }
    , backlogSection = BacklogSection.initial
    , trendsSection = TrendsSection.atAddress { project = flags.project, day = flags.day }
    , threads = Threads.initial
    , workSection = WorkSection.initial
    , renameBox = Rename.initial
    , boardTag = Nothing
    , boardRestored = False
    , boardArrived = False
    , pressed = Press.initial
    , history = []
    , restoring = flags.report
    , notice = Nothing
    , reporter = Reporter.initial
    , modals = Modals.initial
    , beadTitles = BeadTitles.initial
    , openMessages = LastMessages.initial
    , keyList = KeyList.initial
    , sync = SavedChanges.fromStorage (storedAtStart flags)
    , marks = Dict.empty
    , priorities = initialPriorities flags
    , connection = Connection.initial
    , push = TopBar.initial
    , pageBuild = flags.pageBuild
    , pageCommit = flags.pageCommit
    , newerPage = False
    , touch = flags.touch
    , heldShift = HeldShift.initial
    , start = StartForm.init (storedAtStart flags)
    , removing = Removing.initial
    , lost = LostThread.initial
    , connectionRecord = ConnectionRecord.connectionRecordAtStart flags
    }


{-| What the page takes from storage, on every section's page; restoring a
report triggers nothing, so it leaves storage alone.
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
initialPriorities : Flags -> UnsentPriorities.Queue
initialPriorities flags =
    if startsFromStorage flags then
        UnsentPriorities.fromStorage (Maybe.withDefault "" flags.unsent)

    else
        UnsentPriorities.empty


{-| The names of the steps the history keeps, oldest first.
-}
messages : Model -> List String
messages model =
    List.reverse model.history


{-| What the threads are given of the page.
-}
threadsContext : Model -> Threads.Context
threadsContext model =
    { page = model.page
    , screen = model.screen
    , board = model.board
    , boardArrived = model.boardArrived
    , sync = model.sync
    , marks = model.marks
    , renamingStack = Maybe.map .project model.renameBox == Just ""
    }


{-| The page with this done to its threads.
-}
withThreads : (Threads.Context -> Threads.State -> Threads.State) -> Model -> Model
withThreads change model =
    { model | threads = change (threadsContext model) model.threads }


{-| What the Work section is given of the page.
-}
workContext : Model -> WorkSection.Context
workContext model =
    { board = model.board, drawn = drawnBoard model, sync = model.sync, renaming = Maybe.map .project model.renameBox }


{-| Brings the Work section's boxes and seats up to what the page now shows.
-}
settleWorkTab : Model -> Model
settleWorkTab model =
    { model | workSection = WorkSection.settleWork (workContext model) model.workSection }


{-| What the session's Work line calls it, the session being a parameter here so
that the context, which draws the snapshot, is built only when a name is asked
for.
-}
workLineName : Model -> String -> Maybe String
workLineName model session =
    WorkSection.workLabel (workContext model) model.workSection session


{-| What removing is given of the page.
-}
removingContext : Model -> Removing.Context
removingContext model =
    { board = model.board, sync = model.sync, marks = model.marks, screen = model.screen, workLabel = workLineName model }


{-| The threads as the page shows them, with the press under way.
-}
shownThreads : Model -> Threads.Shown Press.State
shownThreads model =
    Threads.shown (threadsContext model) model.threads model.pressed


{-| What a press is given of the page.
-}
pressContext : Model -> Press.Context
pressContext model =
    { board = model.board
    , sync = model.sync
    , marks = model.marks
    , order = model.threads.order
    , focused = model.threads.focused
    , typing = model.threads.typing
    , typed = model.threads.typed
    , unsettled = UnsentChanges.unsettled model.sync
    }


{-| What renaming is given of the page.
-}
renameContext : Model -> Rename.Context
renameContext model =
    { board = model.board, sync = model.sync, workLabel = workLineName model }


trendsContext : Model -> TrendsSection.Context
trendsContext model =
    { page = model.page, restoring = model.restoring /= Nothing, shown = model.screen == "trends" }


tabContext : Model -> BacklogSection.Context
tabContext model =
    { page = model.page, restoring = model.restoring /= Nothing, priorities = model.priorities }


titlesContext : Model -> BeadTitles.Context
titlesContext model =
    { page = model.page, prefixes = model.board.prefixes, sources = shownSources (shownThreads model) }


{-| Hands the bead titles one of their steps.
-}
beadTitlesStep : (BeadTitles.State -> ( BeadTitles.State, List (Effect BeadTitles.Msg) )) -> Model -> ( Model, List (Effect Msg) )
beadTitlesStep change model =
    let
        ( titles, effects ) =
            change model.beadTitles
    in
    ( { model | beadTitles = titles }, List.map (Effect.map BeadTitlesMsg) effects )


{-| The model with the saved question, read against its drawn snapshot.
-}
withQuestion : Maybe (Snapshot -> Removing.Removing) -> Model -> Model
withQuestion saved model =
    { model | removing = Removing.withSavedQuestion saved (removingContext model) }


{-| The page a report saved, its screen with it, kept on this page's id and the
state the model does not encode (the bead requests made and in flight), listing
the steps the report names.
-}
restoreReport : Model -> List String -> Model -> Model
restoreReport saved names model =
    { saved
        | page = model.page
        , sync = UnsentChanges.restored model.sync saved.sync
        , priorities = UnsentPriorities.restored model.priorities saved.priorities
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


{-| What the report carries: the model, the names of the last steps, and the scroll.
-}
wholePage : List String -> Model -> Scroll -> Encode.Value
wholePage kept model scroll =
    pageObject model (encodeModel model) kept scroll


{-| The page with the cards of each snapshot docket served with an ETag named by
reference.
-}
referencePage : List String -> Model -> Scroll -> Encode.Value
referencePage kept model scroll =
    pageObject model (encodeReferenceModel model) kept scroll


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
            { model | reporter = reporter, start = StartForm.forReport model.start }
    in
    { page = Encode.encode 0 (wholePage kept filed scroll)
    , refPage = Encode.encode 0 (referencePage kept filed scroll)
    }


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


encodeScroll : Scroll -> Encode.Value
encodeScroll scroll =
    Encode.object [ ( "x", Encode.float scroll.x ), ( "y", Encode.float scroll.y ) ]


{-| The page's model without the open report box, the message history or the
bead requests in flight.
-}
encodeModel : Model -> Encode.Value
encodeModel model =
    encodeModelWithBoard [ ( "board", Snapshot.encode model.board ) ] model


{-| The model with its snapshot's cards named by reference and the ETag that
says which snapshot they are of. The model as encodeModel writes it without an
ETag, or while its snapshot is one restored from a report: those cards were not
served with the live docket's ETag.
-}
encodeReferenceModel : Model -> Encode.Value
encodeReferenceModel model =
    case ( model.boardTag, model.boardRestored ) of
        ( Just tag, False ) ->
            encodeModelWithBoard [ ( "boardTag", Encode.string tag ), ( "board", Snapshot.encodeByRef model.board ) ] model

        _ ->
            encodeModel model


encodeModelWithBoard : List ( String, Encode.Value ) -> Model -> Encode.Value
encodeModelWithBoard board model =
    Encode.object
        (( "page", Encode.string model.page )
            :: board
            ++ Threads.encode model.threads
            ++ Modals.encode model.modals
            ++ KeyList.encode model.keyList
            ++ Reporter.encodeReports model.reporter
            ++ Press.encodePressed model.pressed
            ++ WorkSection.encode (workContext model) model.workSection
            ++ LastMessages.encodeOpenMessages model.openMessages
            ++ BeadTitles.encode model.beadTitles
            ++ encodeSync model.sync
            ++ encodePriorities model.priorities
            ++ encodeConnection model.connection
            ++ TopBar.encodePush model.push
            ++ HeldShift.encode model.heldShift
            ++ encodeScreen model.screen
            ++ BacklogSection.encode model.backlogSection
            ++ TrendsSection.encode model.trendsSection
            ++ encodeBoardArrived model.board.seq model.boardArrived
            ++ StartForm.encode model.start
            ++ Removing.encodeRemoving model.removing
            ++ LostThread.encodeLost model.lost
            ++ Rename.encodeRenameBox model.renameBox
        )


{-| That an empty log's snapshot has been read. A seq above 0 says by itself
that a snapshot has been, so nothing else is written, as by a page saved before
the flag.
-}
encodeBoardArrived : Int -> Bool -> List ( String, Encode.Value )
encodeBoardArrived seq arrived =
    if arrived && seq == 0 then
        [ ( "boardArrived", Encode.bool True ) ]

    else
        []


{-| The screen, unless it is the Threads section's, which a page saved without
one is.
-}
encodeScreen : String -> List ( String, Encode.Value )
encodeScreen screen =
    if screen == "board" then
        []

    else
        [ ( "screen", Encode.string screen ) ]


{-| The queue; nothing when it holds nothing, as a page saved before it.
-}
encodeSync : UnsentChanges.Queue -> List ( String, Encode.Value )
encodeSync queue =
    SavedChanges.encode queue
        |> Maybe.map (\value -> [ ( "sync", value ) ])
        |> Maybe.withDefault []


{-| The queue of priorities; nothing when it holds nothing, as a page saved
before it.
-}
encodePriorities : UnsentPriorities.Queue -> List ( String, Encode.Value )
encodePriorities queue =
    UnsentPriorities.encode queue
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
one saved before the backlog is on the Threads section.
-}
modelDecoder : Decoder Model
modelDecoder =
    Decode.succeed
        (\page board threads workSection modals keyList beadTitles queue connection reporter pressed push heldShift screen backlogSection boardArrived priorities start removing openMessages lost renameBox trendsSection ->
            settleWorkTab <|
                withThreads Threads.updateSeats <|
                    withThreads Threads.orderDrawn <|
                        withQuestion removing <|
                            markCards
                                { page = page
                                , screen = screen
                                , board = board
                                , backlogSection = backlogSection
                                , trendsSection = trendsSection
                                , threads = threads
                                , workSection = workSection
                                , renameBox = renameBox
                                , boardTag = Nothing
                                , boardRestored = False
                                , boardArrived = boardArrived || board.seq > 0
                                , pressed = pressed
                                , history = []
                                , restoring = Nothing
                                , notice = Nothing
                                , reporter = reporter
                                , modals = modals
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
        |> andMap (Decode.field "board" Snapshot.decoder)
        |> andMap Threads.decoder
        |> andMap WorkSection.decoder
        |> andMap Modals.decoder
        |> andMap KeyList.decoder
        |> andMap BeadTitles.decoder
        |> andMap (Decode.oneOf [ Decode.field "sync" UnsentChanges.decoder, Decode.succeed UnsentChanges.empty ])
        |> andMap (Decode.oneOf [ Decode.field "connection" Connection.decoder, Decode.succeed Connection.initial ])
        |> andMap Reporter.decoder
        |> andMap Press.decoder
        |> andMap TopBar.decoder
        |> andMap HeldShift.decoder
        |> andMap (Decode.oneOf [ Decode.field "screen" Decode.string, Decode.succeed "board" ])
        |> andMap BacklogSection.decoder
        |> andMap (Decode.oneOf [ Decode.field "boardArrived" Decode.bool, Decode.succeed False ])
        |> andMap (Decode.oneOf [ Decode.field "priorities" UnsentPriorities.decoder, Decode.succeed UnsentPriorities.empty ])
        |> andMap StartForm.decoder
        |> andMap Removing.savedRemovingDecoder
        |> andMap LastMessages.decoder
        |> andMap LostThread.decoder
        |> andMap Rename.decoder
        |> andMap TrendsSection.decoder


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


reportResult : String -> Http.Response String -> Result String Report
reportResult id response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString reportDecoder body
                |> Result.mapError (\e -> "Report " ++ id ++ " is not valid: " ++ SnapshotReads.decodeErrorText e)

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
