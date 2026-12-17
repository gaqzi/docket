module ApiTest exposing (suite)

import Api
import Expect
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
