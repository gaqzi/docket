module BoardTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Json.Decode as Decode
import Json.Encode as Encode
import Test exposing (Test, describe, test)


suite : Test
suite =
    describe "Board"
        [ decoderSuite
        , encodeSuite
        ]


decoderSuite : Test
decoderSuite =
    describe "Board.decoder"
        [ test "decodes the GET /api/board reply with its seq, sessions and cards" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":3,"units":[],"sessions":[{"session":"s1","project":"/work/p","cards":[
                          {"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"open","answer":""}
                        ]}]}
                        """

                    want =
                        { seq = 3
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "/work/p"
                              , cards =
                                    [ { id = "c1"
                                      , source = "story-1"
                                      , question = "Which port?"
                                      , briefing = "the server story"
                                      , options = [ "8080", "9090" ]
                                      , recommendation = "Use 8080"
                                      , why = "It is free."
                                      , details = []
                                      , status = Open
                                      , answer = ""
                                      }
                                    ]
                              }
                            ]
                        }
                in
                Decode.decodeString Board.decoder json
                    |> Expect.equal (Ok want)
        , test "decodes a card that holds blocks and no briefing as its briefing" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":["x"],"blocks":"the server story","recommendation":"x","why":"w","details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .briefing)
                    |> Expect.equal (Ok [ "the server story" ])
        , test "decodes a card that holds both briefing and blocks as its briefing" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":["x"],"briefing":"new","blocks":"old","recommendation":"x","why":"w","details":[],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .briefing)
                    |> Expect.equal (Ok [ "new" ])
        , test "decodes a card's details as title and body" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c5","source":"a","briefing":"b","question":"Which log level?","options":["info","debug"],"recommendation":"info","why":"w","details":[{"title":"Today","body":"We log everything at info."},{"title":"Cost","body":"None."}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.concatMap .details)
                    |> Expect.equal
                        (Ok
                            [ { title = "Today", body = "We log everything at info.", option = Nothing }
                            , { title = "Cost", body = "None.", option = Nothing }
                            ]
                        )
        , test "decodes a detail's option when it has one and Nothing when it has none" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c5","source":"a","briefing":"b","question":"Which port?","options":["8080","9090"],"recommendation":"8080","why":"w","details":[{"title":"Why 9090","body":"Free.","option":"9090"},{"title":"Today","body":"We use 4747."}],"status":"open","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.concatMap .details)
                    |> Expect.equal
                        (Ok
                            [ { title = "Why 9090", body = "Free.", option = Just "9090" }
                            , { title = "Today", body = "We use 4747.", option = Nothing }
                            ]
                        )
        , test "decodes the units with unit, project, title, standing and step" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-9","project":"docket","title":"Style guide","standing":"working","step":"review round 2"}],"sessions":[]}"""
                    |> Expect.equal
                        (Ok
                            { seq = 2
                            , prefixes = []
                            , units = [ { unit = "dk-9", project = "docket", title = "Style guide", standing = "working", step = "review round 2", waitingOn = "", until = "", why = "", stopped = False, branch = "", land = "", leftovers = [], session = "", sessionName = "" } ]
                            , sessions = []
                            }
                        )
        , test "decodes a unit's waitingOn, until and why" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-7","project":"docket","title":"T","standing":"blocked","step":"s","waitingOn":"2026-12-18T14:30:00+01:00","until":"14:30","why":"usage pause"}],"sessions":[]}"""
                    |> Expect.equal
                        (Ok
                            { seq = 2
                            , prefixes = []
                            , units = [ { unit = "dk-7", project = "docket", title = "T", standing = "blocked", step = "s", waitingOn = "2026-12-18T14:30:00+01:00", until = "14:30", why = "usage pause", stopped = False, branch = "", land = "", leftovers = [], session = "", sessionName = "" } ]
                            , sessions = []
                            }
                        )
        , test "decodes a unit's stopped flag" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-9","project":"docket","title":"T","standing":"working","step":"s","stopped":true}],"sessions":[]}"""
                    |> Result.map (.units >> List.map .stopped)
                    |> Expect.equal (Ok [ True ])
        , test "decodes a unit's branch and land question" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-3","project":"docket","title":"T","standing":"done","step":"s","branch":"dk-3-thing","land":"Land dk-3 on main?"}],"sessions":[]}"""
                    |> Result.map (.units >> List.map (\u -> ( u.branch, u.land )))
                    |> Expect.equal (Ok [ ( "dk-3-thing", "Land dk-3 on main?" ) ])
        , test "is the inverse of Board.decoder for a unit with a branch and land question" <|
            \_ ->
                let
                    board =
                        { seq = 2
                        , prefixes = []
                        , units = [ { unit = "dk-3", project = "docket", title = "T", standing = "done", step = "s", waitingOn = "", until = "", why = "", stopped = False, branch = "dk-3-thing", land = "Land dk-3 on main?", leftovers = [], session = "", sessionName = "" } ]
                        , sessions = []
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "decodes a unit's session and sessionName" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-1","project":"docket","title":"T","standing":"working","step":"s","session":"s-1a2b3c4d5e","sessionName":"Docket dispatch"}],"sessions":[]}"""
                    |> Result.map (.units >> List.map (\u -> ( u.session, u.sessionName )))
                    |> Expect.equal (Ok [ ( "s-1a2b3c4d5e", "Docket dispatch" ) ])
        , test "a unit without session and sessionName decodes with both empty" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":2,"units":[{"unit":"dk-1","project":"docket","title":"T","standing":"working","step":"s"}],"sessions":[]}"""
                    |> Result.map (.units >> List.map (\u -> ( u.session, u.sessionName )))
                    |> Expect.equal (Ok [ ( "", "" ) ])
        , test "is the inverse of Board.decoder for a unit with a session and its name" <|
            \_ ->
                let
                    board =
                        { seq = 2
                        , prefixes = []
                        , units = [ { unit = "dk-1", project = "docket", title = "T", standing = "working", step = "s", waitingOn = "", until = "", why = "", stopped = False, branch = "", land = "", leftovers = [], session = "s-1a2b3c4d5e", sessionName = "Docket dispatch" } ]
                        , sessions = []
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "decodes a board without units as no units" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":4,"sessions":[]}"""
                    |> Expect.equal (Ok { seq = 4, prefixes = [], units = [], sessions = [] })
        , test "decodes an empty board" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":0,"units":[],"sessions":[]}"""
                    |> Expect.equal (Ok { seq = 0, prefixes = [], units = [], sessions = [] })
        , test "decodes the statuses answered and sent with their answer" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":5,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q1","options":["x"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"answered","answer":"x"},
                          {"id":"c2","source":"a","question":"Q2","options":["y"],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"sent","answer":"y"}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.status, c.answer )))
                    |> Expect.equal (Ok [ ( Answered, "x" ), ( Sent, "y" ) ])
        , test "decodes the status withdrawn" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":7,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","briefing":"b","question":"Q","options":["x"],"recommendation":"x","why":"w","details":[],"status":"withdrawn","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map .status)
                    |> Expect.equal (Ok [ Withdrawn ])
        , test "decodes the status later with no answer" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":6,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c2","source":"a","briefing":"b","question":"Q","options":["x","y"],"recommendation":"x","why":"w","details":[],"status":"later","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.map (.sessions >> List.concatMap .cards >> List.map (\c -> ( c.status, c.answer )))
                    |> Expect.equal (Ok [ ( Later, "" ) ])
        , test "rejects a card whose status is unknown" <|
            \_ ->
                let
                    json =
                        """
                        {"seq":1,"units":[],"sessions":[{"session":"s1","project":"p","cards":[
                          {"id":"c1","source":"a","question":"Q","options":[],"briefing":"the server story","recommendation":"Use 8080","why":"It is free.","details":[],"status":"bogus","answer":""}
                        ]}]}
                        """
                in
                Decode.decodeString Board.decoder json
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]


encodeSuite : Test
encodeSuite =
    describe "Board.encode"
        [ test "is the inverse of Board.decoder for every status, details and options" <|
            \_ ->
                let
                    c =
                        { id = "c1"
                        , source = "story-1"
                        , briefing = "the server story"
                        , question = "Which port?"
                        , options = [ "8080", "9090" ]
                        , recommendation = "Use 8080"
                        , why = "It is free."
                        , details = [ { title = "Today", body = "We use 4747.", option = Nothing } ]
                        , status = Open
                        , answer = ""
                        }

                    board =
                        { seq = 7
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "/work/p"
                              , cards =
                                    [ c
                                    , { c | id = "c2", status = Later }
                                    , { c | id = "c3", status = Answered, answer = "9090" }
                                    , { c | id = "c4", status = Sent, answer = "x", details = [] }
                                    , { c | id = "c5", status = Withdrawn }
                                    ]
                              }
                            , { session = "s2", project = "/work/q", cards = [] }
                            ]
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "writes a card's briefing under briefing and not blocks" <|
            \_ ->
                Board.encode { seq = 1, prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [ { id = "c1", source = "a", briefing = "the server story", question = "Q", options = [ "x" ], recommendation = "x", why = "w", details = [], status = Open, answer = "" } ] } ] }
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "\"briefing\":\"the server story\"" >> Expect.equal True
                        , String.contains "\"blocks\"" >> Expect.equal False
                        ]
        , test "is the inverse of Board.decoder for units" <|
            \_ ->
                let
                    board =
                        { seq = 2
                        , prefixes = []
                        , units = [ { unit = "dk-9", project = "docket", title = "Style guide", standing = "working", step = "review round 2", waitingOn = "", until = "", why = "", stopped = False, branch = "", land = "", leftovers = [], session = "", sessionName = "" } ]
                        , sessions = []
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "round trips a detail's option" <|
            \_ ->
                let
                    board =
                        { seq = 1
                        , prefixes = []
                        , units = []
                        , sessions =
                            [ { session = "s1"
                              , project = "p"
                              , cards =
                                    [ { id = "c1"
                                      , source = "a"
                                      , briefing = "b"
                                      , question = "Q"
                                      , options = [ "x", "y" ]
                                      , recommendation = "x"
                                      , why = "w"
                                      , details =
                                            [ { title = "Why y", body = "Because.", option = Just "y" }
                                            , { title = "Today", body = "As is.", option = Nothing }
                                            ]
                                      , status = Open
                                      , answer = ""
                                      }
                                    ]
                              }
                            ]
                        }
                in
                Board.encode board
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok board)
        , test "writes a detail's option only when it has one" <|
            \_ ->
                Board.encode { seq = 1, prefixes = [], units = [], sessions = [ { session = "s1", project = "p", cards = [ { id = "c1", source = "a", briefing = "b", question = "Q", options = [ "x", "y" ], recommendation = "x", why = "w", details = [ { title = "T", body = "B", option = Just "y" }, { title = "U", body = "C", option = Nothing } ], status = Open, answer = "" } ] } ] }
                    |> Encode.encode 0
                    |> Expect.all
                        [ String.contains "\"option\":\"y\"" >> Expect.equal True
                        , String.split "\"option\"" >> List.length >> Expect.equal 2
                        ]
        , test "round trips an empty board" <|
            \_ ->
                Board.encode { seq = 0, prefixes = [], units = [], sessions = [] }
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok { seq = 0, prefixes = [], units = [], sessions = [] })
        , test "decodes the prefixes of the known projects" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"prefixes":["bl","sh"],"units":[],"sessions":[]}"""
                    |> Expect.equal (Ok { seq = 1, prefixes = [ "bl", "sh" ], units = [], sessions = [] })
        , test "a board saved before prefixes existed has none" <|
            \_ ->
                Decode.decodeString Board.decoder """{"seq":1,"units":[],"sessions":[]}"""
                    |> Result.map .prefixes
                    |> Expect.equal (Ok [])
        , test "round trips the prefixes" <|
            \_ ->
                Board.encode { seq = 2, prefixes = [ "bl", "sh" ], units = [], sessions = [] }
                    |> Decode.decodeValue Board.decoder
                    |> Expect.equal (Ok { seq = 2, prefixes = [ "bl", "sh" ], units = [], sessions = [] })
        ]
