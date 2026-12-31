module Page.CarryOut exposing (askForTest, carryOut, commandsOf, leaveReport, storeReports, testDueFor)

{-| What is done about each effect: what it does to the page, and the command it
becomes. It changes when a component can ask for something new, or when what is
done about an ask changes.
-}

import Connection.ConnectionRecord as ConnectionRecord
import Connection.Effect as Effect exposing (Effect(..))
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import File
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Ports as Ports
import Kit.Scroll as Scroll
import Page.Page exposing (Model, Msg(..))
import Page.SendingChanges as SendingChanges
import Sessions.StartForm as StartForm exposing (withForm)
import State.Changes.ShownSnapshot exposing (markCards, shownOn)
import State.Changes.Start as Start
import State.Changes.UnsentChanges as UnsentChanges
import State.Changes.UnsentPriorities as UnsentPriorities
import State.Changes.UnsentReports as UnsentReports
import Task
import Threads.Threads as Threads
import Time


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
            SendingChanges.withQueue model (UnsentChanges.add model.page model.board.running draft model.sync)

        Acted ->
            ( model, [] )

        FollowSlots ->
            ( { model | sync = UnsentChanges.followSlots model.sync }, [] )

        DropRefusedMessage change ->
            ( { model | sync = UnsentChanges.dropRefusedMessage change model.sync }, [] )

        LeaveSession session ->
            ( { model | threads = Threads.leaveSession session model.board model.threads }, [] )

        TakeBack ->
            case UnsentChanges.undo model.page model.board.undo (shownOn model) model.sync of
                Just ( _, taken ) ->
                    SendingChanges.withQueue model taken

                Nothing ->
                    ( model, [] )

        EndPress ->
            ( { model | pressed = Nothing }, [] )

        ScrollTo _ _ ->
            ( model, [ effect ] )

        SetPriority bead priority ->
            let
                ( priorities, next ) =
                    SendingChanges.choosePriority { model | priorities = UnsentPriorities.discardRestored model.priorities } bead priority
            in
            ( { model | priorities = priorities }, SendingChanges.asksFor (SendingChanges.priorityAsk model.page) next )

        StartOn selection ->
            let
                opened : Start.State
                opened =
                    Start.openOn selection model.start.form

                -- The answer has the form's mode, and a waiting plain start's
                -- project choices. A waiting start on beads takes neither.
                projects : List (Effect Msg)
                projects =
                    if model.start.form.wait /= Nothing && model.start.form.beads /= Nothing then
                        []

                    else
                        [ Effect.map StartFormMsg (StartForm.askProjects model.page) ]
            in
            ( { model | start = withForm opened model.start }, projects ++ [ StartForm.focusStartForm opened ] )

        StartWith ready ->
            let
                opened : Start.State
                opened =
                    Start.openWith ready model.start.form
            in
            -- A focused button would keep the first field from taking the focus.
            ( { model | start = withForm opened model.start }
            , [ Effect.map StartFormMsg (StartForm.askProjects model.page), Do (Ports.releaseFocus ()), StartForm.focusStartForm opened ]
            )

        SendStart pending ->
            ( model, [ StartForm.startAsk SendingChanges.attempt model.page pending ] )

        BacklogTaken seq ->
            ( { model | priorities = UnsentPriorities.read seq model.priorities }, [ Do (Ports.screenRead "backlog") ] )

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

        TimeReply ->
            ( model, [ effect ] )

        CheckEnded times failure ->
            ( { model | connectionRecord = Tuple.first (ConnectionRecord.checked times failure model.connectionRecord) }, [ effect ] )

        AskPush _ ->
            ( model, [ effect ] )

        Do _ ->
            ( model, [ effect ] )

        Run _ ->
            ( model, [ effect ] )


{-| The commands of the effects that carryOut left. The model is the one the
message acted on: the snapshot check goes on from its snapshot, and `CheckEnded`
finds the test due by adding the check to its connection record. The page
carryOut gave has the check on its record already, so handing that one in would
count the check twice.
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
                        Cmd.map SnapshotReadsMsg (SnapshotReads.sendCheck (SnapshotReads.nextBoardRequest model))

                    TimeReply ->
                        Task.perform (SnapshotReads.ReplyTimed >> SnapshotReadsMsg) Time.now

                    CheckEnded _ _ ->
                        askForTest (testDueFor model.connectionRecord effect)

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

                    AskPush asked ->
                        Ports.push asked

                    -- carryOut leaves none that changes the page.
                    _ ->
                        Cmd.none
            )
            effects
        )


{-| The run a test is due for once the check the effect tells of is on this
record.
-}
testDueFor : Maybe ConnectionRecord.Record -> Effect Msg -> Maybe Int
testDueFor held effect =
    case effect of
        CheckEnded times failure ->
            Tuple.second (ConnectionRecord.checked times failure held)

        _ ->
            Nothing


{-| Has the shell test the connection for the run a test is due for, if any.
-}
askForTest : Maybe Int -> Cmd msg
askForTest =
    Maybe.map Ports.testConnection >> Maybe.withDefault Cmd.none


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

        FollowSlots ->
            True

        TakeBack ->
            True

        _ ->
            False


{-| The page without the changes a report held, once the owner acts on the page it
restored; nothing when none of the effects is the owner's or there is nothing to
drop.
-}
leaveReport : List (Effect Msg) -> Model -> Maybe Model
leaveReport effects model =
    if List.any isOwners effects && UnsentChanges.discardRestored model.sync /= model.sync then
        Just (markCards { model | sync = UnsentChanges.discardRestored model.sync })

    else
        Nothing


{-| What a card's scroll gave back, as a message: a glide's measured offset.
-}
glideMeasured : Maybe { key : String, offset : Maybe Float } -> Msg
glideMeasured glide =
    case glide of
        Just { key, offset } ->
            ThreadsMsg (Threads.GlideMeasured key offset)

        Nothing ->
            NoOp


storeReports : List Encode.Value -> Cmd msg
storeReports operations =
    if List.isEmpty operations then
        Cmd.none

    else
        Ports.reportStore (Encode.list identity operations)


sendReport : { id : String, request : Requests.Upload, files : List UnsentReports.Attachment } -> (UnsentReports.Reply -> msg) -> Cmd msg
sendReport upload reply =
    case Decode.decodeValue (Decode.list File.decoder) (Encode.list .value upload.files) of
        Ok files ->
            Requests.uploadReport upload.request files reply

        Err _ ->
            Task.succeed (reply (UnsentReports.Refused "The stored files cannot be read"))
                |> Task.perform identity


sendReading : (Http.Response String -> Msg) -> Requests.Request -> Cmd Msg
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
