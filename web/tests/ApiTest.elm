module ApiTest exposing (suite)

import Api
import Dict
import Expect
import Http
import Json.Encode as Encode
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Api request builders"
        [ test "the answer request posts {answer} to the card with the page id header" <|
            \_ ->
                Api.answerRequest "page-1" "c1" "8080"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/cards/c1/answer"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Just """{"answer":"8080"}"""
                        }
        , test "the send request posts to the session with the page id header and no body" <|
            \_ ->
                Api.sendRequest "page-1" "s1"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/sessions/s1/send"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the send request percent-encodes the session id so it stays one path segment" <|
            \_ ->
                Api.sendRequest "page-1" "x/../../cards/c3/later?"
                    |> .url
                    |> Expect.equal "/api/sessions/x%2F..%2F..%2Fcards%2Fc3%2Flater%3F/send"
        , test "the later request posts to the card with the page id header and no body" <|
            \_ ->
                Api.laterRequest "page-1" "c2"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/cards/c2/later"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the board request gets /api/board with the page id header" <|
            \_ ->
                Api.boardRequest "page-1"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/board"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the report fetch request gets /api/reports/<id> with the page id header and no body" <|
            \_ ->
                Api.reportFetchRequest "page-1" "r1"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/reports/r1"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the report fetch request percent-encodes the report id" <|
            \_ ->
                Api.reportFetchRequest "page-1" "r 1/x"
                    |> .url
                    |> Expect.equal "/api/reports/r%201%2Fx"
        , test "a refused filing is the server's error text" <|
            \_ ->
                Api.filedResult (Http.BadStatus_ { metadata | statusCode = 400 } """{"error":"attachments over 32 MiB"}""")
                    |> Expect.equal (Err "attachments over 32 MiB")
        , test "a filing refused for its attachment names is the server's error text" <|
            \_ ->
                Api.filedResult (Http.BadStatus_ { metadata | statusCode = 400 } """{"error":"attachment names must differ and none may be log.jsonl"}""")
                    |> Expect.equal (Err "attachment names must differ and none may be log.jsonl")
        , test "a filed report is the new id" <|
            \_ ->
                Api.filedResult (Http.GoodStatus_ { metadata | statusCode = 200 } """{"id":"r1"}""")
                    |> Expect.equal (Ok "r1")
        , test "a bad status without an error field is still an Err" <|
            \_ ->
                Api.filedResult (Http.BadStatus_ { metadata | statusCode = 500 } "oops")
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]


asComparable :
    Api.Request
    -> { method : String, url : String, headers : List ( String, String ), body : Maybe String }
asComparable r =
    { method = r.method
    , url = r.url
    , headers = r.headers
    , body = Maybe.map (Encode.encode 0) r.body
    }


metadata : Http.Metadata
metadata =
    { url = "/api/reports", statusCode = 400, statusText = "", headers = Dict.empty }
