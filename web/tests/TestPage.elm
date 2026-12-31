module TestPage exposing (apply, asksReplyTime, boardChanged, boardChangedWith, boardLoaded, boardLoadedWith, boardResponse, cardToScroll, change, changeReplied, connection, connectionTestedMsg, dismissMessages, filedPage, flags, focusedThread, fresh, keyDown, keyUp, messages, onBox, openedDetails, outsideClicksHeard, pageEventSeenMsg, phone, placeOf, pressesHeard, pushFor, pushReportedMsg, removals, removeStack, replyFailed, replyLanded, replyRefused, reportStoreFor, reportStoredMsg, reportUploadFor, sameRequests, scrollsOf, sendMessage, stackToScroll, stepName, storageWrite, switchRefusal, switchScheduler, update, viewing)

{-| What the page's tests take from Main and Page: opening the page, applying messages,
docket's replies, storage and requests.
-}

import Connection.Effect as Effect
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Expect
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Flags as Flags
import Kit.ReportStep as ReportStep
import Kit.Scroll as Scroll
import Main
import Page.Page as Page
import Page.PageView as PageView
import Reports.Reporter as Reporter
import State.Changes.Change as Change
import State.Changes.Refusals as Refusals
import State.Changes.RemovedSessions as RemovedSessions
import State.Changes.SessionMessages as SessionMessages
import State.Changes.UnsentChanges as UnsentChanges
import State.Snapshot as Snapshot
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (id)
import Threads.CardView as CardView
import Threads.Press as Press
import Threads.ShownThreads as ShownThreads


{-| The thread the owner is on.
-}
focusedThread : Page.Model -> Maybe String
focusedThread page =
    Maybe.andThen ShownThreads.threadOf page.threads.focused


{-| What the shell says of the connection record at a page's start: nothing
kept, and a page from docket through its worker.
-}
connection : { kept : Maybe String, at : Int, how : String, served : String }
connection =
    { kept = Nothing, at = 1798207140000, how = "navigate", served = "worker" }


{-| What the page is started with when nothing differs.
-}
flags : Flags.Flags
flags =
    { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, project = Nothing, day = Nothing, view = "board", unsent = Nothing, touch = False, connection = connection }


fresh : Page.Model
fresh =
    Main.init flags |> Tuple.first


{-| The page as fresh, open on a phone.
-}
phone : Page.Model
phone =
    Main.init { flags | touch = True } |> Tuple.first


update : Page.Msg -> Page.Model -> Page.Model
update msg model =
    Main.update msg model |> Tuple.first


apply : List Page.Msg -> Page.Model -> Page.Model
apply msgs model =
    List.foldl update model msgs


{-| The name a report lists for the message, sent to the page as fresh.
-}
stepName : Page.Msg -> String
stepName msg =
    ReportStep.name (Main.reportStep fresh msg)


{-| Whether the page listens for clicks outside the bead.
-}
outsideClicksHeard : Page.Model -> Bool
outsideClicksHeard model =
    Main.beadClicksHeard model


{-| Where the owner's attention is on the card, as the page draws it.
-}
placeOf : Page.Model -> Snapshot.Card -> CardView.Place
placeOf model card =
    ShownThreads.placeOf (Page.shownThreads model) card


{-| Which mouse events the page listens for.
-}
pressesHeard : Page.Model -> { start : Bool, release : Bool }
pressesHeard model =
    Press.pressesHeard (Page.pressContext model) model.pressed


viewing : Page.Model -> Query.Single Page.Msg
viewing model =
    PageView.view model |> Query.fromHtml


{-| What the page makes of a snapshot reply.
-}
boardResponse : Http.Response String -> Page.Msg
boardResponse =
    SnapshotReads.boardResponse >> Page.SnapshotReadsMsg


boardLoadedWith : Maybe String -> Result Http.Error Snapshot.Snapshot -> Page.Msg
boardLoadedWith tag result =
    Page.SnapshotReadsMsg (SnapshotReads.BoardLoaded tag result)


{-| A first read of this snapshot, without a tag.
-}
boardLoaded : Snapshot.Snapshot -> Page.Msg
boardLoaded board =
    boardLoadedWith Nothing (Ok board)


boardChangedWith : Maybe String -> Snapshot.Snapshot -> Page.Msg
boardChangedWith tag board =
    Page.SnapshotReadsMsg (SnapshotReads.BoardChanged tag board)


{-| A change to this snapshot, without a tag.
-}
boardChanged : Snapshot.Snapshot -> Page.Msg
boardChanged board =
    boardChangedWith Nothing board


changeReplied : String -> Change.Reply -> Page.Msg
changeReplied changeId reply =
    Page.ChangeReplied changeId reply


replyLanded : String -> Int -> Page.Msg
replyLanded changeId seq =
    changeReplied changeId (Change.Landed seq)


replyRefused : String -> String -> Page.Msg
replyRefused changeId why =
    changeReplied changeId (Change.Refused why)


replyFailed : String -> Page.Msg
replyFailed changeId =
    changeReplied changeId Change.Failed


{-| Whether the message has this page read the clock for its reply.
-}
asksReplyTime : Page.Model -> Page.Msg -> Bool
asksReplyTime model msg =
    Main.effectsOf model msg
        |> List.any
            (\effect ->
                case effect of
                    Effect.TimeReply ->
                        True

                    _ ->
                        False
            )


{-| The card the message has the page scroll to and how.
-}
cardToScroll : Page.Msg -> Page.Model -> Maybe ( String, Scroll.Motion )
cardToScroll msg before =
    scrollsOf msg before
        |> List.filterMap
            (\( target, motion ) ->
                case target of
                    Scroll.Card card _ ->
                        Just ( card, motion )

                    Scroll.Briefing _ ->
                        Nothing

                    Scroll.Element _ ->
                        Nothing
            )
        |> List.head


{-| The element ids of the details of a card that the message opened and has the
page scroll to.
-}
openedDetails : Page.Msg -> Page.Model -> List String
openedDetails msg before =
    scrollsOf msg before
        |> List.concatMap
            (\( target, _ ) ->
                case target of
                    Scroll.Card _ details ->
                        details

                    Scroll.Briefing _ ->
                        []

                    Scroll.Element _ ->
                        []
            )


{-| The id of the stack or Work line the message has the page as fresh scroll to
and how.
-}
stackToScroll : Page.Msg -> Maybe ( String, Scroll.Motion )
stackToScroll msg =
    scrollsOf msg fresh
        |> List.filterMap
            (\( target, motion ) ->
                case target of
                    Scroll.Element element ->
                        Just ( element, motion )

                    Scroll.Card _ _ ->
                        Nothing

                    Scroll.Briefing _ ->
                        Nothing
            )
        |> List.head


{-| Where the message has the page scroll to and how, in order.
-}
scrollsOf : Page.Msg -> Page.Model -> List ( Scroll.Target, Scroll.Motion )
scrollsOf msg before =
    Main.effectsOf before msg
        |> List.filterMap
            (\effect ->
                case effect of
                    Effect.ScrollTo target motion ->
                        Just ( target, motion )

                    _ ->
                        Nothing
            )


{-| The queue with a change of the action on the card, which showed this before
it, and the change to send now.
-}
change : String -> String -> Change.Action -> Change.Shown -> UnsentChanges.Queue -> ( UnsentChanges.Queue, Maybe Change.Change )
change page card action current =
    UnsentChanges.add page [] { card = card, action = action, shown = current }


sendMessage : String -> { session : String, name : String, project : String, text : String } -> UnsentChanges.Queue -> ( UnsentChanges.Queue, Maybe Change.Change )
sendMessage page message =
    UnsentChanges.add page [] (Change.draft (Change.Message message))


dismissMessages : String -> String -> UnsentChanges.Queue -> ( UnsentChanges.Queue, Maybe Change.Change )
dismissMessages page session =
    UnsentChanges.add page [] (Change.draft (Change.Dismiss { session = session }))


removeStack : String -> List Snapshot.Running -> { session : String, name : String, project : String, cards : List String, onWork : Bool } -> UnsentChanges.Queue -> ( UnsentChanges.Queue, Maybe Change.Change )
removeStack page running removed =
    UnsentChanges.add page running (Change.draft (Change.Remove removed))


switchScheduler : String -> Bool -> UnsentChanges.Queue -> ( UnsentChanges.Queue, Maybe Change.Change )
switchScheduler page on =
    UnsentChanges.add page [] (Change.draft (Change.SwitchScheduler { on = on }))


{-| Why docket refused the scheduler's switch.
-}
switchRefusal : UnsentChanges.Queue -> Maybe String
switchRefusal queue =
    Refusals.why Change.OnScheduler (UnsentChanges.refusals queue)


{-| The messages not picked up of the queue over this snapshot.
-}
messages : Snapshot.Snapshot -> UnsentChanges.Queue -> List SessionMessages.SessionMessage
messages board queue =
    SessionMessages.messages board (UnsentChanges.contents queue)


{-| The stacks the queue shows as removed on this snapshot.
-}
removals : Snapshot.Snapshot -> UnsentChanges.Queue -> List RemovedSessions.RemovedSession
removals board queue =
    RemovedSessions.removals board (UnsentChanges.contents queue)


{-| The message the drawn page's box sends for an event, an error when it sends
none.
-}
onBox : String -> ( String, Encode.Value ) -> Page.Model -> Result String Page.Msg
onBox box event model =
    viewing model
        |> Query.find [ id box ]
        |> Event.simulate event
        |> Event.toResult


keyDown : String -> Bool -> ( String, Encode.Value )
keyDown key shift =
    Event.custom "keydown" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool shift ) ])


keyUp : String -> ( String, Encode.Value )
keyUp key =
    Event.custom "keyup" (Encode.object [ ( "key", Encode.string key ), ( "shiftKey", Encode.bool False ) ])


{-| The page in the record that filing a report from this model would store, null
when none is stored. The report box is given a text so that there is a report to
file; the page does not carry the box.
-}
filedPage : Page.Scroll -> Page.Model -> Encode.Value
filedPage scroll model =
    let
        box : Maybe Reporter.Reporter
        box =
            (update (Page.ReporterMsg Reporter.ReportOpened) model).reporter.reporter
                |> Maybe.map (\reporter -> { reporter | text = "filed" })

        held : Reporter.State
        held =
            model.reporter
    in
    reportStoreFor { model | reporter = { held | reporter = box } } (Page.ReporterMsg (Reporter.ReportScrolled scroll))
        |> List.head
        |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "page" ] Decode.string) >> Result.toMaybe)
        |> Maybe.andThen (Decode.decodeString Decode.value >> Result.toMaybe)
        |> Maybe.withDefault Encode.null


{-| The operations on the stored reports the message makes, in order.
-}
reportStoreFor : Page.Model -> Page.Msg -> List Encode.Value
reportStoreFor model msg =
    Main.effectsOf model msg
        |> List.concatMap
            (\effect ->
                case effect of
                    Effect.StoreReports operations ->
                        operations

                    _ ->
                        []
            )


{-| The upload the message makes, if any.
-}
reportUploadFor : Page.Model -> Page.Msg -> Maybe Requests.Upload
reportUploadFor model msg =
    Main.effectsOf model msg
        |> List.filterMap
            (\effect ->
                case effect of
                    Effect.Upload upload _ ->
                        Just upload.request

                    _ ->
                        Nothing
            )
        |> List.head


{-| What the page makes of storage's answer about the reports.
-}
reportStoredMsg : Decode.Value -> Page.Msg
reportStoredMsg =
    Main.storageMsg


{-| What a message has the page ask the shell of web push, if anything.
-}
pushFor : Page.Model -> Page.Msg -> Maybe Encode.Value
pushFor model msg =
    Main.effectsOf model msg
        |> List.filterMap
            (\effect ->
                case effect of
                    Effect.AskPush asked ->
                        Just asked

                    _ ->
                        Nothing
            )
        |> List.head


{-| What the page makes of the shell's report of web push.
-}
pushReportedMsg : Decode.Value -> Page.Msg
pushReportedMsg =
    Main.pushHeardMsg


{-| What the page makes of the shell's word of a test of the connection.
-}
connectionTestedMsg : Decode.Value -> Page.Msg
connectionTestedMsg =
    Main.connectionHeardMsg


{-| What the page makes of the shell's word of being hidden, shown or reloaded.
-}
pageEventSeenMsg : Decode.Value -> Page.Msg
pageEventSeenMsg =
    Main.pageEventHeardMsg


{-| Storage after one write, done as the page's shell does it.
-}
storageWrite : Encode.Value -> List Encode.Value -> List Encode.Value
storageWrite value held =
    let
        same : String -> Encode.Value -> Bool
        same id entry =
            idOf entry == id
    in
    case
        ( Decode.decodeValue (Decode.field "add" Decode.value) value
        , Decode.decodeValue (Decode.field "replace" Decode.value) value
        , Decode.decodeValue (Decode.field "remove" Decode.string) value
        )
    of
        ( Ok added, _, _ ) ->
            held ++ [ added ]

        ( _, Ok replacement, _ ) ->
            List.map
                (\entry ->
                    if same (idOf replacement) entry then
                        replacement

                    else
                        entry
                )
                held

        ( _, _, Ok id ) ->
            List.filter (not << same id) held

        _ ->
            held


idOf : Encode.Value -> String
idOf =
    Decode.decodeValue (Decode.field "id" Decode.string) >> Result.withDefault ""


{-| The requests with each body as its text, as == takes {} for any JSON object.
-}
sameRequests : List Requests.Request -> List Requests.Request -> Expect.Expectation
sameRequests want got =
    let
        spelled : Requests.Request -> ( String, String, ( List ( String, String ), Maybe String, Maybe Float ) )
        spelled request =
            ( request.method, request.url, ( request.headers, Maybe.map (Encode.encode 0) request.body, request.timeout ) )
    in
    List.map spelled got
        |> Expect.equal (List.map spelled want)
