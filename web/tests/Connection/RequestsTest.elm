module Connection.RequestsTest exposing (suite)

import Connection.Requests as Requests
import Dict
import Expect
import Fixtures exposing (card)
import Http
import Json.Encode as Encode
import State.Changes.Change as Change
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot as Snapshot
import State.Snapshot.FileContent as FileContent
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Requests request builders"
        [ test "the answer request posts {answer} to the card with the page id header" <|
            \_ ->
                Requests.answerRequest "page-1" "page-1:1" "c1" "8080"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/threads/c1/answer"
                        , headers = [ ( "Docket-Change", "page-1:1" ), ( "Docket-Page", "page-1" ) ]
                        , body = Just """{"answer":"8080"}"""
                        }
        , test "the undo request names its card, with the page and change ids" <|
            \_ ->
                Requests.undoRequest "page-1" "page-1:3" "c3"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/undo"
                        , headers = [ ( "Docket-Change", "page-1:3" ), ( "Docket-Page", "page-1" ) ]
                        , body = Just """{"card":"c3"}"""
                        }
        , test "an attempt at a change and a board poll time out after 10 s" <|
            \_ ->
                [ Requests.answerRequest "page-1" "page-1:1" "c1" "8080"
                , Requests.laterRequest "page-1" "page-1:2" "c1"
                , Requests.undoRequest "page-1" "page-1:3" "c1"
                , Requests.sendRequest "page-1" "page-1:4" "s1"
                , Requests.boardRequest "page-1" 0 Nothing
                ]
                    |> List.map .timeout
                    |> Expect.equal [ Just 10000, Just 10000, Just 10000, Just 10000, Just 10000 ]
        , test "a read of the backlog waits 30 s, past the board's 10, for bd's two runs" <|
            \_ ->
                Requests.backlogRequest "page-1"
                    |> .timeout
                    |> Expect.equal (Just 30000)
        , describe "the projects reply is the listed names in order and the mode it names"
            (List.map
                (\{ name, body, want } ->
                    test name <|
                        \_ ->
                            Requests.projectsResult (Http.GoodStatus_ { metadata | statusCode = 200 } body)
                                |> Expect.equal (Ok want)
                )
                [ { name = "a reply with a mode has it"
                  , body = """{"projects":["docket","shop"],"mode":"bypassPermissions"}"""
                  , want = { projects = [ "docket", "shop" ], mode = "bypassPermissions" }
                  }
                , { name = "a reply without a mode has none"
                  , body = """{"projects":["docket","shop"]}"""
                  , want = { projects = [ "docket", "shop" ], mode = "" }
                  }
                ]
            )
        , describe "a reply to a change"
            (List.map
                (\{ name, response, want } ->
                    test name <|
                        \_ ->
                            Requests.changeResult response
                                |> Expect.equal want
                )
                [ { name = "a success is landed at its Docket-Seq", response = Http.GoodStatus_ { metadata | statusCode = 200, headers = Dict.fromList [ ( "docket-seq", "7" ) ] } "{}", want = Change.Landed 7 }
                , { name = "a success without the header is landed at 0", response = Http.GoodStatus_ { metadata | statusCode = 200 } "{}", want = Change.Landed 0 }
                , { name = "a 409 is refused with the server's text", response = Http.BadStatus_ { metadata | statusCode = 409 } """{"error":"thread c1 was withdrawn"}""", want = Change.Refused "thread c1 was withdrawn" }
                , { name = "a 408 failed", response = Http.BadStatus_ { metadata | statusCode = 408 } "", want = Change.Failed }
                , { name = "a 429 failed", response = Http.BadStatus_ { metadata | statusCode = 429 } """{"error":"slow down"}""", want = Change.Failed }
                , { name = "a 500 failed", response = Http.BadStatus_ { metadata | statusCode = 500 } """{"error":"disk full"}""", want = Change.Failed }
                , { name = "a 503 failed", response = Http.BadStatus_ { metadata | statusCode = 503 } "", want = Change.Failed }
                , { name = "a timeout failed", response = Http.Timeout_, want = Change.Failed }
                , { name = "a network error failed", response = Http.NetworkError_, want = Change.Failed }
                ]
            )
        , test "a refusal without an error text names the status" <|
            \_ ->
                case Requests.changeResult (Http.BadStatus_ { metadata | statusCode = 404 } "oops") of
                    Change.Refused why ->
                        why |> String.contains "404" |> Expect.equal True

                    _ ->
                        Expect.fail "a 404 should be refused"
        , test "the board request at seq 0 without a tag sends only the page id header" <|
            \_ ->
                Requests.boardRequest "page-1" 0 Nothing
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/snapshot"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the board request with a tag sends it, quotes and all, as If-None-Match" <|
            \_ ->
                Requests.boardRequest "page-1" 0 (Just "\"a1b2c3d4e5f60718\"")
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/snapshot"
                        , headers = [ ( "Docket-Page", "page-1" ), ( "If-None-Match", "\"a1b2c3d4e5f60718\"" ) ]
                        , body = Nothing
                        }
        , test "the board request at seq 1 asks for the changes since it" <|
            \_ ->
                Requests.boardRequest "page-1" 1 Nothing
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/snapshot?since=1"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "a changes request with a tag sends it as If-None-Match" <|
            \_ ->
                Requests.boardRequest "page-1" 412 (Just "\"a1b2c3d4e5f60718\"")
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/snapshot?since=412"
                        , headers = [ ( "Docket-Page", "page-1" ), ( "If-None-Match", "\"a1b2c3d4e5f60718\"" ) ]
                        , body = Nothing
                        }
        , test "the send request posts to the session with the page id header and no body" <|
            \_ ->
                Requests.sendRequest "page-1" "page-1:4" "s1"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/sessions/s1/send"
                        , headers = [ ( "Docket-Change", "page-1:4" ), ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the send request percent-encodes the session id so it stays one path segment" <|
            \_ ->
                Requests.sendRequest "page-1" "page-1:1" "x/../../threads/c3/park?"
                    |> .url
                    |> Expect.equal "/api/sessions/x%2F..%2F..%2Fthreads%2Fc3%2Fpark%3F/send"
        , test "the close request posts a JSON object to the session with the page and change ids" <|
            \_ ->
                Requests.closeRequest "page-1" "page-1:4" "s1"
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/sessions/s1/close"
                        , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", "page-1:4" ) ]
                        , body = Just (Encode.object [])
                        , timeout = Just 10000
                        }
        , test "the close request percent-encodes the session id so it stays one path segment" <|
            \_ ->
                Requests.closeRequest "page-1" "page-1:1" "x/../../threads/c3/park?"
                    |> .url
                    |> Expect.equal "/api/sessions/x%2F..%2F..%2Fthreads%2Fc3%2Fpark%3F/close"
        , test "the message request posts {text} to the session with the page and change ids" <|
            \_ ->
                Requests.messageRequest "page-1" "page-1:4" "s1" "Continue\nwith the tests"
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/sessions/s1/message"
                        , headers = [ ( "Docket-Page", "page-1" ), ( "Docket-Change", "page-1:4" ) ]
                        , body = Just (Encode.object [ ( "text", Encode.string "Continue\nwith the tests" ) ])
                        , timeout = Just 10000
                        }
        , test "the message request percent-encodes the session id so it stays one path segment" <|
            \_ ->
                Requests.messageRequest "page-1" "page-1:1" "x/../../threads/c3/park?" "hi"
                    |> .url
                    |> Expect.equal "/api/sessions/x%2F..%2F..%2Fthreads%2Fc3%2Fpark%3F/message"
        , test "the later request posts to the card with the page id header and no body" <|
            \_ ->
                Requests.laterRequest "page-1" "page-1:2" "c2"
                    |> asComparable
                    |> Expect.equal
                        { method = "POST"
                        , url = "/api/threads/c2/park"
                        , headers = [ ( "Docket-Change", "page-1:2" ), ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the board request at seq 0 gets the whole board, with no since" <|
            \_ ->
                Requests.boardRequest "page-1" 0 Nothing
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/snapshot"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the report fetch request gets /api/reports/<id> with the page id header and no body" <|
            \_ ->
                Requests.reportFetchRequest "page-1" "r1"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/reports/r1"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the report fetch request percent-encodes the report id" <|
            \_ ->
                Requests.reportFetchRequest "page-1" "r 1/x"
                    |> .url
                    |> Expect.equal "/api/reports/r%201%2Fx"
        , test "the bead request gets /api/beads/<id>?project=<path> with the page id header and no body" <|
            \_ ->
                Requests.beadRequest "page-1" "sh-12" "/work/shop"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/beads/sh-12?project=%2Fwork%2Fshop"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the earlier card request gets /api/threads/<id> with the page id header and no body" <|
            \_ ->
                Requests.earlierCardRequest "page-1" "c1"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/threads/c1"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , describe "the earlier card's reply"
            ([ ( "of a card is that card, read as sent and with no answer"
               , Http.GoodStatus_ metadata """{"id":"c1","source":"story-1","briefing":"The server needs a port","briefingDoc":[],"kind":"story","question":"Which port?","options":["8080","9090"],"recommendation":"Use 8080","why":"It is free.","whyDoc":[],"details":[],"follows":{"card":"c0","question":"Which host?","answer":""}}"""
               , Ok
                    { card
                        | id = "c1"
                        , source = "story-1"
                        , briefing = "The server needs a port"
                        , briefingDoc = []
                        , question = "Which port?"
                        , options = [ "8080", "9090" ]
                        , recommendation = "Use 8080"
                        , why = "It is free."
                        , whyDoc = []
                        , details = []
                        , status = Snapshot.Sent
                        , answer = ""
                        , kind = "story"
                        , follows = Just { card = "c0", question = "Which host?", answer = "" }
                    }
               )
             , ( "of a 404 is the server's error", bad 404 """{"error":"thread c1 is no longer in docket's log files"}""", Err "thread c1 is no longer in docket's log files" )
             , ( "of a 500 is the server's error", bad 500 """{"error":"cannot read the closed log file log-1.jsonl"}""", Err "cannot read the closed log file log-1.jsonl" )
             , ( "of a network error says the server cannot be reached", Http.NetworkError_, Err "Cannot reach the server" )
             ]
                |> List.map
                    (\( name, response, result ) ->
                        test name <|
                            \_ ->
                                Requests.earlierCardResult response
                                    |> Expect.equal result
                    )
            )
        , test "the bead request keeps a dotted id whole" <|
            \_ ->
                Requests.beadRequest "page-1" "bl-3.1" "/work/blog"
                    |> .url
                    |> Expect.equal "/api/beads/bl-3.1?project=%2Fwork%2Fblog"
        , test "the bead request percent-encodes the id and the project so each stays one piece" <|
            \_ ->
                Requests.beadRequest "page-1" "a/../b?" "/w w/p&q=1#x"
                    |> .url
                    |> Expect.equal "/api/beads/a%2F..%2Fb%3F?project=%2Fw%20w%2Fp%26q%3D1%23x"
        , test "the file request gets /api/files?session=<id>&path=<path> with the page id header and no body" <|
            \_ ->
                Requests.fileRequest "page-1" "s1" "web/cart.go"
                    |> asComparable
                    |> Expect.equal
                        { method = "GET"
                        , url = "/api/files?session=s1&path=web%2Fcart.go"
                        , headers = [ ( "Docket-Page", "page-1" ) ]
                        , body = Nothing
                        }
        , test "the file request percent-encodes the session and the path so each stays one piece" <|
            \_ ->
                Requests.fileRequest "page-1" "s 1&x" "../a b/c?d#e.go"
                    |> .url
                    |> Expect.equal "/api/files?session=s%201%26x&path=..%2Fa%20b%2Fc%3Fd%23e.go"
        , test "a served file is the text field of the body" <|
            \_ ->
                Requests.fileResult (Http.GoodStatus_ { metadata | statusCode = 200 } """{"path":"web/cart.go","kind":"text","text":"package cart\\n\\n// Carts.\\n"}""")
                    |> Expect.equal (Ok (FileContent.FileShown "package cart\n\n// Carts.\n"))
        , test "a served image is its type and base64 data" <|
            \_ ->
                Requests.fileResult (Http.GoodStatus_ { metadata | statusCode = 200 } """{"path":"img/shot.png","kind":"image","type":"image/png","data":"iVBORw0KGgo="}""")
                    |> Expect.equal (Ok (FileContent.FileImage "image/png" "iVBORw0KGgo="))
        , test "an image answer without data is an Err" <|
            \_ ->
                Requests.fileResult (Http.GoodStatus_ { metadata | statusCode = 200 } """{"path":"img/shot.png","kind":"image","type":"image/png"}""")
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "a refused file is the server's error text" <|
            \_ ->
                Requests.fileResult (Http.BadStatus_ { metadata | statusCode = 403 } """{"error":"web/out.txt is a link, and docket does not follow links"}""")
                    |> Expect.equal (Err "web/out.txt is a link, and docket does not follow links")
        , test "a refused file without an error field names the status" <|
            \_ ->
                Requests.fileResult (Http.BadStatus_ { metadata | statusCode = 500 } "oops")
                    |> Expect.equal (Err "The server refused the file (status 500)")
        , test "a file answer without a text field is an Err" <|
            \_ ->
                Requests.fileResult (Http.GoodStatus_ { metadata | statusCode = 200 } """{"path":"a.go"}""")
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        , test "a file request that cannot reach the server is an Err" <|
            \_ ->
                Requests.fileResult Http.NetworkError_
                    |> Expect.equal (Err "Cannot reach the server")
        , describe "a filing's reply"
            (List.map
                (\( name, response, expected ) ->
                    test name <|
                        \_ ->
                            Requests.filedResult response
                                |> Expect.equal expected
                )
                [ ( "with an id is filed", Http.GoodStatus_ { metadata | statusCode = 200 } """{"id":"r1"}""", UnsentReports.Filed "r1" )
                , ( "of 200 without an id is failed", Http.GoodStatus_ { metadata | statusCode = 200 } "<html>sign in</html>", UnsentReports.Failed )
                , ( "of 400 is refused with the server's error text", bad 400 """{"error":"attachments over 32 MiB"}""", UnsentReports.Refused "attachments over 32 MiB" )
                , ( "of 400 for attachment names is refused with the server's error text", bad 400 """{"error":"attachment names must differ and none may be log.jsonl"}""", UnsentReports.Refused "attachment names must differ and none may be log.jsonl" )
                , ( "of 499 without an error text is refused naming the status", bad 499 "oops", UnsentReports.Refused "The server refused the report (status 499)" )
                , ( "of 409 is conflicted with the server's error text", bad 409 """{"error":"page names thread c2 that docket does not have"}""", UnsentReports.Conflicted "page names thread c2 that docket does not have" )
                , ( "of 408 is failed", bad 408 "", UnsentReports.Failed )
                , ( "of 429 is failed", bad 429 """{"error":"slow down"}""", UnsentReports.Failed )
                , ( "of 500 is failed", bad 500 """{"error":"cannot place the folder of report r1"}""", UnsentReports.Failed )
                , ( "of a timeout is failed", Http.Timeout_, UnsentReports.Failed )
                , ( "of a network error is failed", Http.NetworkError_, UnsentReports.Failed )
                , ( "of a bad url is failed", Http.BadUrl_ "x", UnsentReports.Failed )
                ]
            )
        ]


bad : Int -> String -> Http.Response String
bad code body =
    Http.BadStatus_ { metadata | statusCode = code } body


asComparable :
    Requests.Request
    -> { method : String, url : String, headers : List ( String, String ), body : Maybe String }
asComparable r =
    { method = r.method
    , url = r.url
    , headers = List.sort r.headers
    , body = Maybe.map (Encode.encode 0) r.body
    }


metadata : Http.Metadata
metadata =
    { url = "/api/reports", statusCode = 400, statusText = "", headers = Dict.empty }
