module Api exposing (Request, answerRequest, beadRequest, beadResult, boardRequest, changeResult, fileReport, fileRequest, fileResult, filedResult, laterRequest, reportFetchRequest, sendRequest, undoRequest)

import Bead exposing (Bead)
import Dict
import File exposing (File)
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Piece
import Sync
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
    changeRequest page changeId ("/api/cards/" ++ Url.percentEncode card ++ "/answer") (Just (Encode.object [ ( "answer", Encode.string answer ) ]))


laterRequest : String -> String -> String -> Request
laterRequest page changeId card =
    changeRequest page changeId ("/api/cards/" ++ Url.percentEncode card ++ "/later") Nothing


undoRequest : String -> String -> String -> Request
undoRequest page changeId card =
    changeRequest page changeId "/api/undo" (Just (Encode.object [ ( "card", Encode.string card ) ]))


{-| One attempt at a change. Its id stays the same on every attempt, so docket
applies it once.
-}
changeRequest : String -> String -> String -> Maybe Encode.Value -> Request
changeRequest page changeId url body =
    { method = "POST"
    , url = url
    , headers = pageHeaders page ++ [ ( "Docket-Change", changeId ) ]
    , body = body
    , timeout = Just 10000
    }


{-| Reads docket's answer to a change. A 408, a 429 and any failure to get an
answer may pass, so only the other 4xx refuse the change.
-}
changeResult : Http.Response String -> Sync.Reply
changeResult response =
    case response of
        Http.GoodStatus_ metadata _ ->
            Sync.Landed (Dict.get "docket-seq" metadata.headers |> Maybe.andThen String.toInt |> Maybe.withDefault 0)

        Http.BadStatus_ metadata body ->
            if metadata.statusCode < 400 || metadata.statusCode >= 500 || List.member metadata.statusCode [ 408, 429 ] then
                Sync.Failed

            else
                Sync.Refused
                    (Decode.decodeString (Decode.field "error" Decode.string) body
                        |> Result.withDefault ("The server refused the change (status " ++ String.fromInt metadata.statusCode ++ ")")
                    )

        Http.BadUrl_ _ ->
            Sync.Failed

        Http.Timeout_ ->
            Sync.Failed

        Http.NetworkError_ ->
            Sync.Failed


sendRequest : String -> String -> Request
sendRequest page session =
    { method = "POST"
    , url = "/api/sessions/" ++ Url.percentEncode session ++ "/send"
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


{-| Reads the board: all the page shows when since is 0, otherwise what changed
after that seq. The tag is the ETag of the last reply, for a 304.
-}
boardRequest : String -> Int -> Maybe String -> Request
boardRequest page since tag =
    { method = "GET"
    , url =
        if since == 0 then
            "/api/board"

        else
            "/api/board?since=" ++ String.fromInt since
    , headers = pageHeaders page ++ Maybe.withDefault [] (Maybe.map (\t -> [ ( "If-None-Match", t ) ]) tag)
    , body = Nothing
    , timeout = Nothing
    }


reportFetchRequest : String -> String -> Request
reportFetchRequest page id =
    { method = "GET"
    , url = "/api/reports/" ++ Url.percentEncode id
    , headers = pageHeaders page
    , body = Nothing
    , timeout = Nothing
    }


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


{-| Files a report as a multipart POST: Ok the new report's id, Err the
server's error text.
-}
fileReport : { page : String, text : String, files : List File, pageJson : Encode.Value } -> (Result String String -> msg) -> Cmd msg
fileReport report toMsg =
    Http.request
        { method = "POST"
        , headers = List.map (\( k, v ) -> Http.header k v) (pageHeaders report.page)
        , url = "/api/reports"
        , body =
            Http.multipartBody
                (Http.stringPart "text" report.text
                    :: Http.stringPart "page" (Encode.encode 0 report.pageJson)
                    :: List.map (Http.filePart "files") report.files
                )
        , expect = Http.expectStringResponse toMsg filedResult
        , timeout = Nothing
        , tracker = Nothing
        }


{-| Reads the server's answer to a filing: Ok the new id, Err the error text.
-}
filedResult : Http.Response String -> Result String String
filedResult response =
    case response of
        Http.GoodStatus_ _ body ->
            Decode.decodeString (Decode.field "id" Decode.string) body
                |> Result.mapError (\e -> "The server's reply was not understood: " ++ Decode.errorToString e)

        Http.BadStatus_ metadata body ->
            case Decode.decodeString (Decode.field "error" Decode.string) body of
                Ok text ->
                    Err text

                Err _ ->
                    Err ("The server refused the report (status " ++ String.fromInt metadata.statusCode ++ ")")

        Http.BadUrl_ url ->
            Err ("Bad url " ++ url)

        Http.Timeout_ ->
            Err "The server did not answer in time"

        Http.NetworkError_ ->
            Err "Cannot reach the server"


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


{-| Reads the server's answer to a file request: Ok the file's text, Err the error text.
-}
fileResult : Http.Response String -> Result String Piece.FileContent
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


fileContentDecoder : Decode.Decoder Piece.FileContent
fileContentDecoder =
    Decode.field "kind" Decode.string
        |> Decode.andThen
            (\kind ->
                case kind of
                    "text" ->
                        Decode.map Piece.FileShown (Decode.field "text" Decode.string)

                    "image" ->
                        Decode.map2 Piece.FileImage (Decode.field "type" Decode.string) (Decode.field "data" Decode.string)

                    _ ->
                        Decode.fail ("unknown file kind " ++ kind)
            )
