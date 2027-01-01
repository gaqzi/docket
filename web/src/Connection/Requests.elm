module Connection.Requests exposing (Request, TrendsFailure(..), Upload, answerRequest, backlogRequest, backlogResult, beadRequest, beadResult, boardRequest, changeRequest, changeResult, closeRequest, earlierCardRequest, earlierCardResult, fileRequest, fileResult, filedResult, laterRequest, messageRequest, priorityRequest, projectsRequest, projectsResult, removeRequest, reportFetchRequest, reportUpload, sendRequest, startRequest, trendsQuery, trendsRequest, trendsResult, undoRequest, uploadReport)

{-| The requests the page sends docket, and how the replies are read, except a
snapshot's and a report's.
-}

import Dict
import File exposing (File)
import Http
import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode
import Kit.RichText as RichText
import State.Changes.Change as Change exposing (Change)
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog exposing (Backlog)
import State.Snapshot.Bead as Bead exposing (Bead)
import State.Snapshot.FileContent exposing (FileContent(..))
import State.Snapshot.Push as Push
import Url


type alias Request =
    { method : String
    , url : String
    , headers : List ( String, String )
    , body : Maybe Encode.Value
    , timeout : Maybe Float
    }


answerRequest : String -> String -> String -> String -> Request
answerRequest page changeId card answer =
    postRequest page changeId ("/api/threads/" ++ Url.percentEncode card ++ "/answer") (Just (Encode.object [ ( "answer", Encode.string answer ) ]))


laterRequest : String -> String -> String -> Request
laterRequest page changeId card =
    postRequest page changeId ("/api/threads/" ++ Url.percentEncode card ++ "/park") Nothing


undoRequest : String -> String -> String -> Request
undoRequest page changeId card =
    postRequest page changeId "/api/undo" (Just (Encode.object [ ( "card", Encode.string card ) ]))


{-| Sets the priority of a bead of the project.
-}
priorityRequest : String -> String -> Backlog.Ref -> Int -> Request
priorityRequest page changeId bead priority =
    postRequest page changeId ("/api/beads/" ++ Url.percentEncode bead.id ++ "/priority?project=" ++ Url.percentEncode bead.project) (Just (Encode.object [ ( "priority", Encode.int priority ) ]))


{-| Turns notifications on or off for the browser's subscription.
-}
notificationsRequest : String -> String -> Bool -> Push.Subscription -> Request
notificationsRequest page changeId on device =
    postRequest page changeId "/api/notifications" (Just (Encode.object [ ( "on", Encode.bool on ), ( "subscription", Push.encodeSubscription device ) ]))


{-| Turns the scheduler on or off.
-}
schedulerRequest : String -> String -> Bool -> Request
schedulerRequest page changeId on =
    postRequest page changeId "/api/scheduler" (Just (Encode.object [ ( "on", Encode.bool on ) ]))


{-| Sets how many runs of the scheduler may be unfinished at once.
-}
slotsRequest : String -> String -> Int -> Request
slotsRequest page changeId slots =
    postRequest page changeId "/api/scheduler/slots" (Just (Encode.object [ ( "slots", Encode.int slots ) ]))


{-| The request that makes one attempt at the change.
-}
changeRequest : String -> Change -> Request
changeRequest page change =
    case change.action of
        Change.Pick answer ->
            answerRequest page change.id change.card answer

        Change.Typed answer ->
            answerRequest page change.id change.card answer

        Change.Park ->
            laterRequest page change.id change.card

        Change.TakeBack _ ->
            undoRequest page change.id change.card

        Change.Send stackSend ->
            sendRequest page change.id stackSend.session

        Change.Notify notify ->
            notificationsRequest page change.id notify.on notify.device

        Change.SwitchScheduler switch ->
            schedulerRequest page change.id switch.on

        Change.SetSlots set ->
            slotsRequest page change.id set.slots

        Change.Close session ->
            closeRequest page change.id session

        Change.Remove removed ->
            removeRequest page change.id removed.session removed.cards

        Change.Message message ->
            messageRequest page change.id message.session message.text

        Change.Dismiss dismissed ->
            removeRequest page change.id dismissed.session []

        Change.Rename renamed ->
            renameRequest page change.id renamed.session renamed.name

        Change.ReadEntry entry ->
            readEntryRequest page change.id entry


{-| One attempt at a change. Its id stays the same on every attempt, so docket
applies it once.
-}
postRequest : String -> String -> String -> Maybe Encode.Value -> Request
postRequest page changeId url body =
    { method = "POST"
    , url = url
    , headers = pageHeaders page ++ [ ( "Docket-Change", changeId ) ]
    , body = body
    , timeout = Just 10000
    }


{-| Marks the feed's entry read.
-}
readEntryRequest : String -> String -> String -> Request
readEntryRequest page changeId entry =
    postRequest page changeId ("/api/feed/" ++ entry ++ "/read") Nothing


{-| Reads docket's answer to a change. A 408, a 429 and any failure to get an
answer may pass, so only the other 4xx refuse the change.
-}
changeResult : Http.Response String -> Change.Reply
changeResult response =
    case response of
        Http.GoodStatus_ metadata _ ->
            Change.Landed (docketSeq metadata)

        Http.BadStatus_ metadata body ->
            if metadata.statusCode < 400 || metadata.statusCode >= 500 || List.member metadata.statusCode [ 408, 429 ] then
                Change.Failed

            else
                Change.Refused
                    (Decode.decodeString (Decode.field "error" Decode.string) body
                        |> Result.withDefault ("The server refused the change (status " ++ String.fromInt metadata.statusCode ++ ")")
                    )

        Http.BadUrl_ _ ->
            Change.Failed

        Http.Timeout_ ->
            Change.Failed

        Http.NetworkError_ ->
            Change.Failed


{-| The log seq a reply names; 0 when it names none.
-}
docketSeq : Http.Metadata -> Int
docketSeq metadata =
    Dict.get "docket-seq" metadata.headers |> Maybe.andThen String.toInt |> Maybe.withDefault 0


sendRequest : String -> String -> String -> Request
sendRequest page changeId session =
    postRequest page changeId ("/api/sessions/" ++ Url.percentEncode session ++ "/send") Nothing


{-| Gives the session the owner's name.
-}
renameRequest : String -> String -> String -> String -> Request
renameRequest page changeId session name =
    postRequest page changeId ("/api/sessions/" ++ Url.percentEncode session ++ "/name") (Just (Encode.object [ ( "name", Encode.string name ) ]))


{-| Sends the session the owner's message.
-}
messageRequest : String -> String -> String -> String -> Request
messageRequest page changeId session text =
    postRequest page changeId ("/api/sessions/" ++ Url.percentEncode session ++ "/message") (Just (Encode.object [ ( "text", Encode.string text ) ]))


{-| Closes the tab of a session docket started.
-}
closeRequest : String -> String -> String -> Request
closeRequest page changeId session =
    postRequest page changeId ("/api/sessions/" ++ Url.percentEncode session ++ "/close") (Just (Encode.object []))


{-| Removes the session from the docket with these of its cards, under the change
id that docket applies once.
-}
removeRequest : String -> String -> String -> List String -> Request
removeRequest page changeId session cards =
    postRequest page changeId ("/api/sessions/" ++ Url.percentEncode session ++ "/remove") (Just (Encode.object [ ( "cards", Encode.list Encode.string cards ) ]))


{-| Starts a claude session, under the change id that docket applies once.
-}
startRequest : String -> String -> { project : String, mode : String, startModel : String, prompt : String, withoutDirenv : Bool } -> Request
startRequest page changeId start =
    postRequest page
        changeId
        "/api/sessions/start"
        (Just
            (Encode.object
                ([ ( "project", Encode.string start.project )
                 , ( "mode", Encode.string start.mode )
                 , ( "model", Encode.string start.startModel )
                 , ( "prompt", Encode.string start.prompt )
                 ]
                    ++ (if start.withoutDirenv then
                            [ ( "withoutDirenv", Encode.bool True ) ]

                        else
                            []
                       )
                )
            )
        )


{-| Asks for the projects a session can start in.
-}
projectsRequest : String -> Request
projectsRequest page =
    { method = "GET"
    , url = "/api/projects"
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


{-| Reads the server's answer to the projects request: Ok the names and the mode
a start takes, "" when the answer names none, Err the error text.
-}
projectsResult : Http.Response String -> Result String { projects : List String, mode : String }
projectsResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString
                (Decode.map2 (\projects mode -> { projects = projects, mode = mode })
                    (Decode.field "projects" (Decode.list Decode.string))
                    (Decode.oneOf [ Decode.field "mode" Decode.string, Decode.succeed "" ])
                )
                body
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata body ->
            Decode.decodeString (Decode.field "error" Decode.string) body
                |> Result.withDefault ("The server refused to list the projects (status " ++ String.fromInt metadata.statusCode ++ ")")
                |> Err

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "The server did not answer in time"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


{-| Reads the snapshot: all the page shows when since is 0, otherwise what
changed after that seq. The tag is the ETag of the last reply, for a 304. A poll
with no reply in 10 s has failed.
-}
boardRequest : String -> Int -> Maybe String -> Request
boardRequest page since tag =
    { method = "GET"
    , url =
        if since == 0 then
            "/api/snapshot"

        else
            "/api/snapshot?since=" ++ String.fromInt since
    , headers = pageHeaders page ++ Maybe.withDefault [] (Maybe.map (\t -> [ ( "If-None-Match", t ) ]) tag)
    , body = Nothing
    , timeout = Just 10000
    }


reportFetchRequest : String -> String -> Request
reportFetchRequest page id =
    { method = "GET"
    , url = "/api/reports/" ++ Url.percentEncode id
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


{-| Reads the unclosed beads of the known projects. The server runs bd for
each, so it gets longer than a snapshot poll.
-}
backlogRequest : String -> Request
backlogRequest page =
    { method = "GET"
    , url = "/api/backlog"
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Just 30000
    }


{-| What follows the path to name the project and the day of Trends, in the
page's address as in a request: "" when neither is named.
-}
trendsQuery : { a | project : Maybe String, day : Maybe String } -> String
trendsQuery asked =
    case
        List.filterMap (\( name, value ) -> Maybe.map (\text -> name ++ "=" ++ Url.percentEncode text) value)
            [ ( "project", asked.project ), ( "day", asked.day ) ]
    of
        [] ->
            ""

        named ->
            "?" ++ String.join "&" named


{-| Reads what Trends shows, of the project and for the day named, if they are.
-}
trendsRequest : String -> { a | project : Maybe String, day : Maybe String } -> Request
trendsRequest page asked =
    { method = "GET"
    , url = "/api/trends" ++ trendsQuery asked
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Just 30000
    }


{-| Why a read of Trends brought nothing to show: docket has no such day, or
anything else.
-}
type TrendsFailure
    = NoSuchDay
    | NoTrends


{-| Reads the server's answer to a trends request: Ok the body and what it
holds.
-}
trendsResult : Decoder a -> Http.Response String -> Result TrendsFailure ( String, a )
trendsResult decoder response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString decoder body
                |> Result.map (Tuple.pair body)
                |> Result.mapError (\_ -> NoTrends)

        Http.BadStatus_ metadata _ ->
            Err
                (if metadata.statusCode == 400 then
                    NoSuchDay

                 else
                    NoTrends
                )

        _ ->
            Err NoTrends


{-| Reads a bead from the project that holds it.
-}
beadRequest : String -> String -> String -> Request
beadRequest page id project =
    { method = "GET"
    , url = "/api/beads/" ++ Url.percentEncode id ++ "?project=" ++ Url.percentEncode project
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


{-| Reads the whole of an earlier card, by its id.
-}
earlierCardRequest : String -> String -> Request
earlierCardRequest page id =
    { method = "GET"
    , url = "/api/threads/" ++ Url.percentEncode id
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Just 30000
    }


{-| Reads a file of the session's project, by the path as the card wrote it.
-}
fileRequest : String -> String -> String -> Request
fileRequest page session path =
    { method = "GET"
    , url = "/api/files?session=" ++ Url.percentEncode session ++ "&path=" ++ Url.percentEncode path
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


{-| The POST that makes one attempt at filing a report; files are their names.
-}
type alias Upload =
    { url : String
    , headers : List ( String, String )
    , timeout : Float
    , text : String
    , page : String
    , files : List String
    }


{-| The upload of the report under this id, sent by this page.
-}
reportUpload : String -> String -> { text : String, page : String, files : List String } -> Upload
reportUpload page id report =
    { url = "/api/reports"
    , headers = pageHeaders page ++ [ ( "Docket-Change", id ) ]
    , timeout = 120000
    , text = report.text
    , page = report.page
    , files = report.files
    }


{-| Makes the upload with these files.
-}
uploadReport : Upload -> List File -> (UnsentReports.Reply -> msg) -> Cmd msg
uploadReport upload files toMsg =
    Http.request
        { method = "POST"
        , headers = List.map (\( k, v ) -> Http.header k v) upload.headers
        , url = upload.url
        , body =
            Http.multipartBody
                (Http.stringPart "text" upload.text
                    :: Http.stringPart "page" upload.page
                    :: List.map (Http.filePart "files") files
                )
        , expect = Http.expectStringResponse (Result.withDefault UnsentReports.Failed >> toMsg) (filedResult >> Ok)
        , timeout = Just upload.timeout
        , tracker = Nothing
        }


{-| Reads docket's answer to a filing. A 408, a 429, a reply without an id and
any failure to get an answer may pass, so only the other 4xx refuse the report,
and of those a 409 says docket cannot rebuild the page as sent.
-}
filedResult : Http.Response String -> UnsentReports.Reply
filedResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString (Decode.field "id" Decode.string) body
                |> Result.map UnsentReports.Filed
                |> Result.withDefault UnsentReports.Failed

        Http.BadStatus_ metadata body ->
            if metadata.statusCode < 400 || metadata.statusCode >= 500 || List.member metadata.statusCode [ 408, 429 ] then
                UnsentReports.Failed

            else
                let
                    answer : String -> UnsentReports.Reply
                    answer =
                        if metadata.statusCode == 409 then
                            UnsentReports.Conflicted

                        else
                            UnsentReports.Refused
                in
                Decode.decodeString (Decode.field "error" Decode.string) body
                    |> Result.withDefault ("The server refused the report (status " ++ String.fromInt metadata.statusCode ++ ")")
                    |> answer

        Http.BadUrl_ _ ->
            UnsentReports.Failed

        Http.Timeout_ ->
            UnsentReports.Failed

        Http.NetworkError_ ->
            UnsentReports.Failed


{-| Reads the server's answer to a bead request: Ok the bead, Err the error text.
-}
beadResult : Http.Response String -> Result String Bead
beadResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString Bead.decoder body
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata body ->
            case Decode.decodeString (Decode.field "error" Decode.string) body of
                Ok text ->
                    Err text

                Err _ ->
                    Err ("The server refused the bead (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "The server did not answer in time"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


{-| Reads the server's answer to an earlier card request: Ok the card, Err the
error text.
-}
earlierCardResult : Http.Response String -> Result String Snapshot.Card
earlierCardResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString Snapshot.sentCardDecoder body
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata body ->
            case Decode.decodeString (Decode.field "error" Decode.string) body of
                Ok text ->
                    Err text

                Err _ ->
                    Err ("The server refused the card (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "Cannot reach the server"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


{-| Reads the server's answer to a backlog request: Ok the backlog, Err the error text.
-}
backlogResult : Http.Response String -> Result String Backlog
backlogResult response =
    case response of
        Http.GoodStatus_ metadata body ->
            Decode.decodeString Backlog.decoder body
                |> Result.map (\backlog -> { backlog | seq = docketSeq metadata })
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata _ ->
            Err ("The server refused the backlog (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "The server did not answer in time"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


{-| Reads the server's answer to a file request: Ok the file's text, Err the error text.
-}
fileResult : Http.Response String -> Result String FileContent
fileResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString fileContentDecoder body
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata body ->
            case Decode.decodeString (Decode.field "error" Decode.string) body of
                Ok text ->
                    Err text

                Err _ ->
                    Err ("The server refused the file (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "The server did not answer in time"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


pageHeaders : String -> List ( String, String )
pageHeaders page =
    [ ( "Docket-Page", page ) ]


fileContentDecoder : Decode.Decoder FileContent
fileContentDecoder =
    Decode.field "kind" Decode.string
        |> Decode.andThen
            (\kind ->
                case kind of
                    "text" ->
                        Decode.map2 textContent
                            (Decode.field "text" Decode.string)
                            (Decode.oneOf [ Decode.field "tokens" (Decode.list tokenLengthDecoder), Decode.succeed [] ])

                    "image" ->
                        Decode.map2 FileImage (Decode.field "type" Decode.string) (Decode.field "data" Decode.string)

                    _ ->
                        Decode.fail ("unknown file kind " ++ kind)
            )


tokenLengthDecoder : Decode.Decoder ( String, Int )
tokenLengthDecoder =
    Decode.map2 Tuple.pair (Decode.index 0 Decode.string) (Decode.index 1 Decode.int)


textContent : String -> List ( String, Int ) -> FileContent
textContent text lengths =
    if List.isEmpty lengths || not (lengthsFit text lengths) then
        FileShown text

    else
        FileColoured text (cutTokens text lengths)


{-| Whether the tokens' lengths are those of pieces that make up the text. The
server counts UTF-16 code units, as String.length and String.slice do.
-}
lengthsFit : String -> List ( String, Int ) -> Bool
lengthsFit text lengths =
    List.all (\( _, length ) -> length >= 0) lengths
        && List.sum (List.map Tuple.second lengths)
        == String.length text


{-| Cuts the text into the tokens, each a class and a length in UTF-16 code
units. A left fold, because a big file has a great many tokens.
-}
cutTokens : String -> List ( String, Int ) -> List RichText.Token
cutTokens text lengths =
    lengths
        |> List.foldl
            (\( class, length ) ( start, tokens ) ->
                ( start + length, { class = class, text = String.slice start (start + length) text } :: tokens )
            )
            ( 0, [] )
        |> Tuple.second
        |> List.reverse
