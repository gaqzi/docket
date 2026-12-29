module Connection.SnapshotReads exposing (Came(..), Context, Msg(..), State, boardResponse, decodeErrorText, nextBoardRequest, pollInterval, reportStep, sendCheck, update)

{-| Asking for the snapshot and taking its replies: the messages of a read, what
they do to the fields of the page they name, and what a reply brought, which
the page's other components are then brought up to. It puts no new snapshot in
place.
-}

import Browser.Events
import Connection.Connection as Connection
import Connection.ConnectionRecord as ConnectionRecord
import Connection.Effect exposing (Effect(..))
import Connection.Requests as Requests
import Dict
import Http
import Json.Decode as Decode exposing (Decoder)
import Kit.Ports as Ports
import Kit.ReportStep as ReportStep
import State.Snapshot as Snapshot exposing (Snapshot)
import Task
import Time


type Msg
    = BoardLoaded (Maybe String) (Result Http.Error Snapshot)
    | BoardChanged (Maybe String) Snapshot
    | BoardUnchanged
    | PageServed String Msg
    | Tick
    | ClockRead Int
    | ReplyTimed Time.Posix
    | CheckTimed { sent : Time.Posix, ended : Time.Posix } Msg
    | VisibilityChanged Browser.Events.Visibility


{-| What the reads take from the page and do not own: the build this page is of,
and whether it is restoring a report.
-}
type alias Context =
    { pageBuild : String
    , restoring : Bool
    }


{-| The fields of the page the reads work on. They write all but the snapshot,
and its tag only for a whole snapshot equal to the one held.
-}
type alias State page =
    { page
        | board : Snapshot
        , boardTag : Maybe String
        , boardRestored : Bool
        , boardArrived : Bool
        , connection : Connection.State
        , newerPage : Bool
    }


{-| What a message brought: no reply with a snapshot; nothing new, after a
failed read or changes older than the snapshot held; a whole snapshot equal to
the one held, after the first to arrive; the first or another whole snapshot,
maybe of another log; or changes, with the snapshot they make.
-}
type Came
    = NoBoard
    | NothingNew
    | SameBoard
    | Whole { board : Snapshot, tag : Maybe String, otherLog : Bool }
    | Merged { changes : Snapshot, board : Snapshot, tag : Maybe String }


{-| The snapshot poll's interval in milliseconds. At most 1.5 s, so a new ask
shows within 3 seconds (story 11).
-}
pollInterval : Float
pollInterval =
    1500


update : Context -> Msg -> State page -> ( State page, List (Effect Msg), Came )
update context msg page =
    case msg of
        CheckTimed times reply ->
            let
                ( read, effects, came ) =
                    handle context reply page
            in
            ( read, effects ++ [ CheckEnded times (failedCheck reply) ], came )

        _ ->
            handle context msg page


{-| `update` but for what the timing of a check adds.
-}
handle : Context -> Msg -> State page -> ( State page, List (Effect Msg), Came )
handle context msg page =
    case msg of
        BoardLoaded _ (Ok _) ->
            withEffects [ Do (Ports.screenRead "board"), TimeReply ] (takeReply msg page)

        BoardLoaded _ (Err _) ->
            withEffects [] (takeReply msg page)

        BoardChanged _ _ ->
            withEffects [ Do (Ports.screenRead "board"), TimeReply ] (takeReply msg page)

        BoardUnchanged ->
            ( { page | connection = Connection.success page.connection }, [ TimeReply ], NoBoard )

        PageServed id reply ->
            handle context reply { page | newerPage = id /= context.pageBuild }

        Tick ->
            ( page, boardCheck context, NoBoard )

        ClockRead offset ->
            ( { page | connection = Connection.clockRead offset page.connection }, [], NoBoard )

        ReplyTimed time ->
            ( { page | connection = Connection.replyTimed time page.connection }, [], NoBoard )

        -- A check's reply holds no other timed one.
        CheckTimed _ reply ->
            handle context reply page

        VisibilityChanged Browser.Events.Visible ->
            ( page, boardCheck context, NoBoard )

        VisibilityChanged Browser.Events.Hidden ->
            ( page, [], NoBoard )


{-| A reply taken in, with what it asks to be done.
-}
withEffects : List (Effect Msg) -> ( State page, Came ) -> ( State page, List (Effect Msg), Came )
withEffects effects ( page, came ) =
    ( page, effects, came )


{-| How a report lists the message. A reply wrapped with what was read off it is
listed as the reply.
-}
reportStep : Msg -> ReportStep.Step
reportStep msg =
    case msg of
        BoardLoaded _ _ ->
            ReportStep.Listed "BoardLoaded"

        BoardChanged _ _ ->
            ReportStep.Listed "BoardChanged"

        BoardUnchanged ->
            ReportStep.Unlisted "BoardUnchanged"

        PageServed _ reply ->
            reportStep reply

        Tick ->
            ReportStep.Unlisted "Tick"

        ClockRead _ ->
            ReportStep.Listed "ClockRead"

        ReplyTimed _ ->
            ReportStep.Unlisted "ReplyTimed"

        CheckTimed _ reply ->
            reportStep reply

        VisibilityChanged _ ->
            ReportStep.Unlisted "VisibilityChanged"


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


{-| A changes reply below the snapshot's seq was overtaken by a later one.
-}
isStale : Snapshot -> Snapshot -> Bool
isStale changes board =
    changes.seq < board.seq


{-| Both replies carried a tag, and the tags are not the same.
-}
tagsDiffer : Maybe String -> Maybe String -> Bool
tagsDiffer held new =
    Maybe.map2 (/=) held new == Just True


{-| What a snapshot reply changes of the fields the reads write, and what it
brought for the rest of the page.
-}
takeReply : Msg -> State page -> ( State page, Came )
takeReply msg page =
    case msg of
        BoardLoaded tag (Ok board) ->
            let
                held : State page
                held =
                    { page | boardArrived = True, connection = Connection.success page.connection }
            in
            -- A whole snapshot at the page's seq can still be another log's, which
            -- its tag shows. The first to arrive is taken whole, so that the page
            -- lays it out even when it equals the one the page starts with.
            if page.boardArrived && board.seq == page.board.seq && board.home == page.board.home && board.units == page.board.units && board.running == page.board.running && board.prefixes == page.board.prefixes && board.notifications == page.board.notifications && board.schedulerOn == page.board.schedulerOn && board.schedulerRuns == page.board.schedulerRuns && board.schedulerNext == page.board.schedulerNext && board.schedulerSlots == page.board.schedulerSlots && board.feed == page.board.feed && board.reports == page.board.reports && not (tagsDiffer page.boardTag tag) then
                ( { held | boardTag = tag }, SameBoard )

            else
                let
                    otherLog : Bool
                    otherLog =
                        board.seq < page.board.seq || (board.seq == page.board.seq && tagsDiffer page.boardTag tag)
                in
                ( { held | boardRestored = False }, Whole { board = board, tag = tag, otherLog = otherLog } )

        BoardLoaded _ (Err error) ->
            ( { page | connection = Connection.failure error page.connection }, NothingNew )

        BoardChanged tag changes ->
            let
                replied : State page
                replied =
                    { page | connection = Connection.success page.connection }
            in
            if isStale changes page.board then
                ( replied, NothingNew )

            else
                ( replied, Merged { changes = changes, board = Snapshot.merge changes page.board, tag = tag } )

        _ ->
            ( page, NoBoard )


{-| The page's check for news of the snapshot, which a page restoring a report
does not make.
-}
boardCheck : Context -> List (Effect msg)
boardCheck context =
    if context.restoring then
        []

    else
        [ CheckBoard ]


{-| Asks for the changes since the snapshot the page holds, or for the snapshot.
-}
nextBoardRequest : { model | page : String, board : Snapshot, boardTag : Maybe String } -> Requests.Request
nextBoardRequest model =
    Requests.boardRequest model.page model.board.seq model.boardTag


{-| Sends a check of the snapshot, timed by the clock just before and after it.
-}
sendCheck : Requests.Request -> Cmd Msg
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


{-| Reads a snapshot reply: a 304 is BoardUnchanged, a 200 the whole
snapshot (BoardLoaded) or the changes to it (BoardChanged), as the reply marks
itself, with the ETag it came with (header names are lowercased by elm/http). A
200 or 304 that names the page served comes wrapped in PageServed.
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


{-| The message a snapshot reply makes once given its tag.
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
        Snapshot.decoder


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
