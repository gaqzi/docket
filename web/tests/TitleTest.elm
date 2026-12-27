module TitleTest exposing (suite)

import Board exposing (Status(..))
import Expect
import Fixtures
import RichText
import Test exposing (Test, describe, test)
import Title


suite : Test
suite =
    describe "Title.fromBoard"
        [ countsSuite
        , sentSuite
        , blockedSuite
        , waitingSuite
        , messagedTest
        ]


countsSuite : Test
countsSuite =
    describe "the title counts waiting asks and units blocked on the owner"
        (List.map
            (\{ open, parked, answered, blocked, title } ->
                test (String.fromInt open ++ " open, " ++ String.fromInt parked ++ " parked, " ++ String.fromInt answered ++ " answered, " ++ String.fromInt blocked ++ " blocked is " ++ title) <|
                    \_ ->
                        boardWith
                            (List.repeat open (cardIn Open) ++ List.repeat parked (cardIn Later) ++ List.repeat answered (cardIn Answered))
                            (List.repeat blocked blockedOnYou)
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { open = 0, parked = 0, answered = 0, blocked = 0, title = "docket" }
            , { open = 1, parked = 0, answered = 0, blocked = 0, title = "(1) docket" }
            , { open = 3, parked = 0, answered = 0, blocked = 0, title = "(3) docket" }
            , { open = 2, parked = 1, answered = 0, blocked = 0, title = "(3) docket" }
            , { open = 0, parked = 0, answered = 2, blocked = 0, title = "docket" }
            , { open = 3, parked = 0, answered = 0, blocked = 1, title = "(3, 1 blocked) docket" }
            , { open = 1, parked = 0, answered = 0, blocked = 2, title = "(1, 2 blocked) docket" }
            , { open = 0, parked = 0, answered = 0, blocked = 1, title = "(1 blocked) docket" }
            ]
        )


sentSuite : Test
sentSuite =
    describe "a sent card never counts"
        (List.map
            (\{ open, parked, answered, sent, title } ->
                test (String.fromInt open ++ " open, " ++ String.fromInt parked ++ " parked, " ++ String.fromInt answered ++ " answered, " ++ String.fromInt sent ++ " sent is " ++ title) <|
                    \_ ->
                        boardWith
                            (List.repeat open (cardIn Open) ++ List.repeat parked (cardIn Later) ++ List.repeat answered (cardIn Answered) ++ List.repeat sent (cardIn Sent))
                            []
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { open = 0, parked = 0, answered = 0, sent = 2, title = "docket" }
            , { open = 1, parked = 0, answered = 0, sent = 2, title = "(1) docket" }
            , { open = 1, parked = 1, answered = 1, sent = 2, title = "(2) docket" }
            ]
        )


blockedSuite : Test
blockedSuite =
    describe "a unit counts as blocked only when it is blocked on the owner and its session has no waiting thread"
        (List.map
            (\{ name, cards, units, title } ->
                test name <|
                    \_ ->
                        boardWith cards units
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { name = "blocked, waiting on human", cards = [ cardIn Open ], units = [ blockedOnYou ], title = "(1, 1 blocked) docket" }
            , { name = "blocked, waiting on human, its session gone", cards = [ cardIn Open ], units = [ { blockedOnYou | stopped = True } ], title = "(1) docket" }
            , { name = "blocked until 14:30", cards = [ cardIn Open ], units = [ { blockedOnYou | waitingOn = "", until = "14:30" } ], title = "(1) docket" }
            , { name = "working", cards = [ cardIn Open ], units = [ { blockedOnYou | standing = "working", waitingOn = "" } ], title = "(1) docket" }
            , { name = "ready to land", cards = [ cardIn Open ], units = [ { blockedOnYou | standing = "done", waitingOn = "" } ], title = "(1) docket" }
            , { name = "blocked, its session having no thread", cards = [ cardIn Open ], units = [ { blockedOnYou | session = "s2" } ], title = "(1, 1 blocked) docket" }
            , { name = "blocked, its session having an open thread", cards = [ cardIn Open ], units = [ { blockedOnYou | session = "s1" } ], title = "(1) docket" }
            , { name = "blocked, its session having a parked thread", cards = [ cardIn Later ], units = [ { blockedOnYou | session = "s1" } ], title = "(1) docket" }
            , { name = "blocked, its session having an answered thread not yet sent", cards = [ cardIn Answered ], units = [ { blockedOnYou | session = "s1" } ], title = "docket" }
            , { name = "blocked, its session having only a sent thread", cards = [ cardIn Sent ], units = [ { blockedOnYou | session = "s1" } ], title = "(1 blocked) docket" }
            , { name = "blocked, its session having only a withdrawn thread", cards = [ cardIn Withdrawn ], units = [ { blockedOnYou | session = "s1" } ], title = "(1 blocked) docket" }
            , { name = "blocked, the waiting thread being of a session whose id only starts with its own", cards = [ cardIn Open ], units = [ { blockedOnYou | session = "s" } ], title = "(1, 1 blocked) docket" }
            , { name = "two blocked, one's session having a waiting thread", cards = [ cardIn Open ], units = [ { blockedOnYou | session = "s1" }, { blockedOnYou | unit = "dk-2", session = "s2" } ], title = "(1, 1 blocked) docket" }
            ]
        )


waitingSuite : Test
waitingSuite =
    describe "a running session that waits in its terminal counts once, unless a unit of its own is counted"
        (List.map
            (\{ name, status, cards, units, title } ->
                test name <|
                    \_ ->
                        let
                            board : Board.Board
                            board =
                                boardWith cards units

                            running : Board.Running
                            running =
                                Fixtures.running "s1"
                        in
                        { board | running = [ { running | formerly = [ "s0" ], status = status } ] }
                            |> Title.fromBoard
                            |> Expect.equal title
            )
            [ { name = "waiting with no thread and no unit", status = "waiting", cards = [], units = [], title = "(1 blocked) docket" }
            , { name = "waiting with two open threads", status = "waiting", cards = [ cardIn Open, cardIn Open ], units = [], title = "(2, 1 blocked) docket" }
            , { name = "not waiting", status = "busy", cards = [], units = [], title = "docket" }
            , { name = "waiting with a counted unit", status = "waiting", cards = [], units = [ { blockedOnYou | session = "s1" } ], title = "(1 blocked) docket" }
            , { name = "waiting with a counted unit under a former id", status = "waiting", cards = [], units = [ { blockedOnYou | session = "s0" } ], title = "(1 blocked) docket" }
            , { name = "waiting with a blocked unit its thread keeps from counting", status = "waiting", cards = [ cardIn Open ], units = [ { blockedOnYou | session = "s1" } ], title = "(1, 1 blocked) docket" }
            , { name = "waiting with working units in two projects"
              , status = "waiting"
              , cards = []
              , units =
                    [ { blockedOnYou | standing = "working", waitingOn = "", session = "s1" }
                    , { blockedOnYou | unit = "bl-1", project = "/work/q", standing = "working", waitingOn = "", session = "s1" }
                    ]
              , title = "(1 blocked) docket"
              }
            ]
        )


boardWith : List Board.Card -> List Board.Unit -> Board.Board
boardWith cards units =
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 1
    , home = ""
    , running = []
    , prefixes = []
    , units = units
    , sessions = [ { session = "s1", project = "/work/p", cards = cards, waiting = Nothing, firstPrompt = Nothing, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing, name = Nothing, lastPrompt = Nothing, lastMessageDoc = [], scheduledFor = Nothing, messages = [] } ]
    }


cardIn : Board.Status -> Board.Card
cardIn status =
    { id = "c1"
    , source = "story-1"
    , briefing = "the server story"
    , briefingDoc = RichText.fromText "the server story"
    , question = "Which port?"
    , options = [ "8080", "9090" ]
    , recommendation = "Use 8080"
    , why = "It is free on every machine."
    , whyDoc = RichText.fromText "It is free on every machine."
    , details = []
    , status = status
    , answer = ""
    , kind = ""
    , follows = Nothing
    }


blockedOnYou : Board.Unit
blockedOnYou =
    { unit = "dk-1"
    , project = "/work/p"
    , title = "A title"
    , standing = "blocked"
    , step = "a step"
    , waitingOn = "human"
    , until = ""
    , why = "a why"
    , stopped = False
    , branch = ""
    , land = ""
    , leftovers = []
    , session = ""
    , sessionName = ""
    , progress = Nothing
    }


messagedTest : Test
messagedTest =
    test "a session's messages change neither the title nor the blocked count" <|
        \_ ->
            let
                board : Board.Board
                board =
                    boardWith [ cardIn Open ] [ blockedOnYou ]

                messaged : Board.Board
                messaged =
                    { board | sessions = List.map (\s -> { s | messages = [ { batch = "b1", text = "Continue", change = "" } ] }) board.sessions }
            in
            ( Title.fromBoard messaged, Board.blockedCount messaged )
                |> Expect.equal ( Title.fromBoard board, Board.blockedCount board )
